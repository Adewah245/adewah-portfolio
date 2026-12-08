package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"adewah-portfolio/backend/model"
)

func (c *Client) RecordVisitorEvent(ctx context.Context, event model.VisitorEvent) (bool, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin visitor event transaction: %w", err)
	}
	defer tx.Rollback()

	if event.ProjectID != "" {
		var trackingEnabled bool
		err := tx.QueryRowContext(ctx, `SELECT tracking_enabled FROM projects WHERE id = $1`, event.ProjectID).Scan(&trackingEnabled)
		if err != nil {
			if err == sql.ErrNoRows {
				return false, model.ErrNotFound
			}
			return false, fmt.Errorf("check project tracking state: %w", err)
		}
		if !trackingEnabled {
			return false, model.ErrTrackingDisabled
		}
	}
	if event.EventType == "application_visit" {
		if event.ProjectUserHash == "" {
			return false, model.ErrNotFound
		}
		var registered bool
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM user_registration_events
				WHERE project_id = $1 AND user_ref_hash = $2
			)
		`, event.ProjectID, event.ProjectUserHash).Scan(&registered); err != nil {
			return false, fmt.Errorf("verify application visitor registration: %w", err)
		}
		if !registered {
			return false, model.ErrNotFound
		}
	}

	var inserted bool
	err = tx.QueryRowContext(ctx, `
		INSERT INTO visitor_events (
			idempotency_key, event_type, project_id, visitor_hash, project_visitor_hash,
			path, referrer_host, device_category, browser_category
		) VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''),
		          NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''))
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING TRUE
	`, event.IdempotencyKey, event.EventType, event.ProjectID, event.VisitorHash,
		event.ProjectUserHash, event.Path, event.ReferrerHost, event.DeviceCategory, event.BrowserCategory,
	).Scan(&inserted)
	if err != nil && err != sql.ErrNoRows {
		return false, fmt.Errorf("insert visitor event: %w", err)
	}
	if !inserted {
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("commit duplicate visitor event: %w", err)
		}
		return false, nil
	}

	var day time.Time
	if err := tx.QueryRowContext(ctx, `SELECT (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date`).Scan(&day); err != nil {
		return false, fmt.Errorf("read UTC analytics date: %w", err)
	}
	if event.VisitorHash != "" {
		if event.EventType == "portfolio_page_view" {
			var lastSession sql.NullString
			err := tx.QueryRowContext(ctx, `
				SELECT last_session_hash FROM anonymous_visitors WHERE visitor_hash = $1 FOR UPDATE
			`, event.VisitorHash).Scan(&lastSession)
			switch {
			case err == sql.ErrNoRows:
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO anonymous_visitors(visitor_hash, last_session_hash) VALUES ($1, NULLIF($2, ''))
				`, event.VisitorHash, event.SessionHash); err != nil {
					return false, fmt.Errorf("create anonymous visitor record: %w", err)
				}
				if err := incrementAggregate(ctx, tx, day, "", "new_visitors", "", ""); err != nil {
					return false, err
				}
			case err != nil:
				return false, fmt.Errorf("read anonymous visitor session: %w", err)
			default:
				if !lastSession.Valid || lastSession.String != event.SessionHash {
					if _, err := tx.ExecContext(ctx, `
						UPDATE anonymous_visitors
						SET last_seen_at = CURRENT_TIMESTAMP, last_session_hash = NULLIF($2, '')
						WHERE visitor_hash = $1
					`, event.VisitorHash, event.SessionHash); err != nil {
						return false, fmt.Errorf("update returning anonymous visitor: %w", err)
					}
					if err := incrementAggregate(ctx, tx, day, "", "returning_visitors", "", ""); err != nil {
						return false, err
					}
				} else if _, err := tx.ExecContext(ctx, `
					UPDATE anonymous_visitors SET last_seen_at = CURRENT_TIMESTAMP WHERE visitor_hash = $1
				`, event.VisitorHash); err != nil {
					return false, fmt.Errorf("update anonymous visitor timestamp: %w", err)
				}
			}
		} else if _, err := tx.ExecContext(ctx, `
			UPDATE anonymous_visitors SET last_seen_at = CURRENT_TIMESTAMP WHERE visitor_hash = $1
		`, event.VisitorHash); err != nil {
			return false, fmt.Errorf("update anonymous visitor timestamp: %w", err)
		}
	}
	if event.ProjectUserHash != "" && event.ProjectID != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_visitors(project_id, visitor_hash) VALUES ($1, $2)
			ON CONFLICT (project_id, visitor_hash) DO UPDATE SET last_seen_at = CURRENT_TIMESTAMP
		`, event.ProjectID, event.ProjectUserHash); err != nil {
			return false, fmt.Errorf("update project visitor: %w", err)
		}
	}

	scope, scopeID := "portfolio", ""
	metric := "portfolio_page_views"
	if event.ProjectID != "" {
		scope, scopeID = "project", event.ProjectID
	}
	switch event.EventType {
	case "project_card_view":
		metric = "project_card_views"
	case "project_outbound_click":
		metric = "outbound_clicks"
	case "application_visit":
		metric = "application_visits"
	}
	if err := incrementAggregate(ctx, tx, day, scopeID, metric, "", ""); err != nil {
		return false, err
	}
	if event.VisitorHash != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO visitor_daily_uniques(day, scope, scope_id, visitor_hash)
			VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING
		`, day, scope, scopeID, event.VisitorHash); err != nil {
			return false, fmt.Errorf("record daily visitor uniqueness: %w", err)
		}
	}
	if event.ProjectUserHash != "" && event.ProjectID != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO visitor_daily_uniques(day, scope, scope_id, visitor_hash)
			VALUES ($1, 'project', $2, $3) ON CONFLICT DO NOTHING
		`, day, event.ProjectID, event.ProjectUserHash); err != nil {
			return false, fmt.Errorf("record daily project visitor uniqueness: %w", err)
		}
	}
	if event.ReferrerHost != "" {
		if err := incrementAggregate(ctx, tx, day, scopeID, "referrals", "referrer", event.ReferrerHost); err != nil {
			return false, err
		}
	}
	if event.DeviceCategory != "" {
		if err := incrementAggregate(ctx, tx, day, scopeID, "devices", "device", event.DeviceCategory); err != nil {
			return false, err
		}
	}
	if event.BrowserCategory != "" {
		if err := incrementAggregate(ctx, tx, day, scopeID, "browsers", "browser", event.BrowserCategory); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit visitor event: %w", err)
	}
	return true, nil
}

func (c *Client) RevokeVisitorConsent(ctx context.Context, visitorHash string) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin consent revocation: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE visitor_events
		SET visitor_hash = NULL, project_visitor_hash = NULL
		WHERE visitor_hash = $1 OR project_visitor_hash = $1
	`, visitorHash); err != nil {
		return fmt.Errorf("unlink portfolio visitor events: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM visitor_daily_uniques WHERE visitor_hash = $1`, visitorHash); err != nil {
		return fmt.Errorf("remove visitor uniqueness records: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_visitors WHERE visitor_hash = $1`, visitorHash); err != nil {
		return fmt.Errorf("remove project visitor identifier: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM anonymous_visitors WHERE visitor_hash = $1`, visitorHash); err != nil {
		return fmt.Errorf("remove anonymous visitor identifier: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit consent revocation: %w", err)
	}
	return nil
}

func (c *Client) RecordRegistration(ctx context.Context, registration model.ProjectRegistration) (bool, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin registration event: %w", err)
	}
	defer tx.Rollback()

	var inserted bool
	err = tx.QueryRowContext(ctx, `
		INSERT INTO user_registration_events(project_id, user_ref_hash, idempotency_key)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING
		RETURNING TRUE
	`, registration.ProjectID, registration.UserRefHash, registration.IdempotencyKey).Scan(&inserted)
	if err != nil && err != sql.ErrNoRows {
		return false, fmt.Errorf("insert project registration event: %w", err)
	}
	if !inserted {
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("commit duplicate registration event: %w", err)
		}
		return false, nil
	}
	if registration.IdentityConsented && registration.IdentityRefHash != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO pseudonymous_identities(identity_ref_hash) VALUES ($1)
			ON CONFLICT DO NOTHING
		`, registration.IdentityRefHash); err != nil {
			return false, fmt.Errorf("record consented pseudonymous identity: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO cross_project_identity_links(project_id, user_ref_hash, identity_ref_hash)
			VALUES ($1, $2, $3)
			ON CONFLICT (project_id, user_ref_hash) DO NOTHING
		`, registration.ProjectID, registration.UserRefHash, registration.IdentityRefHash); err != nil {
			return false, fmt.Errorf("link consented project identity: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit registration event: %w", err)
	}
	return true, nil
}

