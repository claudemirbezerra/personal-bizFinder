# Implementation Plan: Authenticate All Writes

**Branch**: `011-auth-on-writes` | **Date**: 2026-12-21 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/011-auth-on-writes/spec.md` (STORY-13)

## Summary

Close the one open write today (`POST /api/businesses`) and make the rule structural, so a later update or delete cannot ship open by accident.

- **Edge (Kong)**: every non-safe method (`POST`, `PUT`, `PATCH`, `DELETE`) under `/api/businesses` and `/api/reviews` runs the existing `jwt` plugin against the existing realm consumer. `GET` and `OPTIONS` routes stay unchanged and public. The existing `request-transformer` + `post-function` pair already strips a caller-supplied `X-User-Id` and stamps the validated `sub`; it is reused as is.
- **Capabilities (business and review)**: one small Fiber middleware per module, registered once in `CreateApp`, that requires a present, UUID-shaped `X-User-Id` on every non-safe method and answers `401` otherwise. Because it keys on the method and not on a route list, any write route added later is covered without a new line. Business gets it for the first time. Review's per-handler check moves into the same middleware.
- **No data change**: businesses stay ownerless (PR review of the spec fixed this). The identity is required and is visible in the existing request log (`user_id`); nothing is persisted from it on business.
- **Proof and docs**: updated e2e/unit tests, a method + path contract table in the root README, and a quickstart that proves the whole path on Compose and on the local minikube lab. Nothing paid, no cloud account.

## Technical Context

**Language/Version**: Go (modules `business-bizfinder` and `review-bizfinder`, current toolchain). Kong declarative YAML with Lua `pre-function`/`post-function` (already in the file).

**Primary Dependencies**: Fiber v2 (existing), `google/uuid` (already used by review and by both `requestLog` helpers), Kong 3.9.0 stock `jwt` plugin (already used on `review-create`). No new Go module and no new Kong plugin.

**Storage**: None. No migration. `business.businesses` and `review.reviews` are unchanged. `business.businesses` gets no owner column (spec FR-004, `specs/005-api-gateway/data-model.md`).

**Testing**: Go unit tests for the middleware in each module (`internal/common`) and in `cmd` through `CreateApp()` (no DB needed for the 401 paths, same pattern as `TestHealthAndReadyWithoutDB`). Existing `e2e`-tagged handler tests updated to send `X-User-Id` on writes and extended with the 401 cases (`make test/e2e`, `make test/e2e-review`, testcontainers). Edge proof is the quickstart (Compose profile `gateway`, then minikube), because there is no automated Kong test harness in the repo and this feature does not add one.

**Target Platform**: Developer machine. Day-to-day: Docker Compose profile `gateway`. Cluster check: the local minikube already running (`make k8s/deploy`, which already ships `infra/kong/kong.yml` through a ConfigMap and rolls Kong on a checksum change).

**Project Type**: Cross-cutting edge + two Go services. Touches `infra/kong/kong.yml`, both services' `cmd` and `internal/common`, tests, Swagger annotations, and docs. No new service, no frontend change.

**Performance Goals**: None beyond today. The middleware is a header read and a UUID parse on non-GET requests only. Kong `jwt` already runs on review create.

**Constraints**: Constitution III and IV (below). Services must not parse JWT. The realm key, consumer, issuer and quotas are not touched. Do not add a Go auth service. Do not introduce a shared Go module between the two services (they are separate modules with their own `internal/common`; see research R3).

**Scale/Scope**: 1 Kong file (2 new routes, 1 narrowed route), 2 tiny middleware files, 2 `CreateApp` registrations, 2 Swagger regenerations, ~4 test files touched, README/story/contract doc updates, 1 quickstart.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|-------|
| I Lab / local-first | PASS | Proof is Compose plus the already-running minikube. No paid gateway, identity host, limiter or cloud account (spec FR-011, SC-008). |
| II Architecture boundaries | PASS | Kong stays the only edge and the only place that validates JWT. Keycloak stays the only issuer. No Go auth service. No new component. |
| III Edge trust and write rules (NON-NEGOTIABLE) | PASS | Writes require an access token at Kong. Kong validates RS256 against the realm key, strips client `X-User-Id`, stamps `sub`. Services do not parse JWT and require `X-User-Id` UUID on mutations. Reads stay public. One review per user per business and `409` stay as is. |
| IV Consistency with existing code | PASS | Fiber + `log/slog`. Middleware lives in `internal/common` next to `response.go` and reuses `common.Unauthorized` and `DefaultResponse`. Handler -> service -> repository layering untouched. Swaggo annotations updated and docs regenerated. |
| V Observable quality / incremental delivery | PASS | Unit + e2e tests for every new 401 and for the unchanged happy paths. Operator proof in a quickstart. CI is `workflow_dispatch` only today and picks the tests up without change. |
| Stories / Spec Kit | PASS | Where the live code differs from legacy story text (story 03 says business `POST` is "interno/dev until story 13"), the plan updates the story note instead of silencing the gap (constitution Delivery 3). |

**Post-Phase 1 re-check**: PASS. Design adds no component, no dependency, and no schema change. Complexity Tracking is empty.

## Project Structure

### Documentation (this feature)

```text
specs/011-auth-on-writes/
├── plan.md                         # This file
├── research.md                     # Phase 0
├── data-model.md                   # Phase 1
├── quickstart.md                   # Phase 1
├── contracts/
│   ├── write-routes.md             # Public entry: method + path, auth rule, status codes
│   └── capability-identity.md      # Service-side X-User-Id rule on non-safe methods
├── checklists/requirements.md
└── tasks.md                        # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/kong/kong.yml                          # split business-public (GET/OPTIONS) from business-write (POST/PUT/PATCH/DELETE + jwt);
                                             # add review-write on /api/reviews (+ jwt); review-create unchanged
