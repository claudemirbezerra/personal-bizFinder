---
description: "Task list for search result cache implementation"
---

# Tasks: Search Result Cache

**Input**: Design documents from `/specs/004-redis-search-cache/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Included. Story 07, plan.md, and constitution V require unit tests for hit, miss, TTL, and fail-open. Use miniredis, not a new testcontainers Redis module. Write each story’s tests first and confirm they fail before the implementation tasks for that story.

**Organization**: Phases by user story (US1→US4). Paths relative to repo root. `service.go` and `internal/cache/redis.go` are shared, so story implementation is sequential even when tests sit in new files.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Module pins and the env switch the lab and the tests both use

- [X] T001 [P] Add `require github.com/redis/go-redis/v9 v9.23.0` and `require github.com/alicebob/miniredis/v2 v2.40.0` to `business-bizfinder/go.mod` and update `business-bizfinder/go.sum` (research R1, R8)
- [X] T002 [P] Add `REDIS_URL` with default `""` to the config map in `business-bizfinder/internal/common/common.go`. Empty means the cache client is not constructed (research R3)
- [X] T003 [P] Add `REDIS_URL=redis://localhost:6379/0` to `.env.example`, with a comment that an empty value disables the cache client and that this URL is the Redis already published by `make deps/up` on port `6379`. Do not add a cloud endpoint

**Checkpoint**: `go test` still compiles, and a process with no `REDIS_URL` does not dial Redis

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: One Redis client, outside the search breaker, shared by every story

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T004 Implement the client constructor in `business-bizfinder/internal/cache/redis.go` using `redis.ParseURL`. An empty `REDIS_URL` returns a nil cache and no error. A non-empty URL still returns a client when dial or Ping would fail (do not drop the client after a failed startup Ping). Options: `ContextTimeoutEnabled: true`, `DialTimeout` / `ReadTimeout` / `WriteTimeout` of 200 milliseconds, `MaxRetries: -1`, `PoolSize` 10, no `MinIdleConns`. Every command uses a child `context.WithTimeout(parent, 200ms)` and must not cancel the parent. `redis.Nil` is a miss, not an error. Log `redis cache enabled` or `redis cache disabled` at startup and do not log the URL (research R3)
- [X] T005 [P] Remove the comment `TODO add redis later` from `businessRepositoryImpl` in `business-bizfinder/internal/repository/postgres/business.go`. Do not add a Redis field or a Redis call to that repository (research R2)

**Checkpoint**: The cache package constructs a nil client for an empty URL. Search and detail behavior are unchanged

---

## Phase 3: User Story 1 — Repeat a popular search without waiting again (Priority: P1) 🎯 MVP

**Goal**: A second identical successful index search within 120 seconds returns the stored page and does not call the index or the catalog

**Independent Test**: Run one successful search against a healthy search index, repeat the same search at once, and confirm the result body matches while the index and the catalog are not consulted again

### Tests for User Story 1

- [X] T006 [P] [US1] Unit tests in `business-bizfinder/internal/cache/search_test.go` with miniredis. Stored search page constraints from `data-model.md`: identity is the lowercased term, exact category, exact location, page, and page size after the defaults the search already applies; key is `search:v1:` plus the hex SHA-256 of the canonical JSON `{"q","category","location","page","size"}`; value is a JSON array of public business summaries and an empty success is `[]`; life is 120 seconds from the `SET`; every visitor shares it and the key has no user id. Assert `Cafe` and `cafe` are one key, `São Paulo` and `Sao Paulo` are two keys, a different page or size is a different key, and `sort` is not part of the identity. A JSON decode error is treated as a miss
- [X] T007 [P] [US1] Unit tests in `business-bizfinder/internal/business/service_search_cache_test.go`: the second identical index search, including a successful empty list, does not call the search client, the breaker, the catalog, or `search.RecordBackend`, and the slog text line contains `cache_result=hit` with no `search_backend`. A different term, category, location, page, or size calls the index again. `GetBusinesses` is not served from this cache. Capture logs with a slog text handler the way `business-bizfinder/internal/business/handler_search_test.go` already does

### Implementation for User Story 1

