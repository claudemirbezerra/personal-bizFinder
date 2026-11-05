# Contract: Review create → ranking side effects

This is not a new HTTP route. It documents the **observable side effect** of the existing review create API after feature 002 is implemented. Request/response shapes stay as in `specs/001-review-service/contracts/openapi.yaml`.

## Trigger

`POST /businesses/{businessId}/reviews` with valid body and trusted `X-User-Id`, resulting in **201**.

## Guarantees

1. Before the create is committed, the review service refreshes aggregates for `businessId` on `business.businesses`.
2. After **201**, a subsequent `GET /businesses/{id}` (business service) shows:
   - `review_count` = number of reviews for that business
   - `avg_rating` = raw mean of those ratings (scale `numeric(3,2)`)
   - `ranking_score` = Bayesian score from [data-model.md](../data-model.md) (scale `numeric(10,4)`)
3. If refresh fails, the create is rolled back: **no 201**, no new review row, aggregates unchanged.
4. **401 / 400 / 409** (and other create failures) leave aggregates unchanged.

## Non-goals

- No change to create request JSON or author header rules.
- No public “recalculate ranking” HTTP API (reconcile is CLI — see [quickstart.md](../quickstart.md)).
- Review update/delete not required yet; when added, they MUST use the same in-transaction hook.
