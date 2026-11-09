# Quickstart: CDC Business Search

Proves [spec.md](./spec.md) on a local machine. Contracts: [business-search.yaml](./contracts/business-search.yaml), [search-index.md](./contracts/search-index.md).

## Prerequisites

- Docker Compose v2, Go 1.26.3, golang-migrate, `curl`
- Repo `.env` with `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, and `DATABASE_URL` as in the root README
- Ports free: Postgres `5432`, Elasticsearch `9200`, business API `8080`, and for the profile Kafka `9092` and Connect `8083`

## 1. Everyday stack still starts

```bash
make deps/up
```

Postgres, Redis, and Elasticsearch become healthy. Kafka and Connect stay stopped. Migrations apply. Recreate the `db` container once after `wal_level=logical` lands so an old volume picks up the setting. Do not delete the `db_data` volume.

## 2. Catalog fallback before the profile

```bash
make run/business
```

In another shell, against the seed businesses:

```bash
curl -s "http://localhost:8080/businesses/search?q=cafe&category=cafe"
curl -s -o /dev/null -w "%{http_code}" "http://localhost:8080/businesses/search?q=no-such-word"
curl -s "http://localhost:8080/businesses/search?page=abc"
```

Expected:

- Matching names return `200` and a JSON array ordered by `ranking_score`, then `id`
- No match returns `200` and `[]`
- `page=abc` returns `400` and a `message`
- The process log shows `search_backend=catalog` while the index is missing
- `GET /businesses` still returns `404` for an empty page (unchanged)

Stop the API with Ctrl+C when finished with this step, or leave it up for the next ones.

## 3. Start capture

```bash
make deps/cdc
```

Wait until Connect is healthy and `infra/cdc/register.sh` has registered both connectors. Then:

```bash
curl -s http://localhost:9200/businesses/_count
```

Expected: the count matches the catalog (seed rows plus anything you inserted), after the initial snapshot. This can take a few seconds and should stay inside the 10-second freshness window for a new insert.

## 4. Freshness and word match

Start the API if it is not running (`make run/business`).

Insert a business whose **description** contains a word that is not in the name (use the existing create route or SQL). Within 10 seconds:

```bash
curl -s "http://localhost:8080/businesses/search?q=THAT_WORD"
```

Expected: the new business is in the array, and the log shows `search_backend=elasticsearch`.

Update `ranking_score` on two matches so the order is obvious. Search again within 10 seconds and confirm descending score. Delete the business and confirm it is gone within 10 seconds. Search the same id twice in the index (`GET /businesses/_doc/{id}`) and confirm a single document.

Location and category:

```bash
curl -s "http://localhost:8080/businesses/search?location=SP&category=cafe"
```

Expected: only rows whose category is exactly `cafe` and whose city or state is exactly `SP`. `location=paulo` does not match `Sao Paulo`.

## 5. Index outage falls back

Stop the Elasticsearch container (leave Postgres up) and search by a name that exists:

```bash
curl -s -w "\n%{http_code}\n" "http://localhost:8080/businesses/search?q=cafe"
```

Expected: `200` within 5 seconds, `search_backend=catalog`. A word that appears only in the description may disappear on this path. Start Elasticsearch again, wait 30 seconds for the open interval, search the description word, and confirm `search_backend=elasticsearch`.

## 6. Rebuild

With the profile up and at least one catalog row:

```bash
make reindex/search
curl -s "http://localhost:8080/businesses/search?size=20"
```

Expected: during the rebuild, search still returns `200` (catalog path while the index is missing). After the command exits, the index count equals the catalog count, and a fixed query matches the index rules in [search-index.md](./contracts/search-index.md).

## 7. Automated checks

```bash
make test/integration
make test/e2e
```

These cover the search body, breaker, HTTP search, fallback, and reindex. They do not start Kafka. Step 4 is the freshness check.