func (c *Client) RecordActivity(ctx context.Context, activity model.ProjectActivity) (bool, error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin project activity event: %w", err)
	}
	defer tx.Rollback()

	var registered bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_registration_events
			WHERE project_id = $1 AND user_ref_hash = $2
		)
	`, activity.ProjectID, activity.UserRefHash).Scan(&registered); err != nil {
		return false, fmt.Errorf("verify activity account registration: %w", err)
	}
	if !registered {
		return false, model.ErrNotFound
	}

	var inserted bool
	err = tx.QueryRowContext(ctx, `
		INSERT INTO user_activity_events(project_id, user_ref_hash, event_type, idempotency_key)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING TRUE
	`, activity.ProjectID, activity.UserRefHash, activity.EventType, activity.IdempotencyKey).Scan(&inserted)
	if err != nil && err != sql.ErrNoRows {
		return false, fmt.Errorf("insert project activity: %w", err)
	}
	if !inserted {
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("commit duplicate activity event: %w", err)
		}
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO active_user_days(project_id, user_ref_hash, activity_day)
		VALUES ($1, $2, (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date)
		ON CONFLICT DO NOTHING
	`, activity.ProjectID, activity.UserRefHash); err != nil {
		return false, fmt.Errorf("update active-user day: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit project activity: %w", err)
	}
	return true, nil
}

