# Research: 004-redis-search-cache

## R1 — Redis client

**Decision**: `github.com/redis/go-redis/v9` v9.23.0, one standalone `redis.Client` built with `redis.ParseURL`.

**Rationale**: Story 07 asks for go-redis v9. The module that publishes that major today is `github.com/redis/go-redis/v9` (v9.23.0 is the newest stable tag on the module proxy). The Compose service is a single Redis 7 instance with no password and no cluster, which this client supports. `ParseURL` accepts `redis://localhost:6379/0`, the address published by Compose for a process started with `make run/business` on the host.

**Alternatives considered**:

- `github.com/go-redis/redis/v9` — the old import path. v9 development continues under `github.com/redis/go-redis`.
- `github.com/gomodule/redigo` — not the client the story names.
- Universal or cluster client — the lab has one node. A cluster client would invent topology the Compose file does not have.

## R2 — Where the cache lives

**Decision**: New package `business-bizfinder/internal/cache`, called from `BusinessServiceImpl` around `SearchBusinesses` and `GetBusinessById`. The Postgres repository stays SQL-only. Delete the comment `TODO add redis later` on `businessRepositoryImpl` so Redis is not added there later by mistake.

**Rationale**: Constitution IV is handler → service → repository. Cache-aside is a service choice: the service already knows whether the search came from Elasticsearch or the catalog. The repository cannot see that, and putting Redis inside it would cache catalog fallback pages. The search circuit breaker stays wrapped around the Elasticsearch call only. A Redis error must not open that breaker or force catalog fallback.

**Alternatives considered**:

- Cache inside `internal/search` — detail reads do not go through Elasticsearch. The package would be a poor home for `business:{id}`.
- Cache inside the Fiber handler — the handler would learn key rules and would be harder to test without HTTP. The service is already the seam tests use.
- A second Go process or a Compose sidecar — the constitution forbids a new domain service, and Redis is already running.

## R3 — Connection and the 200 millisecond bound

**Decision**:

- `REDIS_URL` empty (the zero value in `common` config, same idea as an empty `ELASTICSEARCH_URL`) → nil cache. Every read logs `cache_result=bypass` with `reason=disabled` and uses the existing path. `NewService` does not dial.
- Non-empty URL → build the client even if Ping fails. Do not drop the client after a failed startup Ping, or a later recovery would need a process restart (spec FR-007).
- Options: `ContextTimeoutEnabled: true`, `DialTimeout`, `ReadTimeout`, and `WriteTimeout` of 200 milliseconds, `MaxRetries: -1` (go-redis treats `0` as “default”, and the default is several retries).
- Every Get, Set, and Del uses a child `context.WithTimeout(parent, 200ms)`. The search or detail call after that uses the parent context, never the child. A cancelled cache context must not cancel Elasticsearch or Postgres.
- `PoolSize` 10. No `MinIdleConns`. The first command opens a connection; a down Redis then fails inside the dial timeout instead of the 5 second client default.
- Log `redis cache enabled` or `redis cache disabled` at startup. Do not log the URL (it may later carry a password).
- `/health` does not call Redis.

**Rationale**: go-redis does not honor a context deadline unless `ContextTimeoutEnabled` is set. With the default 5 second socket timeout and the default retries, one dead cache would blow the search time budget in the spec. Lazy reconnect is what makes a recovered Redis start storing again without a restart. Health that fails when Redis is down would take the API with it and contradict fail-open.

**Alternatives considered**:

- Fail the process when Ping fails — rejects FR-007 and the lab case where Redis starts a few seconds late.
- Default `REDIS_URL` to `redis://localhost:6379/0` inside `common` config — `go test` would touch a developer’s Redis and could return a stale page. The lab default belongs in `.env.example`, which `make run/business` already loads, the same way `ELASTICSEARCH_URL` is set there.
- One shared 200 millisecond timeout that also covers Elasticsearch — a slow cache would cancel the real search.

## R4 — Keys, identity, and stored bytes

**Decision**:

Search key `search:v1:` plus the hex SHA-256 of the canonical JSON object, field order fixed by the struct:

```json
{"q":"<term>","category":"<category>","location":"<location>","page":1,"size":10}
```

