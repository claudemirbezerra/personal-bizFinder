# Research: 003-cdc-business-search

## R1 — Elasticsearch client

**Decision**: `github.com/elastic/go-elasticsearch/v8` v8.19.7, low-level Search and Bulk APIs, with the JSON body built in `internal/search`.

**Rationale**: Compose already runs Elasticsearch 8.19.0 with `xpack.security.enabled=false`. The 8.19 Go client speaks to that server. Story 06 allows olivere/elastic v7 or the official client; olivere v7 targets Elasticsearch 7 and is the wrong major for this cluster.

**Alternatives considered**:

- `olivere/elastic` v7 — rejected; major mismatch with Elasticsearch 8.19.
- Typed ES API only — optional later. A plain JSON body is easier to unit test against the contract.

## R2 — Local capture profile

**Decision**: Compose profile `cdc` with:

- `quay.io/debezium/kafka:3.7.1.Final` (KRaft, single node, Kafka 4.3.1)
- `quay.io/debezium/connect:3.7.1.Final`
- A small image `infra/cdc/connect.Dockerfile` that adds Confluent Elasticsearch Sink **16.x** (minimum 16.0.0) under `/kafka/connect/`
- One-shot registration (`infra/cdc/register.sh`) after Kafka, Connect, and Elasticsearch are healthy

Connect env follows the Debezium tutorial: `BOOTSTRAP_SERVERS=kafka:9092`, plus dedicated config, offset, and status topics prefixed `bizfinder_`. Publish Connect `8083` and Kafka `9092` for local inspection.

`make deps/up` stays without the profile. Add `make deps/cdc` as `docker compose --profile cdc up -d --wait` from `infra/`.

**Rationale**: Debezium 3.7.1.Final (2026-11-06) is the current stable line, tested with Postgres 14–18 and Kafka Connect 4.3.1. Its own Kafka image matches that Connect build. Story 06’s pipeline is Postgres → Kafka → sink. Story 01 already named profile `cdc`.

**Alternatives considered**:

- Redpanda — lighter, and story 01 allows it, but a second Kafka-compatible brand is extra vocabulary. The Debezium Kafka image is one container and keeps the story’s “Kafka” name.
- `bitnami/kafka` — also allowed by story 01; rejected so broker and Connect share one Debezium release.
- Debezium Server without Kafka — skips the log the story is teaching.

## R3 — Sink connector

**Decision**: Confluent Elasticsearch Sink 16.x on the Connect cluster, not a Go consumer.

Source connector `io.debezium.connector.postgresql.PostgresConnector`:

- `plugin.name=pgoutput` (built into Postgres 16; no wal2json)
- `database.hostname=db` (the Compose service is `db`, not `postgres`)
- `table.include.list=business.businesses`
- `topic.prefix=bizfinder` → topic `bizfinder.business.businesses`
- `plugin` publication autocreate `filtered`, slot name `bizfinder_businesses`
- `snapshot.mode=initial` so seed rows load on first start
- `decimal.handling.mode=double` so `avg_rating` and `ranking_score` stay numbers
- Local superuser from `POSTGRES_USER` / `POSTGRES_PASSWORD` (lab only)
- SMT `ExtractNewRecordState` with `drop.tombstones=false` and default delete handling (drop the delete event, keep the tombstone)
- SMT `ExtractField$Key` on field `id`, so the record key is the business id

Sink:

- `connection.url=http://elasticsearch:9200`
- `external.resource.usage=INDEX`
- `topic.to.external.resource.mapping=bizfinder.business.businesses:businesses`
- Index `businesses` is created before the sink starts
- `key.ignore=false` so `_id` is the business id
- `behavior.on.null.values=delete`
- `schema.ignore=true` so the versioned template wins over inference
- `max.in.flight.requests=1` so a replayed older upsert cannot cover a newer document

**Rationale**: Story 06 prefers a sink on Connect. Connector 16 uses the Elasticsearch Java API client and supports Elasticsearch 8.19. Unwrap plus tombstones is the stable way to apply updates and deletes with that sink. `decimal.handling.mode=double` is required or the score sorts as text. External resource mapping forces the index name `businesses` instead of the topic name. The index must exist first when `external.resource.usage=INDEX`.

