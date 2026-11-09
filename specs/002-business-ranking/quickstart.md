# Quickstart: 002-business-ranking

Validate ranking end-to-end locally. Formula and columns: [data-model.md](./data-model.md). Contracts: [contracts/](./contracts/).

## Prerequisites

- Docker running
- Go 1.26+
- Repo `.env` from `.env.example`
- Migrations applied through `000005` (ranking_score index)
- Seed present (`000004_seed`)

## Setup

```powershell
# From repo root
make deps/up
# migrate-up is included by deps/up; re-run if needed:
make migrate-up
```

Resolve ids:

```sql
SELECT id, email FROM auth.users;
SELECT id, name, avg_rating, review_count, ranking_score
FROM business.businesses
ORDER BY ranking_score DESC, id ASC;
```

Note seed may already attach reviews to some businesses (e.g. ada + Padaria Estrela). Prefer a user/business pair without an existing review for create, or expect 409.

## Run services

```powershell
# Terminal A — business (list / get)
make run/business
# Default :8080

# Terminal B — review (create + ranking refresh)
make run/review
# Default :8081
```

## Smoke scenarios

### 1. Snapshot aggregates before create (SC-001 baseline)

```powershell
curl -s "http://localhost:8080/businesses/2" | ConvertFrom-Json |
  Select-Object id, avg_rating, review_count, ranking_score
```

Record values.

### 2. Create review → aggregates update (SC-001)

```powershell
curl -i -X POST "http://localhost:8081/businesses/2/reviews" `
  -H "Content-Type: application/json" `
  -H "X-User-Id: 1" `
  -d "{\"rating\":5,\"comment\":\"Excelente\"}"
# Expect: 201
```

Re-fetch business `2`:

```powershell
curl -s "http://localhost:8080/businesses/2" | ConvertFrom-Json |
  Select-Object id, avg_rating, review_count, ranking_score
```

Expect: `review_count` increased by 1; `avg_rating` / `ranking_score` match formula in data-model (within column scale).

### 3. Failed create leaves aggregates unchanged (SC-005)

```powershell
# Missing identity
curl -i -X POST "http://localhost:8081/businesses/2/reviews" `
  -H "Content-Type: application/json" `
  -d "{\"rating\":4}"
# Expect: 401; aggregates same as after step 2

# Duplicate (same user + business)
curl -i -X POST "http://localhost:8081/businesses/2/reviews" `
  -H "Content-Type: application/json" `
  -H "X-User-Id: 1" `
  -d "{\"rating\":3}"
# Expect: 409; aggregates unchanged
```

### 4. Ranked business list (SC-002)

```powershell
curl -s "http://localhost:8080/businesses?sort=ranking&size=20"
# Or omit sort (default = ranking)
curl -s "http://localhost:8080/businesses?size=20"
```

Expect: HTTP 200 with businesses in descending `ranking_score`, ties by ascending `id`.

Alphabetical escape hatch:

```powershell
curl -s "http://localhost:8080/businesses?sort=name&size=20"
```

Invalid sort → 400:

```powershell
curl -i "http://localhost:8080/businesses?sort=popularity"
```

### 5. Bayesian ordering fixture (SC-003)

Prefer automated tests (no manual seed required):

```powershell
cd review-bizfinder
go test ./internal/ranking/ -run TestBayesianRelativeOrder -count=1
go test -tags=integration ./internal/ranking/ -run TestBayesianOrderManySolid -count=1
```

Manual sketch: two businesses, many mid/high ratings on A and a single 5 on B; list by ranking; A ranks above B when the formula says so (see `review-bizfinder/README.md`).

### 6. Documentation findability (SC-004)

Open `review-bizfinder/README.md` and confirm formula, `C`, `m` / fallback, and tie-break are documented. Root README links to that page from the `businesses` table notes.

### 7. Reconciliation (SC-006)

Intentionally drift (lab only):

```sql
UPDATE business.businesses
SET avg_rating = 0, review_count = 0, ranking_score = 0
WHERE id = 2;
```

Run reconcile:

```powershell
# From repo root (loads .env)
make reconcile/ranking

# Or:
cd review-bizfinder
go run main.go reconcile-ranking
```

Re-fetch business `2` — values match a fresh recalculation from `review.reviews`.

## Automated checks

```powershell
# From repo root
go test ./review-bizfinder/...
go test ./business-bizfinder/...
go test -tags=integration ./review-bizfinder/internal/ranking/ ./review-bizfinder/internal/repository/postgres/ -count=1
go test -tags=integration ./business-bizfinder/internal/repository/postgres/ -count=1
go test -tags=e2e ./review-bizfinder/internal/review/ -run "TestE2ECreateReviewRefreshes|TestE2EFailedCreate" -count=1
go test -tags=e2e ./business-bizfinder/internal/business/ -run "TestE2EGetBusinessesOrdersByRanking|TestE2EGetBusinessesRejectsInvalid" -count=1

# Or Makefile helpers
make test/integration-review
make test/e2e-review
```

## Scope (story 06+)

Out of scope here: Elasticsearch indexing, CDC, Redis invalidation, Kong/gateway. Postgres columns `avg_rating` / `review_count` / `ranking_score` remain the source of truth for later search consumers.

## Done when

- [x] Create updates aggregates in the same success path as 201
- [x] Failed creates do not change aggregates
- [x] Default / `sort=ranking` list order is correct
- [x] Formula documented in review README
- [x] Reconcile repairs drift
- [x] Tests cover aggregate update + Bayesian relative order
