# API Reference

All API responses use JSON. Error responses use:

```json
{
  "error": {
    "code": "example",
    "message": "Safe description."
  }
}
```

## Public project endpoints

| Method | Path | Success |
| --- | --- | --- |
| `GET` | `/api/projects` | `200` project array |
| `GET` | `/api/projects/{id}` | `200` project or `404` |
| `GET` | `/health` | `200` or `503` |

## Public consent and visitor endpoints

| Method | Path | Success |
| --- | --- | --- |
| `GET` | `/api/analytics/consent` | `200` consent state |
| `POST` | `/api/analytics/consent` | `204` |
| `DELETE` | `/api/analytics/consent` | `204` |
| `POST` | `/api/analytics/visitor` | `202` |
| `POST` | `/api/analytics/project-visit` | `202` |

Visitor and project events require consent and a body size limit. Duplicate event IDs are safely accepted without a second write.

## Authenticated project reporting

Use `Authorization: Bearer key-id.secret`.

| Method | Path | Success |
| --- | --- | --- |
| `POST` | `/api/analytics/events/registration` | `202` |
| `POST` | `/api/analytics/events/activity` | `202` |
| `POST` | `/api/analytics/events/visit` | `202` |
| `POST` | `/api/analytics/events/identity-link` | `204` |

## Administrator authentication

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/admin/session` | Return the signed-in session and CSRF token |
| `POST` | `/api/admin/session` | Sign in |
| `DELETE` | `/api/admin/session` | Sign out |

Mutating administrator requests require the `X-CSRF-Token` header and an allowed origin.

## Administrator analytics

| Method | Path |
| --- | --- |
| `GET` | `/api/admin/analytics/overview` |
| `GET` | `/api/admin/analytics/visitors?days=30` |
| `GET` | `/api/admin/analytics/projects` |
| `GET` | `/api/admin/analytics/projects/{id}` |
| `GET` | `/api/admin/analytics/users?days=30` |

## Administrator project management

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/admin/projects` | Create project |
| `PUT` | `/api/admin/projects/{id}` | Replace editable project fields |
| `PATCH` | `/api/admin/projects/{id}/status` | Change deployment status |
| `PATCH` | `/api/admin/projects/{id}/tracking` | Enable or disable tracking |
| `POST` | `/api/admin/projects/{id}/credentials/rotate` | Revoke and replace credentials |