`q` is `strings.ToLower` of the term. Category and location are exact, accents included, and are not lowercased. Page and size are the values after the service applies the existing defaults (below 1 becomes page 1 and size 10). The handler already trims surrounding spaces and rejects a non-numeric page or size before the service runs, so those requests never reach the cache.

Detail key `business:{id}` with the trimmed id, not hashed, so a forget is one `DEL`.

Values are `encoding/json` of `[]domain.BusinessResponse` or `domain.BusinessResponse`. A successful empty search is stored as `[]`. On Get, `redis.Nil` is a miss. A JSON decode error is a miss: the service loads a fresh answer and, when that answer is eligible, overwrites the key.

TTL is a fixed `120 * time.Second` on search `SET` and `5 * time.Minute` on detail `SET`. Not environment knobs.

**Rationale**: Story 07 asks for a hash of the search inputs and for `business:{id}`. The spec’s identity is term, category, location, page, and page size, with the term compared without letter case. Search has no `sort` (the list’s `sort` is a different route and is not cached). Hashing the canonical JSON keeps the key short and avoids delimiter collisions. The `v1` prefix lets a later identity change ignore old entries. Domain JSON is the body visitors already see, marshaled again by the handler, so the cache adds no response field.

**Alternatives considered**:

- Raw query string as the key — `Cafe` and `cafe` would miss each other, and the key would grow with the term.
- Include `sort` because the story’s sketch listed it — the implemented search request has no sort. Adding it would split one search into two keys for a parameter the handler ignores.
- Cache the Fiber response bytes — couples the cache to HTTP encoding and makes the service test compare strings instead of `BusinessResponse`.

## R5 — What is stored

**Decision**:

| Outcome | Store? |
|---------|--------|
| Search answered by Elasticsearch, including `[]` | Yes, 120 seconds |
| Search answered by the catalog | No |
| Search error (index and catalog both failed) | No |
| Rejected search (non-numeric page or size) | No; the handler returns 400 first |
| Detail found | Yes, 5 minutes |
| Detail not found or any other detail error | No |
| `REDIS_URL` empty, Redis error, or Redis slower than 200 milliseconds | No write; the read is a bypass |

A hit returns the stored value and does not call the search client, the breaker, the catalog, or `search.RecordBackend`. `business_search_requests_total` keeps meaning “answered by Elasticsearch or by the catalog”.

A Set error is logged at warn and does not change the visitor’s answer. Two misses at the same moment may both call the index. No single-flight.

**Rationale**: Spec FR-003 and FR-007. Storing a catalog fallback would keep name-only matches for 120 seconds after the index recovered, which breaks the search feature’s rule that a healthy index is used again without a restart. Storing an error would replay a failure. Skipping `RecordBackend` on a hit keeps the existing counter honest. Single-flight is an optimization the spec does not require.

**Alternatives considered**:

- Cache fallbacks with a shorter TTL — still hides index recovery for that TTL, and adds a second lifetime to explain.
- Cache 404 details — hides a business that was just created, for up to 5 minutes. Insert does not need a forget if 404s are not stored.

## R6 — Detail invalidation without a new write API

**Decision**: `Cache.ForgetDetail(ctx, id)` issues `DEL business:{id}` with the same 200 millisecond bound. `BusinessServiceImpl` exposes that call for a catalog update or delete that this service completes. `InsertBusiness` does not call it (new id, and 404s are not stored). This feature does not add `PUT`, `PATCH`, or `DELETE /businesses/{id}`.

Review-driven ranking updates run in `review-bizfinder` SQL (`UpdateBusinessAggregates`) and do not pass through this process. Those details may stay stored until the 5 minute TTL. That is spec FR-011.

If `DEL` fails, the catalog write still succeeds and the previous detail may remain until the TTL. While Redis is down, the next detail read uses the catalog.

The unit test is the proof: store a detail in miniredis, call forget, read again, and assert the catalog is used. The quickstart states that no public update or delete route exists yet.