- [X] T008 [US1] Implement search `Get`/`Set` in `business-bizfinder/internal/cache/redis.go` for the identity, key, value, and 120-second life asserted in T006. `q` is `strings.ToLower` of the term. Category and location are not lowercased. Page and size used in the key are the values after the defaults already applied in `SearchBusinesses` (below 1 becomes page 1 and size 10)
- [X] T009 [US1] In `SearchBusinesses` in `business-bizfinder/internal/business/service.go`, consult the cache before the breaker. A hit returns the stored slice, including `[]`, and does not call the search client, the breaker, the catalog, or `search.RecordBackend`. A miss keeps today’s index-then-catalog path. `SET` only after a successful Elasticsearch answer, including zero hits. Do not `SET` a catalog-fallback page, an error, or a rejected request. Log `msg="business search"` with `cache_result=hit` or `cache_result=miss`. On a miss, keep the existing `search_backend` value (`elasticsearch` or `catalog`). Do not wrap `GetBusinesses`
- [X] T010 [US1] Construct the cache from `REDIS_URL` inside `NewService` in `business-bizfinder/internal/business/service.go`. In `TestSearchBusinessesEmptyURLUsesCatalog` in `business-bizfinder/internal/business/service_search_test.go`, set `REDIS_URL` to empty for the test and restore it so `NewService` leaves the cache nil
- [X] T011 [US1] Update the `SearchBusinesses` godoc in `business-bizfinder/internal/business/handler.go` to say a repeat inside the lifetime may be served from the cache and that the page may be up to 120 seconds behind a fresh search. Do not change status codes, query rules, or the JSON fields

**Checkpoint**: US1 passes with miniredis. Expiry, fail-open, and detail are not required yet

---

## Phase 4: User Story 2 — A stored search expires and can be stale until then (Priority: P1)

**Goal**: After 120 seconds the next identical search loads a fresh index answer. Until then the stored page may disagree with the catalog. A catalog-fallback answer is never replayed

**Independent Test**: Store a successful search, fast-forward until it is older than 120 seconds, repeat it, and confirm the new answer matches a fresh search. Separately, change the index answer while the key is still inside its life and confirm the repeat keeps the stored page

### Tests for User Story 2

- [X] T012 [P] [US2] Unit tests in `business-bizfinder/internal/business/service_search_ttl_test.go` using miniredis `FastForward`. After more than 120 seconds the next search calls the index, stores that new answer, and a following repeat returns the new answer without calling the index. A fast-forward of less than 120 seconds still returns the stored page and does not call the index, even if the index would now return different rows. When the index fails and the catalog answers, the immediate repeat calls the search path again and is not `cache_result=hit`. No test sleeps 120 seconds

### Implementation for User Story 2

- [X] T013 [US2] In `business-bizfinder/internal/cache/redis.go` and `business-bizfinder/internal/business/service.go`, keep the search `SET` TTL at 120 seconds from that `SET`, and do not delete `search:v1:*` when a business changes. The catalog-fallback branch must not call search `SET`. State transitions from `data-model.md`: `absent --index success--> stored --120s or overwrite--> absent` and `absent --fallback, error, or rejected--> absent`

**Checkpoint**: US1 and US2 pass together. A stored search can be stale, and fallback pages are not stored

---

## Phase 5: User Story 3 — Search still answers when the cache is unavailable (Priority: P1)

**Goal**: A disabled, slow, or failing cache does not fail the search, does not open the Elasticsearch breaker, and starts storing again after it recovers

**Independent Test**: Stop or block the cache, repeat a search the index or the catalog can answer, and confirm success. Then make the cache available and confirm the next eligible index search is stored

### Tests for User Story 3

- [X] T014 [P] [US3] Unit tests in `business-bizfinder/internal/business/service_search_failopen_test.go`: empty `REDIS_URL` logs `cache_result=bypass` and `reason=disabled` and still returns the search-path answer; a cache `Get` error still returns the index answer, does not call `breaker` with that error, and logs `cache_result=bypass`; a cache `Set` error still returns the index answer and logs `msg="cache store failed"` without changing `cache_result`; after a later successful cache, the next index success is stored and the following repeat is `cache_result=hit`
- [X] T015 [P] [US3] Unit tests in `business-bizfinder/internal/cache/failopen_test.go`: constructing the client against a closed address returns a non-nil client; a `Get` against a closed miniredis or a closed port returns an error in under 1 second (the implementation budget is 200 milliseconds) and leaves the client non-nil

