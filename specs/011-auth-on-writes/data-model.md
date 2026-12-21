# Data Model: Authenticate All Writes

This feature changes no stored data. There is no migration, no new column, and no new table. This file records what stays, what is only carried on the request, and the write-route inventory the other artifacts depend on.

## Stored data

### Business (`business.businesses`)

Unchanged. The record has no owner or author column, and this feature does not add one. A signed-in `POST` creates the same row it creates today. The caller's identity is required on the request and appears in the business service's request log as `user_id`; it is not written to the row, to the search index, or to the business JSON. See [research.md](./research.md) R4.

### Review (`review.reviews`)

Unchanged. `user_id` is `uuid NOT NULL`, unique with `business_id`. It is the Keycloak `sub` that the edge stamps. A second review for the same pair is still `409`. Rating stays 1 to 5.

## Request-carried identity (not persisted)

| Item | Where it lives | Rule |
|------|----------------|------|
| Sign-in (access token) | `Authorization: Bearer ...` on the call to Kong | RS256, `iss` = `http://localhost:8080/realms/bizfinder`, `exp` in the future. Checked only by Kong. Services never read it. |
| Trusted author | `X-User-Id` header from Kong to the capability | Set by Kong from the validated `sub` (a UUID). Any client-supplied `X-User-Id` is removed first, on every proxied route. Required by the capability on non-safe methods; ignored on reads. |
| Caller identity in the service | `c.Locals("user_id")` inside the capability | Canonical UUID string set by the middleware after the header check. Handlers read it with `common.UserID(c)`. Exists only for the lifetime of the request. |

## Write-route inventory

The set of mutating addresses this feature covers. The first two exist today. The rule for the rest is structural: any non-safe method under the two public prefixes is authenticated.

| Visitor address | Capability address | Exists today | Authenticated |
|-----------------|--------------------|--------------|---------------|
| `POST /api/businesses` | `POST /businesses` | yes | yes (new) |
| `POST /api/businesses/{id}/reviews` | `POST /businesses/{id}/reviews` | yes | yes (unchanged) |
| `PUT` / `PATCH` / `DELETE /api/businesses/...` | none | no | yes, by prefix rule (`401` anonymous at the edge) |
| `PUT` / `PATCH` / `DELETE /api/reviews/...`, `POST /api/reviews` | none | no | yes, by prefix rule |

Reads (never authenticated): `GET /api/businesses`, `GET /api/businesses/search`, `GET /api/businesses/{id}`, `GET /api/businesses/{id}/reviews`, `GET /api/reviews/{id}`. Capability-only reads and ops (`/health`, `/ready`, `/metrics`, `/swagger`) never require `X-User-Id`.

## Validation rules

| Rule | Enforced by | Result |
|------|-------------|--------|
| Non-safe method has a current, valid sign-in | Kong `jwt` on the write routes | `401`, upstream not called |
| Client `X-User-Id` removed | Kong `request-transformer` on both services | Never reaches the capability from the edge |
| `X-User-Id` set from `sub` | Kong `post-function` after `jwt` | Only on routes where `jwt` authenticated a token |
| Non-safe method has a UUID `X-User-Id` | Capability middleware | `401` if absent or not a UUID; nothing stored |
| Business body carries no owner/author | Business handler (DTO has no such field) | Extra JSON fields are ignored |
| Review author from header only | Review handler | Body `user_id` ignored (existing, story 04) |

## State transitions

None. A create is accepted or refused; there is no multi-step state.
