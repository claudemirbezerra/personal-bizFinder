---
description: "Task list for review service implementation"
---

# Tasks: Review Service

**Input**: Design documents from `/specs/001-review-service/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/openapi.yaml, quickstart.md

**Tests**: Included — spec FR-012 / SC-006 require automated coverage for validation failure, missing identity, unique conflict, and listing.

**Organization**: Phases by user story (P1 → P2 → P3) for incremental delivery.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md
- Paths relative to repo root

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Scaffold `review-bizfinder` as a sibling of `business-bizfinder`

- [X] T001 Replace stub under `review-bizfinder/` with layout from plan: `main.go`, `cmd/`, `internal/{common,domain,review,repository,repository/postgres,testutil}/`, `docs/`, `Dockerfile`
- [X] T002 Initialize Go module `github.com/claudemirbezera/review-bizfinder` in `review-bizfinder/go.mod` (Go 1.26.3) and add deps mirroring business: Fiber v2, Cobra, pgx/v5, Squirrel, ozzo-validation/v4, swag, prometheus, testcontainers, go-cmp
- [X] T003 [P] Add multi-stage `review-bizfinder/Dockerfile` (golang bookworm → distroless nonroot, `ENTRYPOINT` binary, `CMD ["api"]`) and `.dockerignore`
- [X] T004 [P] Wire root `Makefile` targets `docs/review`, `run/review`, `docker/build-review` (and review-scoped test helpers if needed) following `run/business` / `docker/build-business` patterns; default review `HTTP_PORT` 8081 in `.env.example`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared runtime pieces every story needs — **blocks all user stories**

- [ ] T005 Adapt env + HTTP helpers into `review-bizfinder/internal/common/` (LoadEnvironment, GetEnv*, WriteJSONResponse, BadRequest, NotFound, Unauthorized, DefaultResponse) from `business-bizfinder/internal/common/`
- [ ] T006 [P] Implement Postgres dual read/write pool setup in `review-bizfinder/internal/repository/postgres/` (`Setup`, timeouts, `DATABASE_URL` / `POSTGRES_*`) scoped to schema `review`
- [ ] T007 [P] Define repository transaction interfaces in `review-bizfinder/internal/repository/`
- [ ] T008 Create Cobra root + `api` command in `review-bizfinder/cmd/root.go` and `review-bizfinder/cmd/api.go` with `CreateApp()`, Fiber middleware (cors, compress, recover), graceful shutdown; register routes as stories land
- [ ] T009 [P] Add testcontainers helper in `review-bizfinder/internal/testutil/` (`//go:build integration || e2e`) applying migrations `000001`–`000004` from `infra/migrate/migrations`
- [ ] T010 Define `OnReviewChanged(ctx, businessID int64) error` in `review-bizfinder/internal/review/` with default no-op implementation (FR-010 / story 05 hook)
- [ ] T011 [P] Add domain skeleton in `review-bizfinder/internal/domain/` for shared Review response types (`id`/`user_id`/`business_id` as JSON strings for parity with business)

**Checkpoint**: `go run main.go api` boots (even with only placeholder routes); foundation ready for stories

---

## Phase 3: User Story 1 — Create a review (Priority: P1) 🎯 MVP

**Goal**: Authenticated lab caller creates one review per author+business with rating 1–5 and optional comment

**Independent Test**: `POST /businesses/{businessId}/reviews` with `X-User-Id` and valid body → 201 + body; missing header → 401; duplicate → 409; invalid rating → 400

### Tests for User Story 1

- [ ] T012 [P] [US1] Unit tests for create validation and identity rules in `review-bizfinder/internal/review/service_test.go` (rating required integer 1–5; comment optional ≤ 2000 runes; blank comment → null; no user_id from body)
- [ ] T013 [P] [US1] Integration tests for insert + unique conflict (`23505` → conflict error) in `review-bizfinder/internal/repository/postgres/` (`//go:build integration`)
- [ ] T014 [US1] E2E tests in `review-bizfinder/internal/review/` (`//go:build e2e`): create success, missing `X-User-Id` → 401, invalid `X-User-Id` → 401, duplicate → 409, rating out of range → 400, missing business FK → 404

