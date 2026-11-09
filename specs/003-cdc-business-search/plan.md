# Implementation Plan: CDC Business Search

**Branch**: `003-cdc-business-search` | **Date**: 2026-11-09 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/003-cdc-business-search/spec.md`

**Git branch (workspace)**: `feat/spec-cdc-elasticsearch`

## Summary

Add a public business search that answers from an Elasticsearch read model, kept up to date by a local CDC profile (Postgres logical WAL → Kafka → Elasticsearch sink), and fall back to the existing catalog list query when the index cannot answer. The catalog stays the source of truth. Approach: extend `business-bizfinder` (no new Go service) with `GET /businesses/search`, a small circuit breaker, and a Cobra rebuild command; add the `cdc` Compose profile and a versioned index template. Ranking math and the existing list endpoint stay as they are.

## Technical Context

**Language/Version**: Go 1.26.3 (`business-bizfinder/go.mod`)

**Primary Dependencies**: Existing Fiber v2, Cobra, pgx/`database/sql`, Squirrel, ozzo-validation, Swaggo, `log/slog`, Prometheus client, testcontainers-go. New: `github.com/elastic/go-elasticsearch/v8` v8.19.7 (official client; matches Elasticsearch 8.19). Infra: `quay.io/debezium/kafka:3.7.1.Final`, `quay.io/debezium/connect:3.7.1.Final`, Confluent Elasticsearch Sink 16.x (minimum 16.0.0) installed into that Connect image.

**Storage**: Postgres 16 remains the catalog (`business.businesses`, `wal_level=logical` on the existing `db` service). Elasticsearch 8.19.0 (already in Compose, security off) holds index `businesses`. Kafka is the change log for the `cdc` profile only. Redis is untouched.

**Testing**: Unit tests for the query body, fallback, and circuit breaker. `//go:build integration` and `//go:build e2e` with testcontainers (Postgres already used; Elasticsearch 8.19.0 container) for search hits, ranking order, empty list, catalog fallback, and reindex. The Debezium path is proven by [quickstart.md](./quickstart.md), not by CI.

**Target Platform**: Local Docker Compose (Windows or Linux) plus `go run` / Make, same as today

**Project Type**: HTTP endpoint and operator tooling inside the existing `business-bizfinder` service, plus a Compose profile for the capture pipeline

**Performance Goals**: Lab scale, up to 1,000 businesses. Healthy search under 1 second in 95% of acceptance runs (SC-001). Catalog change visible in search within 10 seconds with the profile running (SC-002). Unreachable index falls back within 5 seconds (SC-004).

**Constraints**: Public GET only. No JWT parsing. No new domain service. Do not change `GET /businesses` (including its 404 on an empty page). Healthy term match is word-based on name and description; fallback term match stays name `ILIKE`. Category and city/state stay exact. Order is always `ranking_score` DESC, `id` ASC. `make deps/up` must keep working without the `cdc` profile.

**Scale/Scope**: One search route, one index template, two Connect connectors, one reindex command, runbook in the business README and the root README. No geo filter, no Redis cache, no gateway, no frontend.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | `cdc` profile and `make deps/cdc`; no cloud, no multi-region gate |
| II Architecture boundaries | PASS | Catalog stays Postgres. Search index is the CDC read model the constitution already requires. Kafka and Connect are that pipeline, not a third domain service. No Go auth service. Redis left for story 07 |
| III Trust edge / writes | PASS | Search is a public GET. No new write. No JWT in the service |
| IV Match business patterns | PASS | handler → service → repository; Fiber route; Cobra `reindex-search`; Swaggo; slog; snake_case JSON reused from `BusinessResponse`. Official ES client is the one new library, required by story 06 and ES 8.19 |
| V Tests and incremental delivery | PASS | Unit plus integration/e2e for the HTTP and index path. Full CDC freshness is a local quickstart gate so PR CI does not need Kafka and Connect |
| Ranking ownership | PASS | This feature copies stored `avg_rating`, `review_count`, and `ranking_score`. It does not recompute them |
| Happy path without CDC | PASS | `wal_level=logical` on `db` is a restart-safe setting. Kafka and Connect stay behind profile `cdc`. Missing index uses catalog fallback |

**Post–Phase 1 re-check**: PASS. Contracts add only `GET /businesses/search` and the `businesses` index document. Data model does not add catalog columns. Fallback reuses `GetBusinesses`. Rebuild is a Cobra command, same shape as ranking reconcile. No constitution violation to justify.

## Project Structure

### Documentation (this feature)

```text
specs/003-cdc-business-search/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── business-search.yaml    # GET /businesses/search
│   └── search-index.md         # index document, CDC apply rules, fallback, rebuild
└── tasks.md                    # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/
├── docker-compose.yml                 # db: wal_level=logical; profile cdc: kafka, connect, inits
├── elasticsearch/
│   └── businesses-index-template.json
└── cdc/
    ├── connect.Dockerfile             # debezium/connect + ES sink plugin
    ├── postgres-source.json           # Debezium Postgres connector
    ├── elasticsearch-sink.json        # sink → index businesses
    └── register.sh                    # wait, put template, create index, POST connectors

business-bizfinder/
├── README.md                          # search rules, fallback, reindex
├── cmd/
│   ├── api.go                         # register GET /businesses/search before :id
│   └── reindex_search.go              # Cobra: drop, create, bulk from catalog
└── internal/
    ├── domain/                        # SearchBusinessesRequest (no sort)
    ├── business/
    │   ├── handler.go                 # query params, 200 [], 400, 500
    │   └── service.go                 # index first, catalog fallback, breaker
    ├── search/                        # ES query body, client, breaker, bulk
    └── repository/postgres/           # reused by fallback and reindex; no new list SQL

Makefile                               # deps/cdc, reindex/search
README.md                              # how to start profile cdc
```

**Structure Decision**: Search lives in `business-bizfinder` because that service already owns the public business read. Capture stays in Compose under profile `cdc`, which story 01 reserved and story 06 now fills. The existing list repository is the fallback; a second SQL query is not added.

## Complexity Tracking

> No constitution violations requiring justification.
