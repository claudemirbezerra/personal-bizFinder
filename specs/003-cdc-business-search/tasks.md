---
description: "Task list for CDC business search implementation"
---

# Tasks: CDC Business Search

**Input**: Design documents from `/specs/003-cdc-business-search/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Included for the Go read path. Constitution V and plan.md require unit tests plus `integration`/`e2e` for the new search endpoint, catalog fallback, and reindex. Research R9 keeps Kafka and Connect out of CI; User Story 2 is checked with quickstart.md.

**Organization**: Phases by user story (US1→US4). Paths relative to repo root.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Client module and the versioned index template the search, sink, and rebuild all use

- [X] T001 [P] Add `require github.com/elastic/go-elasticsearch/v8 v8.19.7` to `business-bizfinder/go.mod` and update `business-bizfinder/go.sum` (research R1)
- [X] T002 [P] Create `infra/elasticsearch/businesses-index-template.json` for index `businesses` with dynamic strict mapping: `id` long, `name` text (standard analyzer) plus keyword, `description` text (standard analyzer), `category`/`city`/`state`/`country` keyword, `lat`/`lng` double, `avg_rating`/`ranking_score` double, `review_count` integer, `created_at`/`updated_at` date (research R4). No `geo_point`

**Checkpoint**: Module resolves and the template file matches the search-index contract

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared search input and Elasticsearch client used by every story

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T003 [P] Add `SearchBusinessesRequest` to `business-bizfinder/internal/domain/business.go` with term, category, location, page, and size only (no sort). Constraints from `data-model.md`: `q` optional, words matched OR across name and description on the index and, on fallback, substring of name only; `category` optional exact category; `location` optional exact city or exact state; `page` integer ≥ 1, default 1, non-numeric rejected, below 1 becomes 1; `size` integer ≥ 1, default 10, non-numeric rejected, below 1 becomes 10. `sort` and `term` are not part of this query
- [X] T004 [P] Add an Elasticsearch client constructor in `business-bizfinder/internal/search/client.go` that reads `ELASTICSEARCH_URL` (empty means no client) and `ELASTICSEARCH_INDEX` (default `businesses`), with a 2 second request timeout (data-model: timeout is a failure)

**Checkpoint**: Domain request and client setup compile; no route is registered yet

---

## Phase 3: User Story 1 — Find businesses by term, category, and location (Priority: P1) 🎯 MVP

**Goal**: `GET /businesses/search` returns index hits for term, category, and location, ordered by ranking, including a successful empty list

**Independent Test**: With a known set of businesses in the search index, search by term, by category, by location, and by a combination of them, and confirm the hits and the ranking order

### Tests for User Story 1

- [X] T005 [P] [US1] Unit tests in `business-bizfinder/internal/search/query_test.go` for the JSON body: `multi_match` on `name` and `description` when `q` is set (OR); `term` filter on `category`; location filter `should` on `city` and `state` with `minimum_should_match` 1; `match_all` when no criteria; `sort` `ranking_score` desc then `id` asc; `from`/`size` from page rules. Assert `cafe` is a word query, not a substring of `Cafeteria`
- [X] T006 [P] [US1] E2E tests (`//go:build e2e`) in `business-bizfinder/internal/business/handler_search_test.go` against testcontainers Elasticsearch 8.19.0: description-only word matches; exact category; exact city or state; `Sao Paulo` does not match `paulo`; combined criteria; descending `ranking_score` with lower id first on ties; omitted page/size is page 1 size 10; no matches is `200` and `[]`; `page=abc` is `400` with message `abc is not a valid integer for page`; `sort` and `term` do not change order or matching; `GET /businesses/search` is not handled as `GET /businesses/:id`; response fields are only `id`, `name`, `description`, `category`, `city`, `state`, `avg_rating`, `review_count`, `ranking_score`

### Implementation for User Story 1