### Implementation for User Story 1

- [ ] T015 [P] [US1] Implement `CreateReviewRequest` (rating required 1–5; comment optional max 2000 runes; **omit user_id**) and `ReviewResponse` validation/mapping in `review-bizfinder/internal/domain/`
- [ ] T016 [US1] Implement postgres `CreateReview` in `review-bizfinder/internal/repository/postgres/` against `review.reviews`; map Postgres `23505` to conflict; map business/user FK violations to not-found/invalid
- [ ] T017 [US1] Implement review service `Create` in `review-bizfinder/internal/review/` (begin/commit tx, set `user_id` only from trusted identity, call `OnReviewChanged` after successful commit)
- [ ] T018 [US1] Implement `X-User-Id` extraction (required positive int64) and `POST /businesses/:businessId/reviews` handler in `review-bizfinder/internal/review/`; register route in `review-bizfinder/cmd/api.go`; never trust author from JSON body; statuses 201/400/401/404/409 per `specs/001-review-service/contracts/openapi.yaml`

**Checkpoint**: US1 MVP — create path works with Make/deps up; unit/integration/e2e for create green

---

## Phase 4: User Story 2 — Browse reviews for a business (Priority: P2)

**Goal**: Public paginated list newest-first (`limit` default 20 max 100; `offset` ≥ 0); empty → 200 `items: []`

**Independent Test**: Seed/create several reviews; `GET /businesses/{id}/reviews?limit=&offset=` returns pages newest-first without duplicates across pages; empty business → 200 empty list

### Tests for User Story 2

- [ ] T019 [P] [US2] Unit tests for list query defaults/clamps (`limit` 1–100 default 20; `offset` ≥ 0) in `review-bizfinder/internal/review/`
- [ ] T020 [P] [US2] Integration tests for list order `created_at DESC, id DESC` and pagination in `review-bizfinder/internal/repository/postgres/` (`//go:build integration`)
- [ ] T021 [US2] E2E list tests in `review-bizfinder/internal/review/` (`//go:build e2e`): empty list 200, pagination boundaries, newest-first

### Implementation for User Story 2

- [ ] T022 [P] [US2] Add list request/response types (`items`, `limit`, `offset`) in `review-bizfinder/internal/domain/`
- [ ] T023 [US2] Implement postgres `ListByBusinessID` in `review-bizfinder/internal/repository/postgres/` (order newest-first; no business-existence check — unknown id → empty list)
- [ ] T024 [US2] Implement service + `GET /businesses/:businessId/reviews` handler in `review-bizfinder/internal/review/`; register in `review-bizfinder/cmd/api.go` per OpenAPI

**Checkpoint**: US1 + US2 independently verifiable via quickstart create + list scenarios

---

## Phase 5: User Story 3 — Health check (Priority: P3)

**Goal**: Operators can probe liveness

**Independent Test**: `GET /health` → 200 while process is running

### Tests for User Story 3

- [ ] T025 [P] [US3] Unit/Fiber test for `GET /health` in `review-bizfinder/cmd/api_test.go`

### Implementation for User Story 3

- [ ] T026 [US3] Register `GET /health` (200 empty OK) in `review-bizfinder/cmd/api.go` matching OpenAPI `/health`

**Checkpoint**: Health smoke from `specs/001-review-service/quickstart.md` passes

---

## Phase 6: User Story 4 — Get review by id (Priority: P3)

**Goal**: Fetch a single review by id; unknown → 404

**Independent Test**: Create (or seed) a review; `GET /reviews/{id}` → 200 matching payload; unknown id → 404

### Tests for User Story 4

- [ ] T027 [P] [US4] Integration get-by-id + not-found in `review-bizfinder/internal/repository/postgres/` (`//go:build integration`)
- [ ] T028 [US4] E2E get-by-id 200/404 in `review-bizfinder/internal/review/` (`//go:build e2e`)

### Implementation for User Story 4

