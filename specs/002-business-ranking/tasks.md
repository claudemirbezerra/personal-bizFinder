---
description: "Task list for business ranking implementation"
---

# Tasks: Business Ranking

**Input**: Design documents from `/specs/002-business-ranking/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Included — spec FR-008 / SC-001–SC-006 require automated coverage for aggregate updates on create, failed-create unchanged aggregates, Bayesian relative order, ranked list order, and reconcile drift repair.

**Organization**: Phases by user story (US1→US4) for incremental delivery. Paths relative to repo root.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Scaffold ranking package layout and optional index migration without changing create/list behavior yet

- [X] T001 Create `review-bizfinder/internal/ranking/` package skeleton (empty `formula.go` / `service.go` placeholders or package docs) per plan structure
- [X] T002 [P] Add migration `infra/migrate/migrations/000005_businesses_ranking_score_idx.up.sql` and `.down.sql` with index on `business.businesses (ranking_score DESC, id ASC)` (research R5)
- [X] T003 [P] Ensure `review-bizfinder/internal/testutil/` migration apply path includes `000005` once present (integration/e2e containers)

**Checkpoint**: Layout + migration exist; existing create still uses no-op hook

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared ranking primitives and in-transaction hook contract — **blocks all user stories**

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T004 Implement pure Bayesian helpers in `review-bizfinder/internal/ranking/formula.go`: `C = 10`; `m` = global mean else fallback `3.5`; `avg_rating = 0` when `review_count = 0`; `ranking_score = (C * m + sum_ratings) / (C + review_count)` matching `data-model.md` (`avg_rating` scale numeric(3,2); `ranking_score` numeric(10,4))
- [ ] T005 [P] Define ranking repository interface + postgres impl in `review-bizfinder/internal/repository/postgres/ranking.go`: compute per-business sum/count/avg from `review.reviews`; load global mean; `UPDATE business.businesses SET avg_rating, review_count, ranking_score WHERE id = $1` on shared tx
- [ ] T006 Change `ReviewChangedHook` in `review-bizfinder/internal/review/hook.go` to `OnReviewChanged(ctx, businessID int64, tx repository.Transaction) error`; keep `NopReviewChanged`; update all call sites/mocks in `review-bizfinder/internal/review/`
- [ ] T007 Update `ReviewServiceImpl.Create` in `review-bizfinder/internal/review/service.go` to invoke hook **before** `Commit` on the same tx; on hook error rollback and return error (no 201 with stale aggregates) per research R1/R10
- [ ] T008 Add constructor/setter wiring so `cmd/api.go` can inject a real ranking hook into `ReviewServiceImpl` (default remains nop until US1 wires concrete impl)

**Checkpoint**: Hook signature + formula + ranking SQL exist; create still safe with nop; foundation ready for stories

---

## Phase 3: User Story 1 — Aggregates refresh when a review is written (Priority: P1) 🎯 MVP

**Goal**: Successful review create refreshes `avg_rating`, `review_count`, and `ranking_score` for that business in the same transaction; failed creates leave aggregates unchanged

**Independent Test**: Create a valid review → business row aggregates match formula from its reviews; 401/409 create leaves aggregates unchanged (quickstart scenarios 1–3)

### Tests for User Story 1

- [ ] T009 [P] [US1] Unit tests for formula edge cases in `review-bizfinder/internal/ranking/formula_test.go` (zero reviews → score = `m`; first review; multi-review avg)
- [ ] T010 [P] [US1] Unit tests that create path calls hook with tx and rolls back when hook fails in `review-bizfinder/internal/review/service_test.go`
- [ ] T011 [US1] Integration tests (`//go:build integration`) in `review-bizfinder/internal/repository/postgres/` (or ranking package): after insert+refresh in one tx, `business.businesses` aggregates match expected numeric scales; failed path does not update
- [ ] T012 [US1] E2E (`//go:build e2e`) in `review-bizfinder/`: POST create 201 then assert business aggregates via SQL or business GET; POST without `X-User-Id` / duplicate → aggregates unchanged (SC-001, SC-005)

### Implementation for User Story 1

