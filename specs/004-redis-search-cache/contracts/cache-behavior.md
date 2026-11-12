# Contract: Search and detail cache

The public JSON and status codes do not change.

- `GET /businesses/search` stays the contract in [specs/003-cdc-business-search/contracts/business-search.yaml](../../003-cdc-business-search/contracts/business-search.yaml). A hit returns that same array, including `[]`.
- `GET /businesses/{id}` stays 200 plus one business, 404 when the catalog has no row, 500 on a catalog error. A hit returns the same object.
- `GET /businesses` and review reads are not cached.
- No response field and no `X-Cache` header is added.

Swaggo text on the two cached routes should say that a repeat inside the lifetime may be served from the cache, that a search page may be up to 120 seconds behind a fresh search, and that a detail may be up to 5 minutes behind a ranking change made outside this service.

## Keys

| Read | Key | TTL | Stored value |
|------|-----|-----|----------------|
| Search answered by the healthy index | `search:v1:` + hex SHA-256 of `{"q","category","location","page","size"}` | 120 seconds | JSON array |
| Successful detail | `business:{id}` | 5 minutes | JSON object |

`q` in the hashed object is the term in lower case. Category and location are exact. Page and size are the normalized values (default 1 and 10). Identity rules and the hash input are in [data-model.md](../data-model.md) and [research.md](../research.md) R4.

Not stored:

- Catalog-fallback search pages
- Failed searches and failed details
- Not-found details
- Rejected queries (non-numeric `page` or `size` never reach the cache)

A decode error on a stored value is treated as a miss. The fresh eligible answer overwrites the key.

## Fail-open

Each Redis `GET`, `SET`, and `DEL` runs on a 200 millisecond child context. The Elasticsearch or catalog call uses the request context.

| Cache condition | Visitor result | Stored? |
|-----------------|----------------|---------|
| `REDIS_URL` empty | Existing search or detail path | No |
| Redis down, timeout, or command error on read | Existing path | No |
| `SET` fails after a good answer | That answer | No |
| `DEL` fails during a later catalog write | The write still succeeds | Previous detail may remain until its TTL |
| Redis returns after being down | Next eligible index search or detail is stored again | Yes, when eligible |

`/health` does not depend on Redis.

The search circuit breaker wraps only the Elasticsearch call. A Redis failure does not open it and does not by itself switch the visitor to the catalog.

A cache hit does not call the index, the catalog, or `business_search_requests_total`.

## Operator signal

Text slog, one field `cache_result`:

| Value | When |
|-------|------|
| `hit` | The stored JSON was returned |
| `miss` | Redis had no usable value; `search_backend` is `elasticsearch` or `catalog` for search |
| `bypass` | Cache disabled, timed out, or errored. `reason` says why (`disabled` when `REDIS_URL` is empty) |

Search line: `msg="business search"`. Detail line: `msg="business detail"` and `business_id`. A failed store is a separate warn line `msg="cache store failed"` and does not change `cache_result`.

There is no new metrics series in this feature.

## Invalidation

- Search keys expire only by TTL. A catalog change does not delete them.
- `DEL business:{id}` runs when this service completes an update or delete of that business. No such public route exists today. Insert does not delete a key.
- Ranking writes from the review service do not delete `business:{id}`.

## Out of this contract

- Deleting search keys from the change stream
- Caching the business list or reviews
- Prometheus `cache_hit_total` / `cache_miss_total` (story 12)
- A Redis volume, password, cluster, or any cache created outside the local Compose service `redis`