- [X] T007 [US1] Implement the query builder in `business-bizfinder/internal/search/query.go` for the body asserted in T005, using standard-analyzer text fields and keyword filters from `infra/elasticsearch/businesses-index-template.json`
- [X] T008 [US1] Implement index search in `business-bizfinder/internal/search/client.go`: run the query, map `_id` and `id` to a decimal string on `domain.BusinessResponse`, return an empty slice for zero hits, and return a typed unavailable error on timeout, transport failure, or missing index
- [X] T009 [US1] Add `SearchBusinesses` to `business-bizfinder/internal/business/service.go` that calls the search client and returns its hits. Leave catalog fallback to US3; a client error is still an error in this story
- [X] T010 [US1] Add `GET /businesses/search` in `business-bizfinder/internal/business/handler.go`: trim `q`, `category`, and `location`; reject non-numeric `page` and `size` with `common.BadRequest`; normalize page and size per T003; ignore `sort` and `term`; return `200` with `[]` when the slice is empty (do not call `common.NotFound`); Swag annotations match `specs/003-cdc-business-search/contracts/business-search.yaml`
- [X] T011 [US1] Register the search route in `business-bizfinder/cmd/api.go` before `GET /businesses/:id`
- [X] T012 [US1] Regenerate Swagger under `business-bizfinder/docs/` with `make docs/business`

**Checkpoint**: US1 is testable by loading the index directly. CDC and fallback are not required

---

## Phase 4: User Story 2 — Catalog changes become searchable quickly (Priority: P1)

**Goal**: Profile `cdc` streams `business.businesses` into index `businesses` within 10 seconds, including updates, deletes, and a single document per id

**Independent Test**: Create a business, change its name and ranking signals, then delete it, searching after each step and confirming the index follows the catalog inside the freshness window (quickstart.md sections 3–4)

### Implementation for User Story 2

- [X] T013 [P] [US2] Add `infra/cdc/connect.Dockerfile` from `quay.io/debezium/connect:3.7.1.Final` installing Confluent Elasticsearch Sink 16.x (minimum 16.0.0) into `/kafka/connect/` (research R2, R3)
- [X] T014 [P] [US2] Add `infra/cdc/postgres-source.json` for `io.debezium.connector.postgresql.PostgresConnector`: `plugin.name=pgoutput`, `database.hostname=db`, `table.include.list=business.businesses`, `topic.prefix=bizfinder`, `snapshot.mode=initial`, `decimal.handling.mode=double`, slot `bizfinder_businesses`, publication autocreate `filtered`, credentials from the local Postgres superuser, SMT `ExtractNewRecordState` with `drop.tombstones=false`, then `ExtractField$Key` on `id` (research R3, R8)
- [X] T015 [P] [US2] Add `infra/cdc/elasticsearch-sink.json`: `connection.url=http://elasticsearch:9200`, `external.resource.usage=INDEX`, `topic.to.external.resource.mapping=bizfinder.business.businesses:businesses`, `key.ignore=false`, `behavior.on.null.values=delete`, `schema.ignore=true`, `max.in.flight.requests=1` (research R3)
- [X] T016 [P] [US2] Add `infra/cdc/register.sh` to wait until Elasticsearch and Connect are healthy, PUT `infra/elasticsearch/businesses-index-template.json`, create index `businesses`, then POST `infra/cdc/postgres-source.json` and `infra/cdc/elasticsearch-sink.json`
- [X] T017 [US2] Update `infra/docker-compose.yml`: on service `db` set `wal_level=logical`, `max_replication_slots=4`, `max_wal_senders=4`; add profile `cdc` services `kafka` (`quay.io/debezium/kafka:3.7.1.Final`, KRaft, `KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://kafka:9092`), `connect` (image from `infra/cdc/connect.Dockerfile`, `BOOTSTRAP_SERVERS=kafka:9092`, config/offset/status topics prefixed `bizfinder_`), and a one-shot that runs `infra/cdc/register.sh`. Publish Kafka `9092` and Connect `8083`. Do not add these services to the default profile
- [X] T018 [US2] Add Make target `deps/cdc` in `Makefile` that runs Compose from `infra/` with `--profile cdc` and `--wait`, without changing `deps/up`
- [X] T019 [US2] Run sections 3 and 4 of `specs/003-cdc-business-search/quickstart.md`: snapshot count matches the catalog; a new row, a ranking change, and a delete show up in `GET /businesses/search` within 10 seconds; one `_id` per business