**Rationale**: Story 07 says to delete `business:{id}` on a business update if a write path exists, and to accept stale search until the TTL. The business service can insert and read. It cannot update or delete. Adding those routes would be a new product surface, not cache-aside. The hook keeps the rule ready without inventing the routes. Search keys are not deleted on a catalog change; that remains the later evolution the spec names.

**Alternatives considered**:

- Subscribe to the CDC topic and delete search keys — spec puts that outside this feature, and it would couple the cache to Kafka.
- Call the business cache from the review service — a second service would need the Redis identity and a network hop the constitution does not ask for. FR-011 allows the 5 minute window.
- Add update/delete HTTP just so the quickstart can `curl` a forget — expands scope past story 07 and the current API.

## R7 — Operator signal

**Decision**: One slog field, `cache_result`, on the existing info logs.

| `cache_result` | Meaning |
|----------------|---------|
| `hit` | Stored value returned. No `search_backend`. |
| `miss` | Cache answered and had no usable value. `search_backend` is `elasticsearch` or `catalog` as today. |
| `bypass` | Cache disabled, timed out, or returned an error. The search or detail path still ran. Include `reason`. |

Detail logs use `msg="business detail"` and `business_id`. Search logs keep `msg="business search"`. A failed Set uses `slog.Warn` with `msg="cache store failed"` and does not overwrite `cache_result` (the read was still a miss or a bypass).

No new Prometheus counter, dashboard, or `/metrics` series. Story 12 owns `cache_hit_total` / `cache_miss_total`.

**Rationale**: Spec FR-012 asks for one documented signal and not a metrics screen. The process already logs `search_backend` with `log/slog` and a text handler. Reusing that pattern lets the quickstart grep one field. Adding a counter now would start story 12 inside this feature.

**Alternatives considered**:

- Response header `X-Cache` — a visitor-visible change the spec does not ask for. The body must stay the public summary.
- Only a Prometheus counter — invisible until the `obs` profile exists, and story 07 accepts a structured log as the minimum.

## R8 — Tests and the local Redis

**Decision**: `github.com/alicebob/miniredis/v2` v2.40.0 for unit tests. `miniredis.FastForward` moves the 120 second and 5 minute TTLs without sleeping. A closed miniredis stands in for a dead Redis. Service tests inject the cache interface: miniredis for hit, miss, expiry, and forget; a stub that returns an error for fail-open.

Do not add a testcontainers Redis module and do not point the existing Elasticsearch e2e suite at Redis. Those tests leave `REDIS_URL` unset (nil cache). `TestSearchBusinessesEmptyURLUsesCatalog`, which calls `NewService`, sets `REDIS_URL` to empty for the test so a developer shell cannot change it.

Quickstart uses the Compose container: `docker stop redis` / `docker start redis`, and `redis-cli TTL`. No new image.

**Rationale**: Story 07 allows miniredis or a container. Miniredis covers the CI proof without Docker. The container that already exists covers the lab proof. A third Redis in testcontainers would cost CI time and would not change the commands under test (`GET`, `SET` with expiration, `DEL`).

**Alternatives considered**:

- Sleep 120 seconds in CI — slow and flaky.
- redismock — mocks the client, not the TTL. Miniredis executes the commands.
- Require Compose Redis in `go test` — breaks machines that have not started the lab, and the constitution’s integration tag is for Postgres and HTTP end to end. This cache does not change those contracts.

## R9 — Lab boundary

**Decision**: Do not edit `infra/docker-compose.yml`. Do not add a Redis volume, password, cloud endpoint, or profile. Document `REDIS_URL=redis://localhost:6379/0` in `.env.example` and the business README. `docker compose down` drops entries because Redis has no volume; that is allowed. A restart that keeps the process data may still serve a key inside its TTL.

**Rationale**: Spec FR-013 and the lab constitution. The user asked not to spend money and not to create anything in AWS. The cache product is already dockerized. “Prepare it” here means point the business service at that container and document fail-open, not add infrastructure.

**Alternatives considered**:

- Add a named volume so keys survive `compose down` — the spec does not require survival, and a volume would keep stale pages across a lab reset.
- ElastiCache or a Terraform stub “for later” — the constitution says cloud scale is not an MVP gate. A stub would look like a deployment this lab is refusing.
