# Implementation Plan: Review Service

**Branch**: `001-review-service` | **Date**: 2026-10-28 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-review-service/spec.md`

## Summary

Deliver the second domain service, `review-bizfinder`, so lab users can create and list reviews for a business with at most one review per author per business. Approach: clone the patterns of `business-bizfinder` (Fiber + Cobra + pgx/Squirrel + ozzo + Swag + testcontainers), consume the existing `review.reviews` schema, require trusted `X-User-Id` on create (no JWT in-process), map unique violations to 409, and leave a no-op `OnReviewChanged` hook for story 05 ranking.

## Technical Context

**Language/Version**: Go 1.26.3 (match `business-bizfinder/go.mod`)

**Primary Dependencies**: Fiber v2, Cobra, pgx/v5 (`database/sql`), Squirrel, ozzo-validation/v4, Swaggo, prometheus client, testcontainers-go, go-cmp

**Storage**: Existing Postgres 16 shared DB — schema `review.reviews` (migrations already in `infra/migrate`); no new migration in this feature

**Testing**: `go test` unit (untagged); `-tags=integration` repo tests; `-tags=e2e` HTTP+DB; testcontainers Postgres applying migrations

**Target Platform**: Linux containers (distroless) + local Windows/macOS via `go run` / Make

**Project Type**: Web service (HTTP JSON microservice) in monorepo folder `review-bizfinder/`

**Performance Goals**: Lab scale — single-digit RPS is fine; list first page comfortably under 1s locally

**Constraints**: No Go auth service; no JWT parsing; POST requires `X-User-Id`; rating 1–5; UNIQUE → 409; constitution IV layout parity with business; Compose deps-only (API via Make)

**Scale/Scope**: One new Go module; 4 HTTP endpoints (+ metrics/swagger like business); ranking logic out of scope

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Compose deps + Make run; no cloud gate |
| II Architecture boundaries | PASS | Second Go domain service; shared Postgres schemas; no new edge/IdP |
| III Trust edge / writes | PASS | `X-User-Id` on POST; 401 if missing; one review/user/business; rating 1–5 |
| IV Match business patterns | PASS | Fiber/Cobra/handler→service→repo; story chi ignored |
| V Tests & incremental delivery | PASS | unit + integration + e2e; Dockerfile; Makefile targets |
| No separate auth service | PASS | Header trust only |
| Ranking not fully in scope | PASS | Extension hook only (FR-010) |

**Post–Phase 1 re-check**: PASS — contracts/data-model keep bigint `user_id` until story 08; OpenAPI documents header; no gateway/front in design.

## Project Structure

### Documentation (this feature)

```text
specs/001-review-service/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── openapi.yaml
└── tasks.md                 # created by /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
review-bizfinder/
├── main.go
├── go.mod
├── Dockerfile
├── cmd/
│   ├── root.go
│   └── api.go                 # CreateApp, routes, Listen
├── docs/                      # swag output
└── internal/
    ├── common/                # env + HTTP helpers (adapted from business)
    ├── domain/                # Review DTOs + validation
    ├── review/                # handlers, service, OnReviewChanged
    ├── repository/            # tx interfaces
    ├── repository/postgres/   # squirrel/pgx queries on review.reviews
    └── testutil/              # testcontainers (integration || e2e)

infra/migrate/migrations/      # unchanged (consume 000001–000004)
Makefile                       # add run/review, docs/review, docker/build-review
```

**Structure Decision**: Mirror `business-bizfinder` as a sibling module under `review-bizfinder/` (replace empty stub). Do not use story’s `services/review/` path.

## Complexity Tracking

> No constitution violations requiring justification.