**Alternatives considered**:

- Debezium Elasticsearch sink (`io.debezium.connector.elasticsearch.ElasticsearchSinkConnector`) — understands the envelope and deletes without SMTs, but on 2026-11-09 it ships on the 3.8 development line and is marked incubating. Not the stable pin.
- Minimal Go consumer — story 06’s escape hatch if the sink is too heavy locally. Connector 16 plus two SMTs is the documented path, so the escape hatch stays unused.
- Schema registry — extra container. JSON converter with schemas enabled is enough in this lab.

## R4 — Index mapping

**Decision**: Version `infra/elasticsearch/businesses-index-template.json` for index `businesses`. Explicit mapping, dynamic strict. No `geo_point`.

| Field | Mapping |
|-------|---------|
| `id` | `long` (also the document `_id`) |
| `name` | `text` (standard analyzer) + `keyword` |
| `description` | `text` (standard analyzer) |
| `category`, `city`, `state`, `country` | `keyword` |
| `lat`, `lng` | `double` |
| `avg_rating`, `ranking_score` | `double` |
| `review_count` | `integer` |
| `created_at`, `updated_at` | `date` |

Search reads `name` and `description` as text and filters `category`, `city`, and `state` as keywords. The API still returns only the public summary in [business-search.yaml](./contracts/business-search.yaml). `country`, `lat`, `lng`, and timestamps are stored so a full catalog row indexes under strict mapping. They are not search filters.

Standard analyzer lowercases and splits words. It does not fold accents, so `São Paulo` and `Sao Paulo` stay different, and `cafe` does not match `Cafeteria`.

**Rationale**: Spec FR-002, FR-003, and FR-007. Story 06’s `geo_point` is optional; the spec defers radius search. A strict template avoids the sink inferring `ranking_score` as text.

**Alternatives considered**:

- Dynamic mapping — rejected; first document would freeze wrong types.
- `geo_point` from `lat`/`lng` — needs an SMT to build one field, and no visitor filter uses it.
- ASCII-folding analyzer — would break the spec’s accent-sensitive location rule if applied to keywords, and would change word match beyond the spec.

## R5 — Search request and route

**Decision**: `GET /businesses/search` on the business service, registered before `GET /businesses/:id`.

Query: `q`, `category`, `location`, `page`, `size`. Trim spaces. `sort` and `term` are ignored.

Body, built in `internal/search`:

- `q` present: `bool.must` is a `multi_match` on `name` and `description` (default OR operator).
- `category` present: `term` filter.
- `location` present: `bool` filter with `should` on `city` and `state`, `minimum_should_match` 1.
- No criteria: `match_all`.
- `sort`: `ranking_score` desc, then `id` asc.
- `from` / `size` from the same page rules as the list (default page 1, size 10). Non-numeric page or size → 400 with the list’s message shape. Missing or non-positive values normalize.

Hits map to `domain.BusinessResponse`. `id` is formatted as a decimal string. Empty hits → `200` and `[]`. This route does not use the list’s 404-on-empty behavior.

Client timeout: 2 seconds. Index missing (404) is a failure, not an empty result.

**Rationale**: Spec FR-001 through FR-007. Fiber can treat a static segment and a parameter as different routes; a handler test still asserts `/businesses/search` is not loaded as an id. Ignoring `sort` keeps a single order without a 400 for callers who copy the list URL.

**Alternatives considered**:

- Overload `GET /businesses` — rejected; that route’s empty page is 404 and its term match is name-only.
- Alias `term` → `q` — spec says the alias is unnecessary here.
- Relevance sort — story 06 sorts by `ranking_score`, not `_score`.

## R6 — Fallback and circuit breaker

**Decision**: In the business service, call the search client first. On success, return those hits, including an empty list. On timeout, transport error, or index missing, call the existing `GetBusinesses` with `SortByRanking` and `City` set from `location` (that query already ORs city and state, and `ILIKE`s `name`).

