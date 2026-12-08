# Database Schema

The migration is embedded at `backend/database/migrations/001_initial.sql` and is applied transactionally. `schema_migrations` tracks applied versions.

## Core tables

- `portfolio_contact_messages`: contact form submissions.
- `projects`: project metadata, deployment status, integration status, and tracking state.
- `project_credentials`: project key IDs, hashed secrets, revocation, and last-use timestamps.
- `admins`: administrator accounts and bcrypt password hashes.
- `admin_sessions`: hashed session tokens, hashed CSRF values, and expiry.

## Visitor analytics

- `anonymous_visitors`: HMAC-derived anonymous identifiers and session/last-seen values.
- `project_visitors`: per-project HMAC-derived visitor references.
- `visitor_events`: deduplicated raw events with idempotency keys.
- `visitor_daily_uniques`: daily unique sets for portfolio and project scopes.
- `analytics_daily_aggregates`: bounded daily metric and dimension aggregates.

## Registered-user analytics

- `user_registration_events`: first successful account-registration reports, globally protected from duplicate event keys and one row per project/account pseudonym.
- `user_activity_events`: deduplicated qualifying activity event types.
- `active_user_days`: distinct project/account pseudonyms active on a UTC day.

## Cross-project identity

- `pseudonymous_identities`: consented shared identity references.
- `cross_project_identity_links`: project/account pseudonyms linked to shared identities after consent.

## Audit and operations

- `audit_logs`: administrator actions and safe metadata.
- `schema_migrations`: migration version state.

All timestamps use `TIMESTAMPTZ` and report values as UTC. Foreign keys use cascade or set-null behavior where appropriate. Indexes cover event times, project/time pairs, identity links, credentials, sessions, and dashboard aggregates.