### Implementation for User Story 3

- [X] T016 [US3] In `business-bizfinder/internal/business/service.go`, keep cache `Get` and `Set` outside `breaker.Do`. On a disabled cache or a cache read error, set `cache_result=bypass` and `reason` (`disabled` when the cache is nil) and continue on the parent context. On `Set` failure, `slog.Warn` with `msg="cache store failed"` and still return the visitor’s answer. Do not assign the cache field to nil after an error. Do not call Redis from `HealthHandler` in `business-bizfinder/cmd/api.go`

**Checkpoint**: US1–US3 pass. Search meets the story 07 acceptance bar without the detail cache

---

## Phase 6: User Story 4 — Repeat a business detail, and drop it when that business is written (Priority: P2)

**Goal**: A repeated detail within 5 minutes skips the catalog. A forget removes `business:{id}`. Insert does not forget, and a missing business is not stored

**Independent Test**: Open one business twice and confirm the second read does not use the catalog. Forget that id and confirm the next read uses the catalog. A not-found id is not served from the cache on the repeat

### Tests for User Story 4

- [X] T017 [P] [US4] Unit tests in `business-bizfinder/internal/cache/detail_test.go` with miniredis. Stored business detail constraints from `data-model.md`: key is `business:{id}` where `id` is the trimmed path id, not a hash; value is a JSON object of one public business detail; life is 5 minutes from the `SET`, or sooner when this service forgets the key; a missing business is not stored and a not-found error does not create a key. `Forget` deletes only that id
- [X] T018 [P] [US4] Unit tests in `business-bizfinder/internal/business/service_detail_cache_test.go`: the second successful `GetBusinessById` does not call the repository and logs `msg="business detail"` `cache_result=hit` `business_id`; a not-found error and any other detail error are not stored and the repeat calls the repository; `ForgetCachedDetail` removes the key so the next read uses the catalog; a failed forget returns nil and logs the error; `InsertBusiness` does not call forget; a cache read error still returns the catalog detail and logs `cache_result=bypass`

### Implementation for User Story 4

- [X] T019 [US4] Implement detail `Get`, `Set`, and `Forget` in `business-bizfinder/internal/cache/redis.go` for the key, JSON object, 5-minute life, and not-found rule asserted in T017. `DEL` uses the same 200 millisecond child context. State transitions from `data-model.md`: `absent --successful detail read--> stored --5 min, or DEL--> absent`, `absent --not found or error--> absent`, and `stored --DEL failed--> stored until the life ends`
- [X] T020 [US4] In `business-bizfinder/internal/business/service.go`, cache `GetBusinessById` the same way as search: hit skips the repository; only a successful detail is stored; not-found and other errors are not stored. Add `ForgetCachedDetail(ctx, id)` on `BusinessServiceImpl` only. Do not add it to the `BusinessService` interface and do not add a route. `ForgetCachedDetail` returns nil when Redis fails, and logs that failure. `InsertBusiness` does not call it. A cache read error still reads the catalog
- [X] T021 [US4] Update the `GetBusinessById` godoc in `business-bizfinder/internal/business/handler.go` to say a repeat within 5 minutes may be served from the cache, and that the detail may stay cached for up to 5 minutes when a ranking change is written outside this service. Do not change the 200, 404, or 500 behavior

**Checkpoint**: Detail hit, miss, and forget pass. There is still no public update or delete route

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Operator documentation and the quickstart test command

