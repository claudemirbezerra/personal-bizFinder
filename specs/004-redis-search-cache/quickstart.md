# Quickstart: Search Result Cache

Proves [spec.md](./spec.md) on a local machine. Behavior contract: [contracts/cache-behavior.md](./contracts/cache-behavior.md). Stored shapes: [data-model.md](./data-model.md).

No step creates a cloud resource or a paid cache. Redis is the `redis` service already started by `make deps/up`.

## Prerequisites

- Docker Compose v2, Go 1.26.3, `curl`
- Repo `.env` from `.env.example`, including `REDIS_URL=redis://localhost:6379/0`
- Ports free: Postgres `5432`, Redis `6379`, Elasticsearch `9200`, business API `8080`
- An empty `REDIS_URL` is a valid opt-out. With it empty, every search logs `cache_result=bypass` and `reason=disabled`. The checks below need the URL set.

## 1. Everyday stack

```bash
make deps/up
```

Postgres, Redis, and Elasticsearch become healthy. Do not pass a Compose profile and do not start a second Redis.

```bash
docker compose -f infra/docker-compose.yml exec redis redis-cli ping
```

Expected: `PONG`.

## 2. Automated hit, expiry, and fail-open

From `business-bizfinder`, after the cache package and service tests exist:

```bash
go test ./internal/cache/ ./internal/business/ -count=1
```

Expected:

- A second identical search does not call the index and logs `cache_result=hit`
- After a fast-forward of 120 seconds the next search calls the index again
- A catalog-fallback answer is not stored; the immediate repeat calls the search path again
- A Redis error still returns the index answer
- A stored detail is gone after forget, and a failed forget does not fail the caller
- Existing search tests still pass with `REDIS_URL` unset

## 3. Live hit

```bash
make run/business
```

In another shell, with the index healthy (or after `make reindex/search` if search would otherwise use the catalog):

```bash
curl -s "http://localhost:8080/businesses/search?q=cafe"
curl -s "http://localhost:8080/businesses/search?q=Cafe"
```

Expected:

- Both bodies match
- The process log shows `cache_result=miss` and `search_backend=elasticsearch` on the first, and `cache_result=hit` on the second
- `q=cafe` and `q=Cafe` share one stored page
- A different `page` or `category` logs `cache_result=miss`

```bash
docker compose -f infra/docker-compose.yml exec redis redis-cli --scan --pattern 'search:v1:*'
```

Then `TTL` on one of those keys. Expected: a positive number at most 120.

`page=abc` still returns 400 and creates no key.

## 4. Fallback is not stored

Point the process at an unreachable index (`ELASTICSEARCH_URL=http://127.0.0.1:1`) and repeat one search twice.

Expected: both lines show `search_backend=catalog`. The second is `cache_result=miss`, not `hit`. Restore `ELASTICSEARCH_URL` and the next index success can be stored again.

## 5. Redis down does not fail the API

```bash
docker stop redis
curl -s -o /dev/null -w "%{http_code}" "http://localhost:8080/businesses/search?q=cafe"
docker start redis
```

Expected:

- The status is 200 while Redis is stopped (or the same success the search path would return)
- The log shows `cache_result=bypass`
- `GET /health` stays 200
- After `docker start redis`, the next healthy-index search logs `miss`, and the one after it logs `hit`

## 6. Detail

```bash
curl -s "http://localhost:8080/businesses/1"
curl -s "http://localhost:8080/businesses/1"
```

Expected: the same body, then `cache_result=hit` on the second line, and `TTL` of `business:1` at most 300 seconds.

A missing id returns 404 on every repeat and does not log `hit`.

There is no public update or delete route. Forgetting a stored detail is covered by the unit test in section 2, not by `curl`. A review that changes ranking may leave `business:{id}` in place until that TTL. A repeated search may show the previous page until its own 120 second TTL. Both limits are in the business README.

## 7. What this lab does not do

- No AWS account, no ElastiCache, no Terraform
- No new Compose service and no Redis volume
- No change to `GET /businesses` or to review reads
- No dashboard and no new `/metrics` series
