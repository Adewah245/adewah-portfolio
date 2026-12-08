# Analytics Architecture

The portfolio uses a central Go API and PostgreSQL database for all project analytics. The architecture separates four kinds of observations:

1. **Portfolio page views**: consented first-party visits to this portfolio.
2. **Project-card views**: a project card intersecting the portfolio viewport.
3. **Outbound clicks**: a visitor choosing a project link.
4. **Application visits**: events submitted by a project's trusted backend.

A card view or outbound click is never counted as an application visit or registered-user activity.

## Privacy and identity

Portfolio identifiers are random first-party cookies, HMAC-derived before storage with `ANALYTICS_HASH_KEY`, and only enabled after explicit consent. The system does not use browser fingerprinting or store IP addresses in analytics tables.

Project backends submit opaque SHA-256-sized pseudonyms. Cross-project identity matching is optional and only stored after `identityConsent=true`. Analytics labels sums of per-project accounts as **Total project accounts** unless consented identity links provide reliable coverage.

## Reporting credentials

Each project has an independent key ID and secret. The secret is shown once and only its SHA-256 hash is stored. Credential rotation revokes all previous active credentials for that project.

## Aggregation

Raw visitor and activity events are deduplicated with idempotency keys. Daily aggregates store page views, clicks, referrals, device/browser dimensions, and unique visitor sets. Dashboard reports use aggregate queries and bounded raw-event queries; they do not scan a public-facing table per row.

## Active-user definitions

This central system counts a user as active when:

- the project backend has a valid credential;
- the backend has previously reported successful registration for that pseudonym;
- the backend sends an allowlisted qualifying event; and
- the event is unique by idempotency key.

Allowlisted activity types are `task_completed`, `conversation_completed`, `content_created`, and `meaningful_action`. Project owners must map their meaningful, user-initiated action to one of these event types in their own backend.

- DAU: distinct registered project-account pseudonyms active today.
- WAU: distinct registered project-account pseudonyms active in the previous seven UTC days.
- MAU: distinct registered project-account pseudonyms active in the previous thirty UTC days.

Combined cross-project DAU/WAU/MAU remain per-project account counts unless a future report explicitly groups consented identity links into unique people.