- [ ] T022 [P] Document the cache in `business-bizfinder/README.md`: `REDIS_URL`, empty URL disables the client, search life 120 seconds, detail life 5 minutes, `cache_result` values `hit` / `miss` / `bypass`, fail-open, catalog-fallback pages are not stored, search keys are not deleted on a catalog change, this service has no public update or delete so detail forget is the `ForgetCachedDetail` hook, review ranking writes may leave `business:{id}` until the TTL, and nothing in this feature is created in a cloud account
- [ ] T023 [P] Regenerate Swagger under `business-bizfinder/docs/` with `make docs/business` so the T011 and T021 godoc text is in the generated docs
- [ ] T024 Run `go test ./internal/cache/ ./internal/business/ -count=1` from `business-bizfinder` and confirm the quickstart section 2 expectations: hit does not call the index, fast-forward past 120 seconds calls the index again, a catalog-fallback answer is not stored, a Redis error still returns the index answer, and a stored detail is gone after forget

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Phase 1 — blocks all user stories
- **US1 (Phase 3)**: Depends on Phase 2 — no dependency on US2–US4
- **US2 (Phase 4)**: Depends on US1, because expiry and staleness act on the stored search page
- **US3 (Phase 5)**: Depends on US1, because fail-open wraps the same search path. Implement after US2 so `service.go` is not edited by two stories at once
- **US4 (Phase 6)**: Depends on Phase 2. It does not require a stored search page. Implement after US3 so `redis.go` and `service.go` stay sequential
- **Polish (Phase 7)**: Depends on the stories you intend to ship. README and Swagger should wait until T011 and T021 if detail ships in the same change

### User Story Dependencies

- **US1 (P1)**: First story after the foundation. MVP
- **US2 (P1)**: Needs the search `SET` from US1
- **US3 (P1)**: Needs the search path from US1. Independent of detail
- **US4 (P2)**: Needs the cache client from Phase 2, not the search stories. Sequenced after US3 only because it edits the same files

### Within Each User Story

- Tests are written and fail before that story’s implementation tasks
- Cache key behavior before the service wiring
- Service wiring before godoc text
- Do not start the next story’s edits to `service.go` or `redis.go` until the current story’s checkpoint passes

### Parallel Opportunities

- T001, T002, and T003 touch different files
- T005 can run beside T004
- T006 and T007 can run together before US1 implementation
- T014 and T015 can run together before US3 implementation
- T017 and T018 can run together before US4 implementation
- T022 and T023 can run together after the godoc tasks
- Do not parallelize T008, T009, T013, T016, T019, or T020; they share `redis.go` or `service.go`

---

## Parallel Example: User Story 1

```bash
# Tests first, different files:
Task: "Unit tests in business-bizfinder/internal/cache/search_test.go"
Task: "Unit tests in business-bizfinder/internal/business/service_search_cache_test.go"

# Then, in order, same packages:
Task: "Implement search Get/Set in business-bizfinder/internal/cache/redis.go"
Task: "Wire SearchBusinesses in business-bizfinder/internal/business/service.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Finish Phase 1 and Phase 2
2. Finish Phase 3
3. Stop and run `go test ./internal/cache/ ./internal/business/ -count=1 -run SearchCache`
4. Demo a repeated search before expiry, fail-open, and detail

### Incremental Delivery

1. Setup + foundation → client exists, searches unchanged
2. US1 → repeated index search is a hit
3. US2 → 120-second life and accepted staleness
4. US3 → Redis loss does not fail search
5. US4 → detail cache and forget hook
6. Polish → README, Swagger, full package tests

Story 07’s acceptance (hit, TTL, fail-open) is US1–US3. US4 is the optional detail slice.

### Parallel Team Strategy

1. Together: Phase 1 and Phase 2
2. One person writes the test files T006, T007, T012, T014, T015, T017, and T018
3. One person lands `redis.go` and `service.go` in order US1 → US2 → US3 → US4
4. Polish after both finish

---

## Notes

- [P] tasks use different files and do not depend on an unfinished task
- Do not edit `infra/docker-compose.yml`. Do not add a Redis volume, password, profile, or cloud resource
- Do not add `PUT`, `PATCH`, or `DELETE /businesses/{id}`
- Do not add Prometheus series. Story 12 owns `cache_hit_total` and `cache_miss_total`
- Do not point `business-bizfinder/internal/business/handler_search_test.go` at Redis. Those e2e tests leave `REDIS_URL` unset
- Do not cache `GET /businesses` or review reads
- Commit after each phase checkpoint
