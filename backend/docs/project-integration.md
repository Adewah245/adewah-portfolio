# Project Analytics Integration

This integration contract allows Go, Python, Node.js, or another backend to report verified events through standard HTTP and JSON.

## 1. Register and enable

An administrator creates or edits the project in `/admin`, enables tracking, and rotates its reporting credential. The returned credential is in:

```text
key-id.base64url-secret
```

Send it only from the project backend:

```http
Authorization: Bearer key-id.base64url-secret
Content-Type: application/json
```

Never include it in browser JavaScript, static files, public repositories, or logs.

## 2. Registration event

Send this only after a successful account creation has committed in the application.

```http
POST /api/analytics/events/registration
```

```json
{
  "eventId": "reg-20261208-user-12345",
  "userRef": "64-lowercase-or-uppercase-hexadecimal-pseudonym",
  "identityConsent": false
}
```

`eventId` must be 8-128 characters containing letters, digits, `.`, `_`, `:`, or `-`. `userRef` must be exactly 64 hexadecimal characters. The central service hashes the pseudonym using `ANALYTICS_HASH_KEY`.

For optional cross-project matching, both applications must receive consent and generate a shared opaque 64-character reference:

```json
{
  "eventId": "reg-20261208-user-12345",
  "userRef": "64-character-project-user-reference",
  "identityConsent": true,
  "sharedIdentityRef": "64-character-consented-shared-reference"
}
```

Do not send emails, phone numbers, passwords, or database primary keys as references.

## 3. Qualifying activity

Send only for meaningful signed-in application actions, not every API request:

```http
POST /api/analytics/events/activity
```

```json
{
  "eventId": "activity-20261208-action-9182",
  "userRef": "64-character-project-user-reference",
  "eventType": "task_completed"
}
```

Allowed types:

- `task_completed`
- `conversation_completed`
- `content_created`
- `meaningful_action`

The central service rejects activity for a pseudonym that has not been successfully registered through the reporting contract.

## 4. Application visit

Use this only for a visit by a signed-in, previously registered application user:

```http
POST /api/analytics/events/visit
```

```json
{
  "eventId": "visit-20261208-user-12345",
  "visitorRef": "64-character-project-user-reference"
}
```

Unregistered visitor references are rejected. Anonymous application traffic should not be reported here.

## 5. Identity consent

```http
POST /api/analytics/events/identity-link
```

Grant:

```json
{
  "userRef": "64-character-project-user-reference",
  "sharedIdentityRef": "64-character-consented-shared-reference",
  "identityConsent": true
}
```

Revoke:

```json
{
  "userRef": "64-character-project-user-reference",
  "identityConsent": false
}
```

## Go example

```go
req, _ := http.NewRequest("POST", centralURL+"/api/analytics/events/registration",
	 strings.NewReader(`{"eventId":"reg-12345","userRef":"...","identityConsent":false}`))
req.Header.Set("Authorization", "Bearer "+os.Getenv("PORTFOLIO_REPORTING_CREDENTIAL"))
req.Header.Set("Content-Type", "application/json")
resp, err := http.DefaultClient.Do(req)
```

## Python example

```python
import os
import requests

requests.post(
    "https://portfolio.example/api/analytics/events/activity",
    headers={
        "Authorization": "Bearer " + os.environ["PORTFOLIO_REPORTING_CREDENTIAL"],
    },
    json={
        "eventId": "activity-12345",
        "userRef": "64-character-project-user-reference",
        "eventType": "meaningful_action",
    },
    timeout=10,
)
```

## Node.js example

```javascript
await fetch("https://portfolio.example/api/analytics/events/visit", {
  method: "POST",
  headers: {
    Authorization: `Bearer ${process.env.PORTFOLIO_REPORTING_CREDENTIAL}`,
    "Content-Type": "application/json",
  },
  body: JSON.stringify({
    eventId: "visit-12345",
    visitorRef: "64-character-project-user-reference",
  }),
  signal: AbortSignal.timeout(10000),
});
```