**Checkpoint**: Capture works against the existing catalog. `make deps/up` still does not start Kafka

---

## Phase 5: User Story 3 — Search still answers when the index is unavailable (Priority: P2)

**Goal**: An unreachable or missing index falls back to the catalog list query; a healthy empty hit list stays empty; both backends down returns 500

**Independent Test**: Stop or block the search index, repeat a name, category, and location search, and confirm a successful catalog-backed answer with name-only term matching

### Tests for User Story 3

- [X] T020 [P] [US3] Unit tests in `business-bizfinder/internal/search/breaker_test.go`: 3 consecutive failures open the breaker for 30 seconds; while open the client is not called; after 30 seconds one trial runs; success closes; failure reopens; a successful query with zero hits is not a failure (data-model search backend state)
- [X] T021 [P] [US3] Unit tests in `business-bizfinder/internal/business/service_search_test.go`: unavailable client calls `GetBusinesses` with ranking sort and location applied as city (the repository ORs city and state); zero index hits do not call Postgres; empty `ELASTICSEARCH_URL` uses the catalog; both failures return an error and no rows
- [X] T022 [P] [US3] Extend `business-bizfinder/internal/business/handler_search_test.go` (`//go:build e2e`) so an unreachable index and a live Postgres return `200` within 5 seconds for a name term, category, and location, with `search_backend=catalog`; a description-only word is absent on that path; `cafe` may match `Cafeteria` only on fallback; after the index answers again, a later search uses the index without restarting the process; both backends down return `500` with `message` and no array body

### Implementation for User Story 3

- [X] T023 [P] [US3] Implement the in-process breaker in `business-bizfinder/internal/search/breaker.go` with the thresholds in T020 and no new module
- [X] T024 [P] [US3] Add Prometheus counter `business_search_requests_total` labeled `backend` (`elasticsearch` or `catalog`) in `business-bizfinder/internal/search/metrics.go`, using the existing Prometheus registry
- [X] T025 [US3] Update `SearchBusinesses` in `business-bizfinder/internal/business/service.go` to try the index, fall back through the existing `GetBusinesses` (term on name, exact category, location as city, `SortByRanking`, same page and size), log `search_backend` and the reason, and increment the counter. Do not add a second SQL query
- [X] T026 [US3] Update `business-bizfinder/internal/business/handler.go` so a successful slice, including empty, is `200`, and a dual-backend error is `500` `common.DefaultResponse` per `specs/003-cdc-business-search/contracts/business-search.yaml`
- [X] T027 [US3] Document fallback rules and the operator signals (`search_backend` log and `business_search_requests_total`) in `business-bizfinder/README.md`

**Checkpoint**: Everyday stack without profile `cdc` still answers search from the catalog. `GET /businesses` is unchanged

---

## Phase 6: User Story 4 — Operators can run capture locally and rebuild the index (Priority: P2)

**Goal**: Documented `deps/cdc` plus `reindex-search` rebuilds index `businesses` from the catalog; search stays available while the index is missing

**Independent Test**: Follow the local setup doc to start the capture profile, then follow the rebuild steps against a catalog that disagrees with the index and confirm search matches the catalog afterward

### Tests for User Story 4

- [X] T028 [P] [US4] Integration test (`//go:build integration`) in `business-bizfinder/internal/search/reindex_test.go` with Postgres and Elasticsearch testcontainers: seed catalog rows, run reindex, assert index count equals the catalog, `_id` is the decimal id, and a word query matches name or description. Delete the index at the start of the command and confirm a search during that gap still returns `200` from the catalog

### Implementation for User Story 4

