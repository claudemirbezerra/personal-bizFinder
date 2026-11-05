# Feature Specification: Business Ranking

**Feature Branch**: `002-business-ranking`

**Created**: 2026-11-05

**Status**: Draft

**Input**: User description: "Implement business ranking as defined in story 05: after each successful review write, recalculate and store the business's average rating, review count, and Bayesian ranking score; make business listing default to ranking score descending; document the formula; add tests for aggregate updates and Bayesian ordering; and optionally add a reconciliation job to fix drift."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Aggregates refresh when a review is written (Priority: P1)

After a visitor successfully creates a review for a business, that business’s public quality signals (average rating, review count, and ranking score) are recalculated and stored so later listings and search can trust them.

**Why this priority**: Without consistent aggregates on the write path, ranking and “best first” browsing cannot work; this is the core of story 05.

**Independent Test**: Create a review for a business that previously had known aggregates (or none); verify the business’s average rating, review count, and ranking score match the reviews that exist for it under the documented ranking formula.

**Acceptance Scenarios**:

1. **Given** a business with no reviews, **When** the first valid review is created, **Then** the business shows `review_count` = 1, `avg_rating` equal to that review’s rating, and a `ranking_score` computed with the documented Bayesian formula.
2. **Given** a business with existing reviews, **When** another valid review is created, **Then** `avg_rating`, `review_count`, and `ranking_score` are updated to reflect all reviews for that business before the create response completes successfully.
3. **Given** a create that fails validation or conflicts, **When** the request is rejected, **Then** the business aggregates are left unchanged.
4. **Given** a successful review write that the product later supports as update or delete, **When** that write completes, **Then** the same aggregate refresh runs for the affected business (same formula and consistency rules as create).

---

### User Story 2 - Browse businesses ordered by ranking (Priority: P1)

A user looking for places can list businesses with better-reviewed establishments appearing first, using the stored ranking score.

**Why this priority**: This is the user-facing outcome of ranking (“The best first ones”); without list ordering, aggregates alone do not deliver the story’s value.

**Independent Test**: Seed or create businesses with different ranking scores; request the business list sorted by ranking and confirm descending order by ranking score.

**Acceptance Scenarios**:

1. **Given** multiple businesses with different ranking scores, **When** a visitor lists businesses with ranking sort (or with no sort after ranking is the default), **Then** results appear in descending `ranking_score` order.
2. **Given** two businesses with the same ranking score, **When** they appear in a ranked list, **Then** ordering between them is stable and documented (default: lower business id first).
3. **Given** businesses with no reviews yet, **When** they appear in a ranked list, **Then** they still appear with a defined ranking score from the prior (not omitted or errored).

---

### User Story 3 - Ranking formula is understandable and testable (Priority: P2)

Lab operators and future readers can see how ranking is computed so scores are predictable and the “few glowing reviews vs many solid reviews” cases behave as intended.

**Why this priority**: Story 05 requires a documented Bayesian approach and tests that a single extreme rating does not outrank a stable, well-reviewed business.

**Independent Test**: Using documented constants, compute expected scores for a business with one 5-star review versus one with many mid/high reviews; confirm stored scores match and relative order favors the stable business when that is the intended Bayesian outcome.

**Acceptance Scenarios**:

1. **Given** the documented formula and constants, **When** aggregates are recalculated for a business, **Then** `ranking_score` equals `(C × m + sum of ratings) / (C + review_count)`, with `avg_rating` and `review_count` stored as the raw mean and count.
2. **Given** a business with a single extreme high rating and another with many solid ratings under the same prior, **When** both are ranked, **Then** the single-outlier business does not outrank the stable one solely because of one perfect score.
3. **Given** a new contributor reading the ranking capability docs, **When** they open the service documentation for ranking, **Then** they find the formula, meaning of `C` and `m`, and defaults used in this lab.

---

### User Story 4 - Periodic reconciliation of ranking drift (Priority: P3)

Operators can periodically recompute all business aggregates from review data so any rare inconsistency between reviews and stored scores is corrected without manual SQL.

**Why this priority**: Recommended by story 05 for drift correction; not required for the primary demo if the write path is transactional and correct.

**Independent Test**: Intentionally set a business’s stored aggregates out of sync with its reviews; run reconciliation; confirm scores match a fresh recalculation from reviews.

**Acceptance Scenarios**:

1. **Given** at least one business whose stored aggregates disagree with its reviews, **When** reconciliation runs, **Then** that business’s `avg_rating`, `review_count`, and `ranking_score` match a recalculation from current reviews.
2. **Given** businesses already in sync, **When** reconciliation runs, **Then** values remain correct (idempotent) and the run completes without user-facing errors.

### Edge Cases