- [ ] T029 [US4] Implement postgres `GetByID` in `review-bizfinder/internal/repository/postgres/`
- [ ] T030 [US4] Implement service + `GET /reviews/:id` handler in `review-bizfinder/internal/review/`; register in `review-bizfinder/cmd/api.go`; 404 via `common.NotFound`

**Checkpoint**: All four user stories independently functional

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Docs, metrics, delivery parity with business

- [ ] T031 [P] Add Swag annotations + `go:generate` in `review-bizfinder/main.go` and generate `review-bizfinder/docs/`; serve `/swagger/*` and `/` redirect like business; align with `specs/001-review-service/contracts/openapi.yaml`
- [ ] T032 [P] Register Prometheus `/metrics` in `review-bizfinder/cmd/api.go` (parity with business)
- [ ] T033 Document consumer contract pointer in `review-bizfinder` README or root note linking OpenAPI + quickstart (gateway/frontend later)
- [ ] T034 Run full validation from `specs/001-review-service/quickstart.md` (deps/up, run/review, smoke curls, `go test ./...`, `-tags=integration`, `-tags=e2e`)
- [ ] T035 [P] Optional: path-filtered CI job for `review-bizfinder/**` mirroring `.github/workflows/business-ci.yml` (unit + integration + e2e + docker build)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 Setup** → no deps
- **Phase 2 Foundational** → after Setup; **blocks** all stories
- **Phase 3 US1 (P1)** → after Foundational — MVP
- **Phase 4 US2 (P2)** → after Foundational (practically after US1 create for richer data, but list is independently testable with seed)
- **Phase 5 US3 (P3)** → after Foundational (can parallel with US1/US2)
- **Phase 6 US4 (P3)** → after Foundational (easier after US1 create)
- **Phase 7 Polish** → after desired stories complete

### User Story Dependencies

- **US1**: No dependency on other stories
- **US2**: Independently testable with seed `000004`; optionally uses US1-created rows
- **US3**: Independent
- **US4**: Independently testable with seed review row; optionally uses US1 create

### Within Each Story

- Tests first (fail) → domain → repository → service → handler/route
- Quote constraints: rating 1–5; comment ≤ 2000 runes; `X-User-Id` positive int64; limit 1–100 default 20; offset ≥ 0; UNIQUE → 409

### Parallel Opportunities

- T003/T004 after T001 structure exists
- T005/T006/T007/T009/T011 in Foundational once module exists
- T012/T013 parallel before T014
- T019/T020 parallel before T021
- After Foundational: US3 can run in parallel with US1; US2/US4 after or beside US1 if staffed
- T031/T032/T035 in Polish can run in parallel

---

## Parallel Example: User Story 1

```text
# Tests in parallel:
T012 unit service_test.go
T013 integration postgres create/conflict

# Then e2e + implementation sequence:
T014 e2e create paths
T015 domain DTOs
T016 postgres CreateReview
T017 service Create + OnReviewChanged
T018 handler + route registration
```

---

## Parallel Example: User Story 2

```text
T019 unit list query clamps
T020 integration list order/pagination
# then
T021 e2e list
T022 domain list types
T023 postgres ListByBusinessID
T024 handler GET list
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 Setup
2. Phase 2 Foundational
3. Phase 3 US1 (create + tests)
4. **STOP**: validate with quickstart create/401/409 scenarios
5. Demo MVP

### Incremental Delivery

1. Setup + Foundational
2. US1 create → MVP
3. US2 list → browse
4. US3 health + US4 get-by-id (either order)
5. Polish (Swagger, metrics, quickstart full pass, optional CI)

### Suggested MVP scope

**T001–T018** (Setup + Foundational + US1). Defer US2–US4 and Polish if you want the smallest shippable slice; still plan to land US2 soon so Independent Test “see it in the list” matches the product journey.

---

## Notes

- No new SQL migrations — consume `review.reviews` as-is (`user_id` bigint until story 08)
- Do not implement JWT/Keycloak/Kong in this feature
- Do not implement review update/delete or ranking math
- Commit after each task or logical group; stop at checkpoints to validate
