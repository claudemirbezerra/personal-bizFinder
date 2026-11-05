# Data Model: 002-business-ranking

## Storage (existing columns + optional index)

No new aggregate columns. Feature **consumes and maintains** fields already on `business.businesses` (`000002_create_businesses`) using rows in `review.reviews` (`000003_create_reviews`).

Optional migration `000005`: btree index on `(ranking_score DESC, id ASC)` — see research R5.

### Entity: Business aggregates (`business.businesses`)

| Field | Type (DB) | Meaning | Update rule |
|-------|-----------|---------|-------------|
| id | `bigserial` | Business identity | Unchanged |
| avg_rating | `numeric(3,2) NOT NULL DEFAULT 0` | Raw mean of that business’s review ratings | Set to `AVG(rating)` for `business_id`, or `0` if no reviews |
| review_count | `integer NOT NULL DEFAULT 0` | Number of reviews for that business | Set to `COUNT(*)` for `business_id` |
| ranking_score | `numeric(10,4) NOT NULL DEFAULT 0` | Bayesian ranking score | See formula below |
| updated_at | `timestamptz` | Row touch time | Trigger already fires on UPDATE |

Other business profile fields (name, category, location, …) are out of scope for mutation in this feature.

### Entity: Review (`review.reviews`) — input only

| Field | Role in ranking |
|-------|-----------------|
| business_id | Scope of per-business aggregates |
| rating | 1–5; feeds sum, avg, global `m` |
| id / user_id / comment / timestamps | Not used in score math |

### Ranking prior (non-persistent)

| Symbol | Default | Notes |
|--------|---------|-------|
| `C` | `10` | Confidence / prior weight |
| `m` | Global `AVG(rating)` over all reviews, else `3.5` | Computed at refresh time |

**Formula** (must match tests and README):

```text
sum_ratings   = SUM(rating) WHERE business_id = :id
review_count  = COUNT(*)    WHERE business_id = :id
avg_rating    = sum_ratings / review_count   if review_count > 0 else 0
ranking_score = (C * m + sum_ratings) / (C + review_count)
```

When `review_count = 0`: `avg_rating = 0`, `ranking_score = m` (because sum = 0 → `(C*m)/C = m`).

## Validation / consistency rules

| Rule | Enforce at |
|------|------------|
| Aggregates match current reviews after successful create | Same DB transaction as insert |
| Failed create leaves aggregates unchanged | Rollback |
| `rating` already 1–5 | Existing review domain + DB check |
| List default order `ranking_score DESC`, tie-break `id ASC` | Business list query |
| `sort=name` → `name ASC, id ASC` | Business list query |
| Invalid `sort` rejected | Business handler validation |
| Reconcile idempotent: recompute → same values (within numeric scale) | Ranking service |

## State transitions

```text
Business aggregates
  [stale or initial zeros]
       |  successful review create (in-tx refresh)
       |  OR reconcile-ranking
       v
  [consistent with review.reviews for that business_id]

  failed create / validation / 409
       → no transition (unchanged)
```

Review entity lifecycle unchanged (create + read only in current product).

## Relationships

```text
review.reviews (many) ──business_id──► business.businesses (one)
         │                                    ▲
         └──── ranking refresh reads ─────────┘
               and UPDATEs aggregates
```

## Precision & comparison

- Persist with DB numeric scales (`3,2` / `10,4`); tests compare with tolerance matching those scales (e.g. 0.01 for avg, 0.0001 for score) or compare after casting to the same scale.
- Tie-break never uses floating equality alone for list order — SQL `ORDER BY ranking_score DESC, id ASC` is authoritative.
