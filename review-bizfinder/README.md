# Review Bizfinder

Go service that creates and lists reviews for a business. The trusted author is the realm subject UUID in the `X-User-Id` header. The service does not parse the access token and does not read a `user_id` in the JSON body. Every write (`POST`, `PUT`, `PATCH`, `DELETE`) is refused with `401` unless `X-User-Id` is a UUID; reads and `/health` need no header.

On a successful create (`201`), this service also refreshes that business’s ranking aggregates on `business.businesses` in the **same database transaction**.

## Contract

- OpenAPI source of truth for this feature: [`../specs/001-review-service/contracts/openapi.yaml`](../specs/001-review-service/contracts/openapi.yaml)
- Ranking side effects: [`../specs/002-business-ranking/contracts/ranking-side-effects.md`](../specs/002-business-ranking/contracts/ranking-side-effects.md)
- Local validation: [`../specs/001-review-service/quickstart.md`](../specs/001-review-service/quickstart.md), [`../specs/002-business-ranking/quickstart.md`](../specs/002-business-ranking/quickstart.md)
- Runtime Swagger UI (after `make run/review`): `http://localhost:8081/swagger/index.html`

Gateway and frontend consumers should treat the OpenAPI file (and the generated Swagger) as the HTTP contract. Callers pass the realm subject UUID in `X-User-Id`. This service does not derive the author from an access token or from a body `user_id`.

## Ranking formula

Bayesian score written to `business.businesses.ranking_score` (and consumed by `GET /businesses` in business-bizfinder):

```text
C = 10
m = AVG(rating) over all review.reviews when the catalog is non-empty, else 3.5

sum_ratings   = SUM(rating) for the business
review_count  = COUNT(*) for the business
avg_rating    = sum_ratings / review_count   if review_count > 0 else 0   (raw mean)
ranking_score = (C * m + sum_ratings) / (C + review_count)               (Bayesian)
```

| Field | Role |
|-------|------|
| `avg_rating` | Raw mean for that business only (`numeric(3,2)`; `0` when there are no reviews) |
| `review_count` | Number of reviews for that business |
| `ranking_score` | Damped score so a single extreme rating does not dominate (`numeric(10,4)`) |

List tie-break (business service): `ranking_score DESC, id ASC`. Optional `?sort=name` keeps alphabetical order.

With `C = 10` and prior `m = 3.5`, twenty solid `4★` reviews outrank a lone `5★` — covered by unit/integration tests under `internal/ranking/`.

### Reconcile drift

If aggregates on `business.businesses` drift from `review.reviews`, recompute every business (including zero-review rows → `ranking_score = m`):

```powershell
# From repo root (loads .env)
make reconcile/ranking

# Or directly
cd review-bizfinder
go run main.go reconcile-ranking
```

Idempotent: running again with no review changes yields the same stored values (within column scale).

## Run

From the repository root:

```powershell
make deps/up
make run/review
```

Default listen port is `8081` via `REVIEW_HTTP_PORT` in `.env.example`.

## Tests

```powershell
cd review-bizfinder
go test ./...
go test -tags=integration ./internal/ranking/ ./internal/repository/postgres/ -count=1
go test -tags=e2e ./internal/review/ -run TestE2E -count=1
```

Or from the repo root: `make test/integration-review`, `make test/e2e-review`.
