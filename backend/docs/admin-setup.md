# Administrator Setup

No default administrator password is created. The first administrator is initialized through an interactive one-time command.

## Prerequisites

- `DATABASE_URL` points to PostgreSQL.
- `ANALYTICS_HASH_KEY` is set to at least 32 characters.
- The terminal is interactive.

## Create the first account

```sh
go run ./backend admin:init
```

Enter a valid email and a password of 6-14 characters twice. The password is bcrypt-hashed with a cost of 12. The setup command refuses to run in a non-interactive environment and refuses to create a second account. Use a unique password; this shorter password range provides less resistance to guessing than longer passwords.

## Sign in

Open `/admin`, enter the configured email and password, and keep browser cookies enabled. Sessions expire after 12 hours. Mutating requests use a random CSRF token stored in a non-HTTP-only cookie and sent through `X-CSRF-Token`.

## Production secrets

Set these environment variables through the hosting provider's secret manager:

- `DATABASE_URL`
- `ANALYTICS_HASH_KEY`
- `ALLOWED_ORIGINS`
- `COOKIE_SECURE=true`

Never place secrets in this repository or in the frontend.

## Rotation

Only the initial setup command creates the first admin. Additional role management is not exposed until a controlled role workflow is implemented. Project credentials can be rotated independently from `/admin`; rotation revokes old project credentials immediately.
