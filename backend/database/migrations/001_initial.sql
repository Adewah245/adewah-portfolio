CREATE TABLE IF NOT EXISTS portfolio_contact_messages (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    email VARCHAR(254) NOT NULL,
    message TEXT NOT NULL CHECK (char_length(message) <= 5000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS projects (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(120) NOT NULL,
    description VARCHAR(2000) NOT NULL,
    category VARCHAR(60) NOT NULL,
    technologies JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(technologies) = 'array'),
    project_url TEXT,
    github_url TEXT,
    deployment_status VARCHAR(24) NOT NULL CHECK (deployment_status IN ('deployed', 'not_deployed')),
    integration_status VARCHAR(24) NOT NULL DEFAULT 'not_connected'
        CHECK (integration_status IN ('not_connected', 'configured', 'active', 'disabled')),
    tracking_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS project_credentials (
    key_id VARCHAR(64) PRIMARY KEY,
    project_id VARCHAR(64) NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    secret_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    revoked_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS project_credentials_project_idx ON project_credentials(project_id);

CREATE TABLE IF NOT EXISTS admins (
    id VARCHAR(64) PRIMARY KEY,
    email VARCHAR(254) NOT NULL UNIQUE,
    password_hash BYTEA NOT NULL,
    role VARCHAR(24) NOT NULL DEFAULT 'admin' CHECK (role IN ('admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS admin_sessions (
    token_hash BYTEA PRIMARY KEY,
    admin_id VARCHAR(64) NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
    csrf_hash BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS admin_sessions_expiry_idx ON admin_sessions(expires_at);

CREATE TABLE IF NOT EXISTS anonymous_visitors (
    visitor_hash CHAR(64) PRIMARY KEY,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_session_hash CHAR(64)
);

CREATE TABLE IF NOT EXISTS project_visitors (
    project_id VARCHAR(64) NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    visitor_hash CHAR(64) NOT NULL,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, visitor_hash)
);

CREATE TABLE IF NOT EXISTS visitor_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    idempotency_key VARCHAR(128) NOT NULL UNIQUE,
    event_type VARCHAR(32) NOT NULL CHECK (event_type IN (
        'portfolio_page_view', 'project_card_view', 'project_outbound_click', 'application_visit'
    )),
    project_id VARCHAR(64) REFERENCES projects(id) ON DELETE SET NULL,
    visitor_hash CHAR(64),
    project_visitor_hash CHAR(64),
    path VARCHAR(512),
    referrer_host VARCHAR(255),
    device_category VARCHAR(24),
    browser_category VARCHAR(24),
    country_code CHAR(2),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS visitor_events_time_type_idx ON visitor_events(occurred_at, event_type);
CREATE INDEX IF NOT EXISTS visitor_events_project_time_idx ON visitor_events(project_id, occurred_at);
CREATE INDEX IF NOT EXISTS visitor_events_referrer_idx ON visitor_events(referrer_host, occurred_at);
CREATE INDEX IF NOT EXISTS visitor_events_device_idx ON visitor_events(device_category, occurred_at);

CREATE TABLE IF NOT EXISTS visitor_daily_uniques (
    day DATE NOT NULL,
    scope VARCHAR(16) NOT NULL CHECK (scope IN ('portfolio', 'project')),
    scope_id VARCHAR(64) NOT NULL DEFAULT '',
    visitor_hash CHAR(64) NOT NULL,
    PRIMARY KEY (day, scope, scope_id, visitor_hash)
);
CREATE INDEX IF NOT EXISTS visitor_daily_uniques_scope_day_idx ON visitor_daily_uniques(scope, day);

CREATE TABLE IF NOT EXISTS analytics_daily_aggregates (
    day DATE NOT NULL,
    scope_id VARCHAR(64) NOT NULL DEFAULT '',
    metric VARCHAR(32) NOT NULL,
    dimension VARCHAR(32) NOT NULL DEFAULT '',
    dimension_value VARCHAR(255) NOT NULL DEFAULT '',
    value BIGINT NOT NULL DEFAULT 0 CHECK (value >= 0),
    PRIMARY KEY (day, scope_id, metric, dimension, dimension_value)
);
CREATE INDEX IF NOT EXISTS analytics_daily_metric_idx ON analytics_daily_aggregates(metric, day);

CREATE TABLE IF NOT EXISTS user_registration_events (
    project_id VARCHAR(64) NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_ref_hash CHAR(64) NOT NULL,
    identity_ref_hash CHAR(64),
    idempotency_key VARCHAR(128) NOT NULL UNIQUE,
    registered_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, user_ref_hash)
);
CREATE INDEX IF NOT EXISTS user_registration_time_idx ON user_registration_events(project_id, registered_at);

CREATE TABLE IF NOT EXISTS user_activity_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id VARCHAR(64) NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_ref_hash CHAR(64) NOT NULL,
    event_type VARCHAR(64) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL UNIQUE,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS user_activity_project_time_idx ON user_activity_events(project_id, occurred_at);
CREATE TABLE IF NOT EXISTS active_user_days (
    project_id VARCHAR(64) NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_ref_hash CHAR(64) NOT NULL,
    activity_day DATE NOT NULL,
    PRIMARY KEY (project_id, user_ref_hash, activity_day)
);
CREATE INDEX IF NOT EXISTS active_user_days_day_idx ON active_user_days(activity_day, project_id);

CREATE TABLE IF NOT EXISTS pseudonymous_identities (
    identity_ref_hash CHAR(64) PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS cross_project_identity_links (
    project_id VARCHAR(64) NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_ref_hash CHAR(64) NOT NULL,
    identity_ref_hash CHAR(64) NOT NULL REFERENCES pseudonymous_identities(identity_ref_hash) ON DELETE CASCADE,
    consented_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (project_id, user_ref_hash),
    FOREIGN KEY (project_id, user_ref_hash)
        REFERENCES user_registration_events(project_id, user_ref_hash) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS cross_identity_links_identity_idx ON cross_project_identity_links(identity_ref_hash);

CREATE TABLE IF NOT EXISTS audit_logs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    admin_id VARCHAR(64) REFERENCES admins(id) ON DELETE SET NULL,
    action VARCHAR(80) NOT NULL,
    target_type VARCHAR(48) NOT NULL,
    target_id VARCHAR(128) NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS audit_logs_created_idx ON audit_logs(created_at);

INSERT INTO projects (
    id, name, description, category, technologies, deployment_status,
    integration_status, tracking_enabled
) VALUES
    ('my-padi', 'My PADI', 'An AI-powered personal companion.', 'AI', '[]'::jsonb, 'deployed', 'not_connected', FALSE),
    ('agrilinks', 'Agrilinks', 'An agricultural technology platform.', 'Full-Stack', '["Go", "PostgreSQL", "React"]'::jsonb, 'not_deployed', 'not_connected', FALSE)
ON CONFLICT (id) DO NOTHING;
