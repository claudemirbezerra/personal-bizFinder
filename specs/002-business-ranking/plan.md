# Implementation Plan: Business Ranking

**Branch**: `002-business-ranking` | **Date**: 2026-11-05 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/002-business-ranking/spec.md`

**Git branch (workspace)**: `feat/plan-task-business-ranking`

## Summary

Materialize business ranking on write and consume it on list: implement a real `OnReviewChanged` that recalculates `avg_rating`, `review_count`, and Bayesian `ranking_score` on `business.businesses` inside the same Postgres transaction as review create; make `GET /businesses` default to `ranking_score DESC, id ASC`; document the formula; cover aggregate + Bayesian order with tests; add an on-demand reconciliation command for drift. Approach: extend existing `review-bizfinder` + `business-bizfinder` modules (no new service); keep cross-schema SQL in the review write path per constitution.

## Technical Context

**Language/Version**: Go 1.26.3 (match `review-bizfinder` / `business-bizfinder` `go.mod`)

**Primary Dependencies**: Existing stacks — Fiber v2, Cobra, pgx/`database/sql`, Squirrel, ozzo-validation, Swaggo, testcontainers-go; no new frameworks

**Storage**: Shared Postgres 16 — read `review.reviews`, update `business.businesses` aggregate columns (schema already present in `000002`); optional index migration on `ranking_score` if list sort warrants it

**Testing**: Unit (formula + service with mocks); `-tags=integration` / `-tags=e2e` with testcontainers: create review → assert business row aggregates; list with `sort=ranking`; Bayesian fixture; reconcile against drifted row

**Target Platform**: Linux containers + local Make/`go run` (same as today)

**Project Type**: Cross-cutting change across two existing HTTP microservices in the monorepo (`review-bizfinder`, `business-bizfinder`)

**Performance Goals**: Lab scale — aggregate refresh on create comfortably under 1s locally; full reconcile acceptable as batch CLI

**Constraints**: Same transactional boundary for review insert + aggregate update (FR-002); no JWT in services; no ES/CDC (story 06); ranking math owned by review path; business service only changes default/explicit sort; constitution IV layout parity

**Scale/Scope**: Hook implementation + ranking SQL in review; list `sort` query in business; README formula docs; optional reconcile Cobra subcommand; no new public write endpoints

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Make + Compose deps; on-demand reconcile CLI; no cloud gate |
| II Architecture boundaries | PASS | No new domain service; Postgres SoT; ES out of scope; ranking on review flow as constitution table states |
| III Trust edge / writes | PASS | No new public writes; review create auth unchanged (`X-User-Id`); ranking is internal to trusted write path |
| IV Match business patterns | PASS | handler→service→repo; Squirrel/pgx; Cobra subcommand for reconcile; snake_case JSON already exposes ranking fields |
| V Tests & incremental delivery | PASS | unit + integration/e2e for aggregates, sort, Bayesian fixture |
| Ranking ownership | PASS | Updates in review write path; business list consumes columns |
| No separate auth service | PASS | Unchanged |

**Post–Phase 1 re-check**: PASS — contracts only add list `sort` and document ranking side effects on existing create; data model uses existing columns; cross-schema update justified by constitution; hook moved into-tx (research R1) satisfies FR-002 without new services.

## Project Structure

### Documentation (this feature)

```text
specs/002-business-ranking/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── business-list-sort.yaml      # GET /businesses sort contract delta
│   └── ranking-side-effects.md      # create → aggregate side effects
└── tasks.md                         # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
review-bizfinder/
├── README.md                        # ranking formula + C/m defaults
├── cmd/
│   ├── api.go                       # wire RankingHook into service
│   └── reconcile_ranking.go         # optional Cobra: recompute all aggregates
└── internal/
    ├── review/
    │   ├── hook.go                  # ReviewChangedHook(+tx) 
    │   └── service.go               # call hook before Commit
    ├── ranking/                     # NEW: formula, RefreshBusiness, ReconcileAll
    └── repository/postgres/
        └── ranking.go               # SELECT aggregates from review.reviews; UPDATE business.businesses

business-bizfinder/
├── internal/
│   ├── domain/                      # Sort on list request (ranking|name)
│   ├── business/handler.go          # ?sort= query; default ranking
│   └── repository/postgres/business.go  # ORDER BY ranking_score DESC, id ASC
└── docs/                            # swag regenerate

infra/migrate/migrations/            # optional 000005 idx ranking_score (if chosen in research)
Makefile                             # reconcile/ranking target
```

**Structure Decision**: Keep ranking calculation in `review-bizfinder` (write-path owner). Keep sort consumption in `business-bizfinder`. Do not add a third Go service or move ranking into CDC.

## Complexity Tracking

> No constitution violations requiring justification.