func (c *Client) SetIdentityLink(ctx context.Context, projectID, userRefHash, identityRefHash string, consented bool) error {
	if !consented {
		tx, err := c.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin cross-project identity revocation: %w", err)
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM cross_project_identity_links
			WHERE project_id = $1 AND user_ref_hash = $2
		`, projectID, userRefHash); err != nil {
			return fmt.Errorf("remove revoked cross-project identity link: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM pseudonymous_identities identity
			WHERE NOT EXISTS (
				SELECT 1 FROM cross_project_identity_links link
				WHERE link.identity_ref_hash = identity.identity_ref_hash
			)
		`); err != nil {
			return fmt.Errorf("remove unlinked pseudonymous identity: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit cross-project identity revocation: %w", err)
		}
		return nil
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin cross-project identity link: %w", err)
	}
	defer tx.Rollback()

	var registrationExists bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM user_registration_events
			WHERE project_id = $1 AND user_ref_hash = $2
		)
	`, projectID, userRefHash).Scan(&registrationExists); err != nil {
		return fmt.Errorf("verify registered project account: %w", err)
	}
	if !registrationExists {
		return model.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO pseudonymous_identities(identity_ref_hash) VALUES ($1) ON CONFLICT DO NOTHING
	`, identityRefHash); err != nil {
		return fmt.Errorf("store consented pseudonymous identity: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO cross_project_identity_links(project_id, user_ref_hash, identity_ref_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (project_id, user_ref_hash)
		DO UPDATE SET identity_ref_hash = EXCLUDED.identity_ref_hash, consented_at = CURRENT_TIMESTAMP
	`, projectID, userRefHash, identityRefHash); err != nil {
		return fmt.Errorf("save consented cross-project identity link: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM pseudonymous_identities identity
		WHERE NOT EXISTS (
			SELECT 1 FROM cross_project_identity_links link
			WHERE link.identity_ref_hash = identity.identity_ref_hash
		)
	`); err != nil {
		return fmt.Errorf("remove unlinked pseudonymous identity: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit cross-project identity link: %w", err)
	}
	return nil
}

func incrementAggregate(ctx context.Context, tx *sql.Tx, day time.Time, scopeID, metric, dimension, value string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO analytics_daily_aggregates(day, scope_id, metric, dimension, dimension_value, value)
		VALUES ($1, $2, $3, $4, $5, 1)
		ON CONFLICT (day, scope_id, metric, dimension, dimension_value)
		DO UPDATE SET value = analytics_daily_aggregates.value + 1
	`, day, scopeID, metric, dimension, value)
	if err != nil {
		return fmt.Errorf("update daily analytics aggregate %q: %w", metric, err)
	}
	return nil
}
