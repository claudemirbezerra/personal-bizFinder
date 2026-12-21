# Contract: Capability identity on writes

Applies to both domain services: `business-bizfinder` (container port 8080, Compose debug port 18080) and `review-bizfinder` (container port 8081, Compose debug port 18081). Edge side: [write-routes.md](./write-routes.md). Spec rules: [spec.md](../spec.md) FR-004, FR-005, User Story 4.

The services do not parse or verify a token. They trust the header the edge sets and refuse a write that does not carry it. This protects against a caller that reaches a container directly (Compose debug port, `kubectl port-forward`, another pod) and skips Kong.

## Rule

| Method | `X-User-Id` | Result |
|--------|-------------|--------|
| `GET`, `HEAD`, `OPTIONS` | not read | Handled as today. Includes `/health`, `/ready`, `/metrics`, `/swagger`, every read. |
| `POST`, `PUT`, `PATCH`, `DELETE` | absent or blank | `401` |
| `POST`, `PUT`, `PATCH`, `DELETE` | present but not a UUID (for example `1`, `abc`) | `401` |
| `POST`, `PUT`, `PATCH`, `DELETE` | a UUID | Request continues with that identity |

The rule is keyed on the method, not on a route list, and it runs before routing. A write to an address with no handler is therefore `401` without the header and `404`/`405` with it. It is never an anonymous success.

## Refusal shape

Same JSON as every other error from these services:

```http
HTTP/1.1 401 Unauthorized
Content-Type: application/json

{"message": "X-User-Id header is required"}
```

Messages: `X-User-Id header is required` when absent or blank, `X-User-Id is invalid` when not a UUID. These are the strings review already returns. No handler runs and nothing is written.

## Identity inside the service

- The canonical lower-case UUID string is kept in the request context for the handler. Handlers do not read or parse the header again.
- Business: required but not stored. Business create does not accept an owner or author in the body, and the response JSON is unchanged. The identity is visible in the request log as `user_id` (field already emitted when the header is present).
- Review: the identity is the review author, stored in `review.reviews.user_id`. `user_id` in the body is ignored.
- Accepted UUID spellings are those `uuid.Parse` accepts; the stored and logged form is the canonical one. The edge only ever sends the canonical 36-character form.

## Swagger

`POST /businesses` documents the `X-User-Id` header (required, "Realm subject UUID") and a `401` response, matching what `POST /businesses/{businessId}/reviews` already documents.

## Not in this contract

- Token parsing or validation in the services. Never.
- Authorization beyond "a UUID is present".
- Changes to read behavior, ranking side effects, or the one-review conflict.