- [ ] T013 [US1] Implement `ranking.RefreshBusiness` (or hook adapter) in `review-bizfinder/internal/ranking/` using postgres ranking repo + formula; implement `ReviewChangedHook` that calls it with the create tx
- [ ] T014 [US1] Wire concrete ranking hook in `review-bizfinder/cmd/api.go` (replace nop for API process)
- [ ] T015 [US1] Align create success semantics with `specs/002-business-ranking/contracts/ranking-side-effects.md` (201 only after refresh committed; document side effect in review Swag/`@Description` if present)

**Checkpoint**: US1 MVP — create updates aggregates; failure cases leave them alone

---

## Phase 4: User Story 2 — Browse businesses ordered by ranking (Priority: P1)

**Goal**: `GET /businesses` defaults to `ranking_score DESC, id ASC`; optional `sort=name` keeps alphabetical; invalid `sort` → 400

**Independent Test**: Seed/set distinct `ranking_score` values; list with default/`sort=ranking` returns descending order with id tie-break; `sort=name` alphabetical (quickstart scenario 4; contract `business-list-sort.yaml`)

### Tests for User Story 2

- [ ] T016 [P] [US2] Unit/query tests for ORDER BY clauses in `business-bizfinder/internal/repository/postgres/business_query_test.go` (default ranking; `sort=name`; tie-break `id ASC`)
- [ ] T017 [P] [US2] Handler validation tests for invalid `sort` → 400 in `business-bizfinder/internal/business/handler_test.go`
- [ ] T018 [US2] Integration/e2e list order test in `business-bizfinder/` (`//go:build integration` or `e2e`): ≥5 businesses with distinct scores → 100% adjacent pairs respect DESC ranking (SC-002)

### Implementation for User Story 2

- [ ] T019 [P] [US2] Add `Sort` to list request types in `business-bizfinder/internal/domain/` (`ranking` | `name`; default `ranking` when omitted) per `contracts/business-list-sort.yaml`
- [ ] T020 [US2] Extend `BusinessQuery` + `buildQueryGetBusinesses` in `business-bizfinder/internal/repository/postgres/business.go` for `ORDER BY ranking_score DESC, id ASC` vs `name ASC, id ASC`
- [ ] T021 [US2] Parse `sort` query in `business-bizfinder/internal/business/handler.go` / service; reject unknown values with 400; default omitted → ranking
- [ ] T022 [US2] Regenerate Swag docs under `business-bizfinder/docs/` (`make docs/business`) documenting `sort` enum and default ranking

**Checkpoint**: Ranked browse works even if scores were set by US1 or SQL fixtures

---

## Phase 5: User Story 3 — Ranking formula understandable and testable (Priority: P2)

**Goal**: Documented Bayesian formula/constants; automated fixture proves many solid reviews outrank a single perfect review when the formula says so

**Independent Test**: Read `review-bizfinder/README.md` for formula/`C`/`m`/tie-break in under 2 minutes (SC-004); run Bayesian fixture test (SC-003)

### Tests for User Story 3

- [ ] T023 [P] [US3] Unit test Bayesian relative order in `review-bizfinder/internal/ranking/formula_test.go`: business with many solid ratings ranks above business with a single extreme 5 under `C=10` and documented `m` (SC-003)
- [ ] T024 [US3] Integration/e2e fixture (optional reinforcement) in `review-bizfinder/` that persists two businesses’ reviews and asserts stored `ranking_score` order matches formula

### Implementation for User Story 3

- [ ] T025 [US3] Document formula, `C = 10`, global/`3.5` fallback for `m`, raw vs Bayesian fields, and list tie-break (`ranking_score DESC, id ASC`) in `review-bizfinder/README.md` (FR-007)
- [ ] T026 [P] [US3] Add short cross-link/note in root `README.md` pointing to review ranking docs (if root already mentions ranking columns)

**Checkpoint**: Formula is discoverable without reading source; Bayesian order covered by tests

---

## Phase 6: User Story 4 — Periodic reconciliation of ranking drift (Priority: P3)

**Goal**: On-demand CLI recomputes all business aggregates from `review.reviews` (idempotent)

**Independent Test**: Drift a business row with SQL; run reconcile; aggregates match fresh recalculation (quickstart scenario 7; SC-006)

### Tests for User Story 4

- [ ] T027 [P] [US4] Unit/integration test for `ReconcileAll` / per-business refresh repairing intentional drift in `review-bizfinder/internal/ranking/` or postgres ranking tests (`//go:build integration` as needed)

