# Portfolio backend

This is the Go REST API for Adewah's portfolio. It uses Go's standard `net/http`
server and `database/sql` with pgx, plus Neon PostgreSQL. The frontend remains
plain HTML, CSS, and JavaScript.

## Architecture

- `main.go` loads configuration, opens PostgreSQL when configured, creates the
  router, and shuts the HTTP server down gracefully on a process signal.
- `config/` reads and validates the port, allowed browser origins, database URL,
  and frontend directory from environment variables.
- `router/` connects paths to handlers. It serves only `index.html`, `styles.css`,
  and `script.js` from the frontend directory; it never exposes arbitrary files
  such as `.env`.
- `handlers/` implements public, reporting, authentication, and admin endpoints.
- `model/` defines project and contact message data.
- `database/` connects using pgx, applies migrations, and stores validated data
  using parameterized SQL.
- `middleware/` applies the configured CORS policy, request logging, and panic
  recovery.

### How a request reaches PostgreSQL

The browser's `script.js` sends JSON requests to the configured API origin.
The router matches the path and calls a handler. The contact handler checks the
content type, request size, and fields before passing the message to the
database client. The client uses `database/sql` with pgx and SQL parameters to
insert it into Neon PostgreSQL. The request body and database credentials are
not written to application logs.

## API

All responses use JSON for API routes.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | Returns API and database connectivity status. |
| `GET` | `/api/projects` | Returns the portfolio projects. |
| `GET` | `/api/projects/{id}` | Returns a project or a JSON `404` error. |
| `POST` | `/api/contact` | Validates and stores a contact message. |

`GET /api/projects` returns a JSON array. Project link fields are omitted when
no verified URL is available. My PADI is marked as deployed based on the
provided project information; its repository and deployed URL are not included
without verified links. Agrilinks is marked `not_deployed` and has no demo URL.

Contact requests must use `Content-Type: application/json` and include
`name`, `email`, and `message`. Invalid JSON returns `400`, unsupported media
types return `415`, invalid fields return `422`, oversized bodies return `413`,
and unavailable database storage returns `503`. A successful submission returns
`201`. Error responses have the shape:

```json
{
  "error": {
    "code": "invalid_email",
    "message": "Enter a valid email address."
  }
}
```

## Configuration and Neon setup

Copy `.env.example` to `.env` for local reference, then set:

- `DATABASE_URL` — Neon PostgreSQL connection string. Keep it private and use
  Neon's SSL-enabled connection string.
- `ANALYTICS_HASH_KEY` — private 32-character-or-longer key for HMAC-derived
  anonymous and pseudonymous identifiers.
- `PORT` — HTTP listen port; defaults to `8080`.
- `ALLOWED_ORIGINS` — comma-separated exact browser origins. Local development
  origins are used when this is unset. Set the deployed frontend's exact origin
  for cross-origin hosting; do not use `*`.
- `FRONTEND_DIR` — directory containing the existing frontend files; defaults
  to the repository root (`.`).

The application loads `.env` from the working directory for local development,
while process environment variables always take precedence. This means shell or
hosting-provider variables override `.env` values. Never commit `.env` or paste
the connection string into source code.

When `DATABASE_URL` is set, startup checks the connection and applies embedded
schema migrations. If the database cannot be reached or initialized, the server
exits with an error. Without a database URL, the server can run locally with
limited in-memory test behavior; contact, project, and analytics persistence
endpoints require PostgreSQL.

Initialize the first administrator in an interactive terminal:

```sh
go run ./backend admin:init
```

See `docs/admin-setup.md` for secret handling and sign-in details.

## Run locally

From the repository root:

```sh
go test ./...
go vet ./...
go run ./backend
```

Open `http://localhost:8080`. Open `http://localhost:8080/admin` for the
protected analytics and project-management interface.

Example requests:

```sh
curl http://localhost:8080/health
curl http://localhost:8080/api/projects
curl http://localhost:8080/api/projects/my-padi
curl -X POST http://localhost:8080/api/contact \
  -H 'Content-Type: application/json' \
  --data '{"name":"Example","email":"example@example.com","message":"Hello"}'
```

Use placeholder contact details when testing; a successful request is saved in
the configured database.

## Frontend API origin

`index.html` contains a `meta` element named `api-base-url`. Leave its content
empty when frontend and API are served from the same origin. When hosting the
static frontend separately, set it to the API's origin and add the frontend's
exact origin to `ALLOWED_ORIGINS`. The frontend keeps the existing project
category filters and displays loading, retry, success, and error states.

## Deployment preparation

`render.yaml` describes a free-plan Render web service. It is configuration
only; it does not deploy anything. Free services can sleep when idle and may
have account or region limitations. Configure `DATABASE_URL` as a secret and
set `ALLOWED_ORIGINS` to the actual frontend origin in the hosting dashboard
before accepting contact submissions. The service serves the frontend and API
from one origin by default.

## Implementation documentation

- [Analytics architecture](docs/analytics-architecture.md)
- [Project integration contract](docs/project-integration.md)
- [API reference](docs/api-reference.md)
- [Database schema](docs/database-schema.md)
- [Administrator setup](docs/admin-setup.md)
