# Business Bizfinder

Go service for the public business catalog: list, detail, create, and search.

## Writes

Every write (POST, PUT, PATCH, DELETE) needs an X-User-Id header with the realm subject UUID that the gateway sets after it validates the access token. POST /businesses returns 401 without it, or when it is not a UUID. The service does not parse the access token and stores no owner. Reads and /health need no header.

Search reads an Elasticsearch index when it can answer, and otherwise uses the existing catalog list. Postgres stays the source of truth. `GET /businesses` is unchanged, including `404` when a page is empty.

## Search (`GET /businesses/search`)

Contract: [`../specs/003-cdc-business-search/contracts/business-search.yaml`](../specs/003-cdc-business-search/contracts/business-search.yaml).

| Query | Rule on a healthy index | Rule on catalog fallback |
|-------|-------------------------|--------------------------|
| `q` | Words matched OR across `name` and `description` | Substring of `name` only (`ILIKE`) |
| `category` | Exact category | Exact category |
| `location` | Exact city or exact state | Passed as city; the list query already matches city or state |
| `page`, `size` | Default `1` and `10` | Same page and size |
| order | `ranking_score` descending, then `id` ascending | Same order (`sort=ranking`) |

`sort` and `term` are accepted and ignored. An empty match is `200` and `[]`. `page` or `size` that is not an integer is `400` with `message`.

A healthy index treats `q=cafe` as a word. The name `Cafe Central` matches; the name `Cafeteria` does not have to. Catalog fallback may still return `Cafeteria`, because the list query is a name substring. That extra hit is only acceptable while fallback is active. A word that appears only in the description matches the index and is absent on fallback.

Set `ELASTICSEARCH_URL` (local default in `.env.example`: `http://localhost:9200`) and optional `ELASTICSEARCH_INDEX` (default `businesses`). An empty `ELASTICSEARCH_URL` never calls Elasticsearch; every search uses the catalog.

## Catalog fallback

The service calls the index first. A successful response is returned as-is, including zero hits. Zero hits are not a failure and do not query Postgres.

Fallback runs when the index times out (2 seconds), the transport fails, or the index is missing. The service then calls the existing `GetBusinesses` list (no second SQL statement).

An in-process breaker counts consecutive index failures:

- 3 failures open the breaker for 30 seconds. While it is open, Elasticsearch is not called and the catalog answers immediately.
- When the 30 seconds elapse, one trial is allowed. Success closes the breaker. Failure opens it for another 30 seconds.
- A successful query with zero hits closes the failure streak.

If the index and the catalog both fail, the handler returns `500` and `{"message":"..."}` with no array body.

The everyday stack without the `cdc` profile still answers `GET /businesses/search` from the catalog.

## Search result cache

`REDIS_URL` is the Redis already published by `make deps/up` on port `6379`. The lab value in `.env.example` is `redis://localhost:6379/0`. An empty `REDIS_URL` disables the client. Nothing in this feature is created in a cloud account: no ElastiCache, no extra Compose service, and no Redis volume.

A repeated `GET /businesses/search` may be served from the cache for 120 seconds. A repeated `GET /businesses/{id}` may be served for 5 minutes. `GET /businesses` and review reads are not cached.

Each of those reads logs `cache_result`:

| Value | Meaning |
|-------|---------|
| `hit` | The stored page or detail was returned. A search hit does not log `search_backend` and does not increment `business_search_requests_total`. |
| `miss` | Redis had no usable value. The search still logs `search_backend` as `elasticsearch` or `catalog`. |
| `bypass` | The cache is disabled, timed out, or returned an error, and the search or detail path still ran. `reason=disabled` when `REDIS_URL` is empty. `reason=error` when a read fails. |

The cache fails open. A Redis error still returns the index or catalog answer and does not open the Elasticsearch breaker. `/health` does not call Redis. After Redis recovers, the next eligible index page or detail is stored again.

Only a successful Elasticsearch page is stored, including an empty `[]`. A catalog-fallback page, an error, and a rejected search are not stored. Search keys are not deleted when the catalog changes, so a stored search can disagree with the catalog until the 120 seconds end.

This service has no public update or delete. Forgetting a stored detail is the `ForgetCachedDetail` hook on the service implementation, not an HTTP route. `InsertBusiness` does not call it. A ranking change written by the review service may leave `business:{id}` in place until the 5 minute life ends.

## Operator signals

A search that is not a cache hit logs `search_backend` and `reason`:

- `search_backend=elasticsearch` `reason=ok` — the index answered, including an empty hit list, after a cache miss
- `search_backend=catalog` — fallback or an empty `ELASTICSEARCH_URL`, after a cache miss. `reason` is the index error, `search breaker open`, or `elasticsearch url is empty`
- `cache_result=bypass` — `reason` is `disabled` or `error` instead of the lines above. `search_backend` is still the path that answered

A cache hit logs `cache_result=hit` and omits `search_backend`.

A search answered by the index or the catalog increments the Prometheus counter on the default registry, scraped at `GET /metrics`:

```text
business_search_requests_total{backend="elasticsearch"}
business_search_requests_total{backend="catalog"}
```

Cache hit and miss on search/detail also increment:

```text
business_cache_hit_total
business_cache_miss_total
```

A search that fails on both backends is not counted. It is logged as an error from the catalog attempt.

Local scrape, dashboards, and correlation (Compose `--profile obs`) are in [`../infra/observability/README.md`](../infra/observability/README.md).

## Rebuild the index

`reindex-search` repairs drift between the catalog and Elasticsearch. From the repository root, with Postgres and Elasticsearch up and `.env` loaded by Make:

```powershell
make reindex/search
```

The command deletes index `businesses` when it exists, creates it from `infra/elasticsearch/businesses-index-template.json`, and bulk-loads every `business.businesses` row. `_id` is the decimal business id. While the index is missing, `GET /businesses/search` still returns `200` from the catalog. After the command exits, a word query matches `name` or `description` under the index rules, not the catalog substring rule.

## Change capture

With profile `cdc` running, a committed catalog change is searchable within 10 seconds. The first boot snapshots rows already in the catalog. This command is the repair path when that stream lags or the mapping is wrong; it is not a cron job.

The Debezium connector in this lab uses the local Postgres superuser. That account is for the local stack only.