infra/k8s/bizfinder/                         # no change: kong.yml reaches the cluster through the existing ConfigMap + checksum

business-bizfinder/
├── internal/common/identity.go              # RequireUserIDOnWrites middleware + UserID(c) accessor
├── internal/common/identity_test.go
├── cmd/api.go                               # app.Use(common.RequireUserIDOnWrites) before routes
├── cmd/api_test.go                          # 401 via CreateApp for POST/PUT/PATCH/DELETE; reads and /health stay open
├── internal/business/handler.go             # PostBusiness swagger: X-User-Id header + 401; body DTO untouched
├── internal/business/handler_test.go        # newBusinessApp adds the middleware; writes send X-User-Id; new 401 case
└── docs/                                    # regenerated by `make docs/business`

review-bizfinder/
├── internal/common/identity.go              # same middleware (separate module, same shape)
├── internal/common/identity_test.go
├── cmd/api.go                               # app.Use(common.RequireUserIDOnWrites) before routes
├── cmd/api_test.go
├── internal/review/handler.go               # requireUserID -> common.UserID(c); 401 text unchanged
├── internal/review/handler_test.go          # newReviewApp adds the middleware; existing 401/409 cases keep passing
└── docs/                                    # regenerated by `make docs/review`

README.md                                    # "Entrada pública": method + path table, public vs authenticated, X-User-Id on writes only
stories/03-business-service.md               # drop "interno/dev" note on POST /businesses
specs/011-auth-on-writes/                    # this feature
```

**Structure Decision**: The rule lives where each side already enforces trust: Kong for the token, `internal/common` for the capability header check (research R2, R3). The middleware is method-based and registered once in `CreateApp`, so the inventory in the spec's FR-002 is enforced by construction, not by a list someone has to keep in sync. Older specs (`005-api-gateway`) are not edited; their "out of contract" notes are superseded by `contracts/write-routes.md`. No `services/<name>/` layout, no chi, no shared module.

## Complexity Tracking

None. No constitution gate is violated and no new component or dependency is introduced.