Breaker, in process, no new library:

- 3 consecutive failures open it for 30 seconds.
- While open, skip Elasticsearch and use the catalog immediately.
- After 30 seconds, allow one trial. Success closes the breaker. Failure opens it again.
- A successful query with zero hits does not count as a failure.

Log `search_backend=elasticsearch` or `search_backend=catalog` with the reason. Increment Prometheus counter `business_search_requests_total{backend="elasticsearch"|"catalog"}`. Document both in `business-bizfinder/README.md`.

If `ELASTICSEARCH_URL` is empty, stay on the catalog path. Default for local run is `http://localhost:9200`. Inside Compose the business container would use `http://elasticsearch:9200` when that wiring exists; this feature does not add the business service to Compose beyond the env documented for `go run`.

Both backends failing → 500 `common.DefaultResponse`.

**Rationale**: Spec FR-010 through FR-012 and FR-016. Reusing `GetBusinesses` keeps one catalog query. A 2-second timeout plus an open breaker keeps the visitor under the 5-second fallback bound. Empty hits must not fall back, or a real “no match” on the index would leak name-substring rows from SQL.

**Alternatives considered**:

- `sony/gobreaker` — fine library, unnecessary for three states.
- Fall back when the index is empty — hides a lagging pipeline and breaks the empty-list rule.
- Different JSON shape during fallback — spec requires the same summary.

## R7 — Rebuild from the catalog

**Decision**: Cobra command `reindex-search` on `business-bizfinder`, Make target `reindex/search`.

1. Delete index `businesses` if it exists.
2. Apply the template and create the index.
3. Read `business.businesses` in pages through the existing repository (a list method with no term, or a dedicated export that selects the same columns plus `country`, `lat`, `lng`, timestamps).
4. Bulk index with `_id` = business id.

While the index is missing, search uses the catalog fallback, so the visitor path stays up. The command is on demand, not a Compose cron.

**Rationale**: Story 06 asks for a SQL snapshot → bulk rebuild when the topic lags. Deleting first makes “from zero” real. Snapshot on the Debezium connector covers the first boot; this command repairs drift and is the SC-005 path.

**Alternatives considered**:

- Alias swap (`businesses_v2` then alias) — less downtime, more moving parts than this lab needs. The fallback already covers the gap.
- Replay the Kafka topic — does not fix a wrong mapping or a skipped delete as directly as a catalog snapshot.
- HTTP admin endpoint — new write surface; rejected, same as ranking reconcile.

## R8 — Postgres logical WAL

**Decision**: On the existing `db` service, set `wal_level=logical`, `max_replication_slots=4`, `max_wal_senders=4` via the Postgres command. Do not add a second Postgres. Replica identity stays DEFAULT (primary key). Debezium’s `after` image is enough to index the new row.

Document that an existing volume picks this up when the `db` container is recreated, without deleting `db_data`.

**Rationale**: `pgoutput` needs `wal_level=logical`. Compose profiles add services; they do not reliably replace the command of a service that already runs in the default file. The setting is cheap and leaves `make deps/up` usable. DEFAULT replica identity avoids full old-row WAL.

**Alternatives considered**:

- A `cdc`-only Postgres — splits the catalog the rest of the lab uses.
- `REPLICA IDENTITY FULL` — only required if we indexed `before`; we do not.
- A dedicated replication role migration — password in SQL is worse than the local superuser for this lab. README states the superuser is local-only.

## R9 — What CI does not run

**Decision**: Pull-request tests cover query construction, the breaker, HTTP search against testcontainers Elasticsearch, catalog fallback against testcontainers Postgres, and reindex. They do not start Kafka or Connect.

**Rationale**: Constitution V wants integration tests when HTTP or Postgres is involved. Those are included. A full Debezium stack on every PR is slow and needs the sink plugin download. SC-002 (10-second freshness) is the quickstart’s job.

**Alternatives considered**:

- Compose e2e in GitHub Actions — possible later; not the gate for this plan.
- Manual-only search tests — too weak for the route and the fallback.
