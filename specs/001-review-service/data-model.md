# Data Model: 001-review-service

## Existing storage (no new migration in this feature)

Schema already delivered by story 02 (`infra/migrate/migrations/000003_create_reviews.up.sql`). This feature **consumes** it; Keycloak UUID migration remains story 08.

### Entity: Review (`review.reviews`)

| Field | Type (DB) | API | Notes |
|-------|-----------|-----|--------|
| id | `bigserial` | `id` (string or number; prefer string for parity with business responses if business uses string — check: business uses string ids in JSON) | Stable identifier |
| user_id | `bigint NOT NULL` → `auth.users(id)` RESTRICT | `user_id` | From trusted `X-User-Id` only |
| business_id | `bigint NOT NULL` → `business.businesses(id)` RESTRICT | `business_id` | Path param on create/list |
| rating | `smallint` CHECK 1–5 | `rating` | Required on create |
| comment | `text` nullable | `comment` | Optional; max 2000 runes; blank → null |
| created_at | `timestamptz` | `created_at` | Server-set |
| updated_at | `timestamptz` | `updated_at` | Trigger on update (no update API yet) |

**Constraints**:
- `UNIQUE (user_id, business_id)` → conflict on second create
- FK to business: missing business → create fails
- FK to auth.users: invalid user id → create fails (map to 401 or 400; prefer **400/404** for unknown user FK vs **401** for missing header — see validation rules)

### Related (read-only references)

- **Author identity**: opaque lab user id matching `auth.users` until story 08.
- **Business**: owned by `business-bizfinder`; review service does not mutate businesses.

## Validation rules

| Rule | Enforce at |
|------|------------|
| rating required, integer 1–5 | Domain/ozzo + DB check |
| comment optional, ≤ 2000 runes | Domain/ozzo |
| `X-User-Id` required on create, positive int64 | HTTP middleware/handler |
| No `user_id` from body | Body DTO omits user_id |
| businessId path required, positive int64 | Handler |
| One review per (user, business) | DB unique + 409 |
| limit 1–100 (default 20), offset ≥ 0 | Handler/query DTO |

## State transitions

```text
[none] --create--> Persisted
Persisted --(out of scope)--> Updated / Deleted
```

Only **create** and **read** (list/get) in this feature.

## Ranking hook (non-persistent)

Not a table. After successful create commit, invoke:

`OnReviewChanged(ctx, businessID)` → default no-op.

Story 05 will supply an implementation that updates `business.businesses` aggregates.

## Seed data (lab)

Migration `000004_seed` provides users (e.g. ada/grace) and businesses. Quickstart/tests use those ids for `X-User-Id` and `businessId`.
