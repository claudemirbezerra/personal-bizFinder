# Implementation Plan: Public API Entry and Sign-In

**Branch**: `005-api-gateway` | **Date**: 2026-11-16 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/005-api-gateway/spec.md`

**Git branch (workspace)**: `cursor/api-gateway-spec-df23`

## Summary

Visitors reach catalog and review reads, and review create, through one Kong OSS proxy. Keycloak in the local Compose profile is the only issuer. Kong checks the review-create token (RS256, expiry, issuer), strips a caller-supplied `X-User-Id`, and stamps `X-User-Id` with the token subject. `review.reviews.user_id` becomes that UUID and `auth.users` goes away. Two Kong `rate-limiting` instances on the existing Redis count anonymous calls by address (30/minute) and signed-in calls by the `Authorization` value (120/minute). The proof runs in Compose profile `gateway`. No paid gateway, no paid identity host, and no Go authentication service.

## Technical Context

**Language/Version**: Go 1.26.3 for the review-service author change (`review-bizfinder/go.mod`). Kong and Keycloak are pinned images, not Go.

**Primary Dependencies**: Existing Fiber, pgx, and `github.com/google/uuid` v1.6.0 (already in `review-bizfinder/go.mod`, today indirect). Edge: `kong:3.9.0`. Identity: `quay.io/keycloak/keycloak:26.8.2`. No new Go module for tokens.

**Storage**: Postgres remains the catalog and the reviews. Migration `000006` changes `review.reviews.user_id` from `bigint` to `uuid`, drops the foreign key to `auth.users`, and drops `auth.users`. Redis 7, already in Compose, keeps quota counters in database `1` (the search cache stays on database `0`). Keycloak `start-dev` keeps its H2 data, including the realm signing key, on named volume `keycloak_data`.

**Testing**: Update the review unit, integration, and e2e tests that still insert `auth.users` or parse `X-User-Id` as an integer. Gateway behavior is proven by [quickstart.md](./quickstart.md) against Compose, not by a new testcontainers stack and not by a new GitHub Actions job.

**Target Platform**: Local Docker Compose v2, same lab as `make deps/up`. Host ports for this profile: Keycloak `8080`, Kong proxy `8000`, business debug `18080`, review debug `18081`.

**Project Type**: Edge plus an identity move in the existing review service. Two new Compose services (`keycloak`, `kong`) and the two existing service images, all behind profile `gateway`. `make deps/up` does not start them.

**Performance Goals**: Lab scale. Inside one 60-second window the 31st anonymous call and the 121st call with the same sign-in are refused with `429` and `Retry-After`. Quota counters sync on every request (`sync_rate: -1`) so the smoke loop is not waiting on a background flush.

**Constraints**: Public GETs stay public, including a GET that carries a bad token. Only `POST /api/businesses/{id}/reviews` requires a sign-in in this feature. Business create stays open until story 13. Kong Admin is not published on the host. Realm admin username and password come from `.env` and are not committed. The issuer string is exactly `http://localhost:8080/realms/bizfinder`. No Kong Enterprise plugin, no custom Go gateway, no `services/auth`.

**Scale/Scope**: Six visitor addresses, one realm, one JWT consumer, two quota plugins, one review-column migration, and the review handler/repository signature change from `int64` to a UUID string.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Compose profile `gateway` uses official OSS images. Redis is the instance from story 01. No cloud account and no paid limiter |
| II Architecture boundaries | PASS | Edge is Kong OSS. Identity is Keycloak. Business and review stay the only Go services. They do not parse tokens. No `services/auth` |
| III Trust edge / writes | PASS with a sequenced gap | Review create through Kong requires a token. Kong strips client `X-User-Id` on every proxied route and stamps the subject only after the token checks out. Business writes and a direct call that skips Kong are story 13. See Complexity Tracking |
| IV Match existing service patterns | PASS | Review change stays handler → service → repository. UUID check is in the handler. SQL stays in the repository. Migrations are `up`/`down` with qualified names. Swaggo text is regenerated. No chi and no new layout |
| V Tests and incremental delivery | PASS | Existing review `go test` paths learn the UUID author, so current CI stays green. The Kong/Keycloak path is the local quickstart, the same split story 07 used for Compose-only proof. No new workflow and no testcontainers module for Keycloak |
| Read paths stay public | PASS | Search, business list, business detail, review list, and one review have no `jwt` plugin. A bad token on those routes does not 401 |
| One review per author | PASS | Unique `(user_id, business_id)` remains. `23505` still maps to 409. The key is the UUID subject |

**Post–Phase 1 re-check**: PASS. The route contract does not put `jwt` on business writes or on review reads. The data model drops `auth.users` and stores the subject on the review. Quota keys are Kong-only headers and are removed before the upstream sees the request. The story 13 gap is the one justified exception below. No other constitution violation.

## Project Structure

### Documentation (this feature)

```text
specs/005-api-gateway/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── gateway-routes.md    # visitor addresses, auth, quotas, author header
└── tasks.md                 # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/
├── docker-compose.yml                 # profile gateway: keycloak, kong, business, review
├── keycloak/bizfinder-realm.json      # imported realm, fixed RSA key, lab users
└── kong/kong.yml                      # DB-less routes, jwt, cors, rate-limiting

Makefile                               # gateway/up, gateway/down
.env.example                           # KC_BOOTSTRAP_ADMIN_USERNAME / PASSWORD placeholders
README.md                              # auth.users is gone; visitor door is Kong :8000

infra/migrate/migrations/
├── 000004_seed.up.sql                 # businesses only; no auth.users insert, no demo review
├── 000004_seed.down.sql
├── 000006_review_author_uuid.up.sql   # user_id uuid, drop auth.users
└── 000006_review_author_uuid.down.sql

review-bizfinder/
├── internal/review/handler.go         # X-User-Id is a UUID; 401 otherwise
├── internal/review/service.go         # author argument is string
├── internal/repository/postgres/review.go
├── internal/repository/postgres/mock_review.go
├── internal/testutil/postgres.go      # truncate list drops auth.users
├── internal/review/*_test.go          # UUID authors
├── internal/repository/postgres/*_test.go
├── internal/ranking/refresh_integration_test.go
└── docs/                              # swag regenerate; header text says UUID

business-bizfinder/internal/testutil/postgres.go   # same truncate change
```

**Structure Decision**: Kong and Keycloak live under `infra/` with the rest of the lab, started only by profile `gateway`, so `make run/business` on host port `8080` still works when that profile is off. The review service owns the new author type because it is the only service that stores it. Business is proxied and otherwise unchanged. Story 13 will add the write gate on business routes and the direct-call check on both services; this plan does not add that middleware.

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Constitution III says every write requires a token at Kong. This feature gates only review create. `POST /api/businesses` stays reachable without a sign-in, and a direct call to a service container is not rejected by a new middleware. | Spec 005 and story 13 split that rule on purpose. Story 03 still marks business create as "protected later". Shipping the entry, the realm, the author stamp, and the review-create proof is the whole of story 08. | Folding story 13 into this feature would also require business-write middleware, a route inventory, and direct-call 401s the spec lists as a later story. Leaving business create unpublished would hide a route the spec still routes, without making it authenticated. |