- [X] T029 [US4] Add a catalog export on `business-bizfinder/internal/repository/postgres/business.go` that pages every `business.businesses` row with `id`, `name`, `description`, `category`, `city`, `state`, `country`, `lat`, `lng`, `avg_rating`, `review_count`, `ranking_score`, `created_at`, `updated_at` for the strict template
- [X] T030 [US4] Implement `reindex-search` in `business-bizfinder/internal/search/reindex.go`: delete index `businesses` if present, apply `infra/elasticsearch/businesses-index-template.json`, create the index, bulk index with `_id` = business id (research R7)
- [X] T031 [US4] Add Cobra command `reindex-search` in `business-bizfinder/cmd/reindex_search.go` and register it on the root command in `business-bizfinder/cmd/root.go`
- [X] T032 [P] [US4] Add Make target `reindex/search` in `Makefile` that runs `reindex-search` with the repo `.env`
- [X] T033 [P] [US4] Extend `business-bizfinder/README.md` with the rebuild steps, the 10 second freshness window, and the statement that the local Postgres user used by the connector is a lab superuser (research R8)
- [X] T034 [P] [US4] Document `make deps/cdc` and the recreate-`db`-without-dropping-`db_data` note for `wal_level=logical` in `README.md`

**Checkpoint**: An operator can start capture and rebuild from the READMEs without reading pipeline source

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Full quickstart and existing list/review tests stay green

- [X] T035 [P] Run `specs/003-cdc-business-search/quickstart.md` from section 1 through section 6 and fix gaps in the feature paths above
- [X] T036 [P] Run `make test/integration` and `make test/e2e` and keep existing `GET /businesses` behavior, including `404` on an empty page

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup — blocks all user stories
- **User Story 1 (Phase 3)**: Depends on Phase 2 — MVP, no CDC
- **User Story 2 (Phase 4)**: Depends on Phase 2 for the template. T019 also needs US1 so the visitor search exists
- **User Story 3 (Phase 5)**: Depends on US1 (`service.go` and `handler.go`)
- **User Story 4 (Phase 6)**: Depends on Phase 2 for the template and client. The “search stays up during rebuild” assertion needs US3. The “start the profile” doc needs US2
- **Polish (Phase 7)**: Depends on the stories you intend to ship

### User Story Dependencies

- **US1 (P1)**: After Phase 2. No dependency on US2–US4
- **US2 (P1)**: Pipeline files after Phase 2, in parallel with US1. Freshness check after US1
- **US3 (P2)**: After US1. Does not need Kafka
- **US4 (P2)**: Reindex code after Phase 2. Operator doc is complete once US2 and US3 exist

### Within Each User Story

- Tests fail before implementation
- Query builder before the client search method
- Service before the handler
- Connector JSON and Dockerfile before the Compose service that mounts them
- Story checkpoint before the next priority

### Parallel Opportunities

- T001 and T002 together
- T003 and T004 together
- T005 and T006 together; T013–T016 together; T020–T022 together; T023 and T024 together; T032–T034 together
- After Phase 2, one person can build US1 while another writes the US2 connector files

---

## Parallel Example: User Story 2

```bash
# Connector artifacts, different files:
Task: "Add infra/cdc/connect.Dockerfile"
Task: "Add infra/cdc/postgres-source.json"
Task: "Add infra/cdc/elasticsearch-sink.json"
Task: "Add infra/cdc/register.sh"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Finish Phase 1 and Phase 2
2. Finish Phase 3
3. Stop and run the US1 e2e test with a loaded index
4. Demo search before turning on CDC

### Incremental Delivery

1. Setup + foundation
2. US1 → search against a prepared index
3. US2 → catalog changes appear within 10 seconds
4. US3 → outage uses the catalog
5. US4 → documented profile and rebuild
6. Polish → full quickstart

### Parallel Team Strategy

1. Together: Phase 1 and Phase 2
2. Then: one person on US1, another on T013–T017
3. US3 after US1; US4 reindex can start after Phase 2 and lands with the docs last

---

## Notes

- [P] tasks use different files and do not depend on an unfinished task
- Do not change `GET /businesses`, ranking math, Redis, Kong, or the frontend
- Replica identity stays default. Do not add a catalog migration
- Commit after each phase checkpoint
