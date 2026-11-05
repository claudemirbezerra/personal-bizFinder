# Research: 002-business-ranking

## R1 — Aggregate refresh inside the review write transaction

**Decision**: Change `ReviewChangedHook` so `OnReviewChanged(ctx, businessID, tx)` runs **before** `Commit`, using the same `repository.Transaction` as the review insert. On hook failure, roll back the transaction (do not return a created review with stale or missing aggregates).

**Rationale**: Spec FR-002 requires one transactional boundary. Current code commits then calls the no-op hook post-commit (`review-bizfinder/internal/review/service.go`), which cannot roll back the insert if ranking update fails and allows a window of stale aggregates.

**Alternatives considered**:
- Keep post-commit hook + compensating update — rejected (partial failure / drift).
- Outbox / async worker — rejected for lab MVP; story 05 asks for sync write-path update.
- DB trigger on `review.reviews` — rejected; less visible in Go lab and harder to unit-test formula.

## R2 — Bayesian formula constants and global prior

**Decision**: Implement  
`ranking_score = (C * m + sum_ratings) / (C + review_count)`  
with `C = 10` (constant).  
`m` = `AVG(rating)` over all rows in `review.reviews` when `COUNT(*) > 0`, else `m = 3.5`.  
Persist raw `avg_rating = AVG(rating)` for the business (0 when count = 0) and `review_count = COUNT(*)` for that `business_id`. Round/store consistently with column types: `avg_rating numeric(3,2)`, `ranking_score numeric(10,4)`.

**Rationale**: Spec FR-003/FR-004 and story 05; matches BizFinder-like Bayesian damping so one 5-star review does not beat a stable business.

**Alternatives considered**:
- Fixed `m = 3.5` always — simpler but ignores catalog quality; rejected vs spec.
- Wilson score / Elo — overkill for lab; story specifies Bayesian mean.
- Incremental update without re-read — brittle with concurrent writes; prefer recompute from reviews in-tx.

## R3 — Cross-schema UPDATE from review-bizfinder

**Decision**: Ranking repository in `review-bizfinder` issues qualified SQL: aggregate from `review.reviews`, then `UPDATE business.businesses SET avg_rating, review_count, ranking_score, updated_at… WHERE id = $businessID` on the shared DB connection (same role already used by review service; FK already crosses schemas).

**Rationale**: Constitution: “atualização no fluxo de review”; spec assumption accepts cross-schema access. Avoids HTTP call from review → business (extra failure mode, dual tx).

**Alternatives considered**:
- HTTP PATCH to business service — rejected (distributed tx, auth noise).
- Duplicate aggregates in `review` schema — rejected (business list / ES need columns on `businesses`).
- Shared Go module for SQL — optional later; keep SQL local for clarity.

## R4 — Business list sort API

**Decision**: Add optional query `sort` on `GET /businesses`:
- `ranking` (default when omitted): `ORDER BY ranking_score DESC, id ASC`
- `name`: preserve today’s `ORDER BY name ASC, id ASC` for callers that need alphabetical order

Invalid `sort` → 400. Empty result behavior unchanged (404 as today).

**Rationale**: Spec FR-005/FR-006; story `?sort=ranking` with ranking as default after feature ships. Keeping `name` avoids breaking lab habits that relied on alphabetical order without forbidding ranked browse.

**Alternatives considered**:
- Only change default ORDER BY with no query param — less flexible; still add `sort` for explicitness.
- Multi-field sorts — out of scope.
- Require `q`/`term` for ranked list — no; unfiltered ranked browse is the primary story UX (handler already allows empty term).

## R5 — Optional index on ranking_score

**Decision**: Add migration `000005_businesses_ranking_score_idx` with `CREATE INDEX … ON business.businesses (ranking_score DESC, id ASC)` (and matching down). Small, didactic, supports default list sort.

**Rationale**: Lab clarity + cheap win for `ORDER BY ranking_score`; constitution wants migrations with up/down.

**Alternatives considered**:
- Skip index until scale — acceptable but miss teaching moment; prefer include.
- Expression indexes — unnecessary.

## R6 — Reconciliation command

**Decision**: Cobra subcommand on `review-bizfinder` (e.g. `reconcile-ranking`) plus Makefile target `reconcile/ranking`. Iterates businesses (or distinct `business_id` from reviews + all businesses with zero reviews), recomputes with the same formula/`RefreshBusiness` function, commits in batches or one tx per business. Not scheduled in Compose for MVP (on-demand is enough for FR-009 / SC-006).

**Rationale**: Story 05 recommends a job; spec marks P3 / SHOULD. CLI fits lab without pg_cron or new workers.

**Alternatives considered**:
- `pg_cron` — infra complexity; deferred.
- HTTP admin endpoint — new write surface; rejected for MVP.
- Skip reconcile entirely — allowed by SHOULD but weaker DoD; include CLI.

## R7 — Package layout for ranking

**Decision**: New `review-bizfinder/internal/ranking` with pure formula helpers (unit-testable) + `RefreshBusiness` / `ReconcileAll` services; postgres implementation under `internal/repository/postgres` (e.g. `ranking.go`). Wire concrete hook in `cmd/api.go` into `ReviewServiceImpl` (add setter or constructor injection; replace `NopReviewChanged` default in production wiring).

**Rationale**: Separates math from HTTP; keeps repository pattern aligned with constitution IV.

**Alternatives considered**:
- Inline SQL in hook file — harder to test formula.
- Put formula only in business service — wrong write owner.

## R8 — Testing strategy

**Decision**:
- Unit: Bayesian formula edge cases (0 reviews → score = m; single 5 vs many 4s relative order).
- Integration/e2e: create review → `SELECT` business aggregates match expected; failed create (409/401) leaves aggregates unchanged; `GET /businesses?sort=ranking` order; reconcile fixes intentional drift.
- Share seed / fixtures; use second user/business when seed already has reviews.

**Rationale**: FR-008, SC-001–SC-006, constitution V.

## R9 — Documentation home for formula

**Decision**: Document formula, `C`, `m` / fallback, tie-break, and reconcile command in `review-bizfinder/README.md` (owner of updates). Short cross-link from root README ranking mention if helpful. Business OpenAPI/`@Description` notes default sort = ranking.

**Rationale**: Spec FR-007 / SC-004.

## R10 — Hook failure vs create response

**Decision**: If ranking refresh fails after insert but before commit → rollback → client gets 5xx (or mapped store error); no review row, no aggregate change. Do not return 201 with a warning.

**Rationale**: Aligns with FR-001/FR-002 “before treating the create as complete.”
