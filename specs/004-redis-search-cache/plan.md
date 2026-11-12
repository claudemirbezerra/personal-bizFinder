# Implementation Plan: Search Result Cache

**Branch**: `004-redis-search-cache` | **Date**: 2026-11-12 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/004-redis-search-cache/spec.md`

**Git branch (workspace)**: `feat/specify-redis`

## Summary

Serve a repeated public search and a repeated business detail from the Redis 7 container that `make deps/up` already starts. A miss still uses today’s search path (Elasticsearch, then the catalog). Only a successful healthy-index page is stored, for 120 seconds. A successful detail is stored for 5 minutes. If Redis is unset, slow, or down, the API answers anyway. No new container, no volume, no cloud cache, and no new write route.

## Technical Context

**Language/Version**: Go 1.26.3 (`business-bizfinder/go.mod`)

**Primary Dependencies**: Existing Fiber v2, Cobra, pgx, Squirrel, ozzo-validation, Swaggo, `log/slog`, Prometheus client (search counters already registered), testcontainers-go. New runtime dependency: `github.com/redis/go-redis/v9` v9.23.0. Test-only: `github.com/alicebob/miniredis/v2` v2.40.0.

**Storage**: Postgres stays the catalog. Elasticsearch stays the search read model. Redis 7 Alpine (`infra/docker-compose.yml` service `redis`, port `6379`, no volume, no password) holds two key families: `search:v1:{sha256}` for 120 seconds and `business:{id}` for 5 minutes. No schema migration.

**Testing**: Unit tests in `internal/cache` and `internal/business` against miniredis (hit, miss, case-folded term, fallback not stored, TTL via `FastForward`, detail forget, Redis error). Existing search integration/e2e stay on the index and the catalog and do not require Redis. The Compose Redis path is proven by [quickstart.md](./quickstart.md), not by a new testcontainers module.

**Target Platform**: Local Docker Compose (Windows or Linux) plus `go run` / Make, same as today

**Project Type**: Cache-aside inside the existing `business-bizfinder` service. No new process and no Compose change.

**Performance Goals**: Lab scale. A cache hit returns the same JSON body in under 300 milliseconds in 95% of acceptance runs (SC-001). Each Redis command gives up after 200 milliseconds so a dead cache cannot consume the search time already promised (under 1 second on a healthy index, within 5 seconds on catalog fallback).

**Constraints**: Public GETs only. JSON bodies, status codes, matching, ranking, and paging stay as they are. Do not cache the business list or reviews. Do not cache catalog-fallback answers, errors, or rejected searches. Do not open the Elasticsearch circuit breaker because Redis failed. Do not add Prometheus series in this feature. Do not create a cloud resource. Empty `REDIS_URL` leaves the client nil so `go test` stays deterministic.

**Scale/Scope**: One cache package, two read paths (`SearchBusinesses`, `GetBusinessById`), one forget hook with no public update/delete route yet, env documentation, Swaggo notes. No single-flight, no search-key invalidation on catalog change, no Redis health gate.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Uses the Redis 7 container from story 01. No ElastiCache, no Terraform, no paid cache. A missing client is an env value, not a new deployment |
| II Architecture boundaries | PASS | Cache-aside stays inside `business-bizfinder`. Postgres remains the source of truth. Elasticsearch remains the search read model. Redis is not a third domain service. Kong and Keycloak are untouched |
| III Trust edge / writes | PASS | No new public write. Search and detail stay public GETs. The service still does not parse JWT. Forget is an in-process call, not an endpoint |
| IV Match business patterns | PASS | handler → service → repository. Redis is not added to the Postgres repository (the `TODO add redis later` on that struct is removed so it is not implemented there). slog for the operator signal. Swaggo text updated; response structs unchanged. go-redis v9 is the one new runtime library, and it is the client story 07 names |
| V Tests and incremental delivery | PASS | Hit, miss, expiry, and fail-open are unit-tested with miniredis. Existing Postgres and Elasticsearch testcontainers suites keep their current tags. CI does not gain a Redis container. Observability dashboards stay with story 12 |
| Search ownership | PASS | This feature does not change index matching, catalog fallback, or `business_search_requests_total` semantics. A hit does not increment that counter, because the index and the catalog were not called |
| Happy path without Redis | PASS | Empty `REDIS_URL` or a dead Redis still returns search and detail. `/health` does not check Redis |

**Post–Phase 1 re-check**: PASS. Contracts do not add a route or a response field. The data model adds no catalog column. Fallback answers stay uncached, so a recovered index is used on the next miss. Detail removal is a `DEL` of `business:{id}` from the service, and public update/delete routes are explicitly not part of this feature because the service does not have them. No constitution violation to justify.

## Project Structure

### Documentation (this feature)

```text
specs/004-redis-search-cache/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── cache-behavior.md    # keys, TTL, what is stored, log signal, fail-open
└── tasks.md                 # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
business-bizfinder/
├── README.md                         # REDIS_URL, lifetimes, fail-open, stale search
├── internal/
│   ├── common/common.go              # REDIS_URL default "" (unset disables the client)
│   ├── cache/
│   │   ├── redis.go                  # go-redis client, Get/Set/Del, 200ms bound
│   │   └── redis_test.go             # miniredis
│   ├── business/
│   │   ├── service.go                # cache outside the search breaker
│   │   ├── handler.go                # Swaggo notes only; same status codes
│   │   └── service_*_test.go         # hit does not call the index; fallback not stored
│   └── repository/postgres/business.go  # remove the Redis TODO; no Redis field
├── .env.example                      # REDIS_URL=redis://localhost:6379/0

infra/docker-compose.yml              # unchanged redis:7-alpine service
```

**Structure Decision**: The cache sits in the business service, next to the search client, because that service already owns both public reads. The Postgres repository keeps SQL only. Compose already publishes Redis, so this feature does not add a service, a profile, or a volume.

## Complexity Tracking

> No constitution violations requiring justification.