- Business with zero reviews: `review_count` = 0, `avg_rating` = 0 (or null displayed as empty), `ranking_score` equals the prior mean `m` under the Bayesian formula with count 0.
- Global prior `m` when the catalog has no reviews yet: use a documented fallback prior (default: 3.5 on a 1–5 scale).
- Failed review write must not partially update business aggregates.
- Concurrent review creates for different authors on the same business still leave aggregates consistent with the final set of reviews.
- Ranking sort with an empty catalog returns an empty list, not an error.
- Businesses never reviewed still sort among themselves by the tie-break rule after sharing the prior score.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: After a successful review create, the system MUST recalculate and persist for that business: raw average rating, review count, and ranking score before treating the create as complete.
- **FR-002**: Aggregate refresh MUST use the same transactional boundary as the review write so a failed write does not leave updated aggregates (and a successful write does not leave stale aggregates).
- **FR-003**: Ranking score MUST follow Bayesian average  
  `score = (C × m + sum_ratings) / (C + review_count)`,  
  with defaults `C = 10` and `m` = global mean of all review ratings when at least one review exists catalog-wide, otherwise `m = 3.5`.
- **FR-004**: The system MUST also persist raw `avg_rating` (mean of that business’s ratings) and `review_count` (count of that business’s reviews), separate from the Bayesian score.
- **FR-005**: Business listing MUST support ordering by ranking score descending, and that ordering MUST be the default sort once this feature is delivered.
- **FR-006**: Tie-breaking for equal ranking scores MUST be deterministic (default: ascending business id).
- **FR-007**: The ranking formula, constants (`C`, `m` / fallback), and tie-break MUST be documented where operators look for service behavior (README of the capability that owns ranking updates).
- **FR-008**: Automated tests MUST cover aggregate updates on review create and at least one Bayesian ordering case (few extreme reviews vs many stable reviews).
- **FR-009**: The system SHOULD provide a reconciliation path that recomputes aggregates for all businesses from current reviews (scheduled or on-demand is acceptable for the lab).
- **FR-010**: If review update or delete becomes available, those writes MUST trigger the same aggregate refresh for the affected business; until then, create is the mandatory trigger.
- **FR-011**: Stored ranking fields on businesses MUST remain the source of truth for “ranked list” in this feature and MUST be suitable for later search indexing (story 06 consumes them; indexing itself is out of scope here).

### Key Entities

- **Business aggregates**: Per-business public quality fields — average rating, number of reviews, and ranking score — kept in sync with that business’s reviews.
- **Review**: An author’s rating (1–5) for a business; the set of reviews for a business is the input to aggregate calculation.
- **Ranking prior**: Confidence weight `C` and prior mean `m` that pull scores toward a global/fallback mean when review volume is low.
- **Ranked business list**: A browsable list of businesses ordered primarily by ranking score.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: After every successful review create in acceptance tests, the target business’s average rating, review count, and ranking score match a fresh calculation from its reviews within floating-point tolerance suitable for display (e.g., ratings to 2 decimal places).
- **SC-002**: In a ranked business list of at least 5 businesses with distinct scores, 100% of adjacent pairs respect descending ranking order.
- **SC-003**: In the documented Bayesian fixture, a business with many solid reviews ranks above a business with a single perfect review when that is the formula’s outcome; the relative order is asserted in automated tests.
- **SC-004**: A new reader can locate the ranking formula and defaults in service documentation in under 2 minutes without reading source code.
- **SC-005**: A failed review create leaves business aggregates unchanged in 100% of exercised failure cases (validation, conflict, missing identity).
- **SC-006**: When reconciliation is run against intentionally drifted aggregates, 100% of sampled businesses match recalculated values afterward.

## Assumptions

- Story 05 (`stories/05-ranking.md`) is the product backlog source; this spec governs Spec Kit delivery for that story.
- Review create (and the existing extension point to react after a successful review write) already exist or are available from the review-service feature; this feature fills in real aggregate updates and list sorting.
- Review update/delete may still be out of scope in the review service; ranking still designs for “on review change,” with create as the mandatory path now.
- Defaults: `C = 10`, fallback `m = 3.5`, tie-break by ascending business id, default business list sort = ranking.
- Reconciliation (FR-009 / User Story 4) is in scope as recommended lab hygiene, not a blocker for demoing create → aggregates → ranked list.
- Elasticsearch indexing, CDC, Redis cache invalidation, and gateway changes are out of scope (story 06 and later).
- Auth rules for review writes remain as already specified (trusted author identity at the edge); ranking calculation itself does not introduce new public write endpoints.
- Global mean `m` may be computed at recalculation time from all reviews; slight catalog-wide score shifts when the global mean moves are acceptable for this lab MVP.
- Cross-schema access needed to update business aggregates from the review write path is an accepted architecture choice for this lab (constitution: ranking updated on the review flow).