### Implementation for User Story 4

- [ ] T028 [US4] Implement `ReconcileAll` in `review-bizfinder/internal/ranking/` (all businesses including zero-review rows → prior score `m`) reusing `RefreshBusiness`
- [ ] T029 [US4] Add Cobra subcommand `reconcile-ranking` in `review-bizfinder/cmd/reconcile_ranking.go` registered from `review-bizfinder/cmd/root.go`
- [ ] T030 [US4] Add Makefile target `reconcile/ranking` invoking the review binary/subcommand; mention usage in `review-bizfinder/README.md`

**Checkpoint**: Drift repair works without touching create/list happy paths

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: End-to-end validation and small consistency fixes

- [ ] T031 [P] Walk `specs/002-business-ranking/quickstart.md` smoke scenarios (create→aggregates, fail unchanged, ranked list, docs, reconcile) and fix gaps
- [ ] T032 [P] Update `stories/05-ranking.md` acceptance checkboxes / notes if desired once DoD met (optional backlog sync; do not block merge)
- [ ] T033 Confirm no ES/CDC/gateway scope creep; ranking fields remain SoT for later story 06 consumers

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup — **BLOCKS** all user stories
- **US1 (Phase 3)**: After Foundational — MVP
- **US2 (Phase 4)**: After Foundational — can proceed in parallel with US1 if list tests use SQL-seeded scores; for full demo prefer US1 first
- **US3 (Phase 5)**: Prefers formula from Phase 2 + US1 refresh behavior; docs can start after T004
- **US4 (Phase 6)**: Depends on `RefreshBusiness` from US1 (T013)
- **Polish (Phase 7)**: After desired stories complete

### User Story Dependencies

- **US1 (P1)**: No dependency on other stories — MVP
- **US2 (P1)**: Independently testable with fixture scores; production value with US1
- **US3 (P2)**: Uses formula from foundational; documents + Bayesian fixture
- **US4 (P3)**: Reuses US1 refresh implementation

### Within Each User Story

- Tests first where listed; ensure they fail before implementation
- Formula/repo before hook wiring
- Hook/service before e2e
- Sort domain → repo → handler → swagger for US2

### Parallel Opportunities

- T002/T003 after T001
- T004 || T005 then T006–T008
- T009 || T010 during US1
- T016 || T017; T019 || early US2 prep while US1 finishes (different modules)
- T023 || T025/T026 for US3 docs vs tests
- T031 || T032 in polish

---

## Parallel Example: User Story 1

```text
# After Foundational:
Task: "Unit tests for formula in review-bizfinder/internal/ranking/formula_test.go"
Task: "Unit tests for hook/tx rollback in review-bizfinder/internal/review/service_test.go"

# Then implementation:
Task: "Implement ranking.RefreshBusiness + ReviewChangedHook adapter"
Task: "Wire hook in review-bizfinder/cmd/api.go"
```

## Parallel Example: User Story 2 (with US1 in parallel)

```text
# business-bizfinder (Developer B) while review ranking lands (Developer A):
Task: "Add Sort to business-bizfinder/internal/domain/"
Task: "Unit/query tests in business_query_test.go"
Task: "Handler sort validation tests in handler_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 Setup
2. Phase 2 Foundational (hook+tx + formula + ranking SQL)
3. Phase 3 US1 — create refreshes aggregates
4. **STOP and VALIDATE** via quickstart create/fail scenarios
5. Demo: POST review → GET business shows new scores

### Incremental Delivery

1. Setup + Foundational
2. US1 → aggregates on write (MVP)
3. US2 → ranked list default
4. US3 → docs + Bayesian fixture
5. US4 → reconcile CLI
6. Polish / quickstart pass

### Parallel Team Strategy

1. Together: Setup + Foundational
2. Then: Dev A = US1 (+ US3/US4); Dev B = US2 (business list sort)
3. Integrate on quickstart (both services up)

---

## Notes

- [P] = different files, no incomplete dependencies
- Do not keep post-commit hook behavior — FR-002 requires in-tx refresh
- Cross-schema `UPDATE business.businesses` from review service is intentional (constitution)
- ES/CDC/Redis out of scope (story 06+)
- Suggested MVP: **US1 only** (T001–T015)
