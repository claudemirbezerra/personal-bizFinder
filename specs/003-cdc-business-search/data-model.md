# Data Model: CDC Business Search

The catalog table is unchanged. This feature adds a search document, the query that reads it, and the rules that move a catalog change onto that document. Field-level HTTP shape is in [contracts/business-search.yaml](./contracts/business-search.yaml). Apply rules are in [contracts/search-index.md](./contracts/search-index.md).

## Catalog business (existing, source of truth)

Table `business.businesses`. No new columns and no new migration.

| Field | Role for search |
|-------|-----------------|
| `id` | Identity. Document `_id` and API `id` |
| `name`, `description` | Word match when the index answers |
| `category` | Exact filter |
| `city`, `state` | Location filter: either one equals the visitor’s location |
| `country`, `lat`, `lng` | Stored on the document so the row indexes. Not filters |
| `avg_rating`, `review_count`, `ranking_score` | Copied. Order uses `ranking_score` then `id` |
| `created_at`, `updated_at` | Stored on the document. Not filters |

`name` on the catalog list remains a substring (`ILIKE`). That rule is only the fallback path.

## Search document

One document per business in index `businesses`. `_id` is the decimal business id. Mapping is strict; types are in [research.md](./research.md) R4.

Relationships:

- A document is a copy of one catalog row.
- Ranking values on the document are whatever the catalog has stored. This feature does not derive them.
- Deleting the catalog row deletes the document. Replaying the same change updates the same `_id`.

## Search query

Visitor input, after trimming:

| Input | Required | Rule |
|-------|----------|------|
| `q` | no | Words matched OR across `name` and `description` on the index. On fallback, substring of `name` only |
| `category` | no | Exact `category` |
| `location` | no | Exact `city` or exact `state` |
| `page` | no | Integer ≥ 1, default 1. Non-numeric rejected. Below 1 becomes 1 |
| `size` | no | Integer ≥ 1, default 10. Non-numeric rejected. Below 1 becomes 10 |

All provided filters apply together. No filters means the first page of the ranking order.

`sort` and `term` are not part of this query. If a client sends them, they have no effect.

## Result

A page of public summaries, same fields as the business list: `id`, `name`, `description`, `category`, `city`, `state`, `avg_rating`, `review_count`, `ranking_score`.

Order: `ranking_score` descending, `id` ascending (numeric id, not lexicographic).

An empty page is a successful empty list.

## How a catalog change becomes a document

```text
catalog commit
    → logical WAL row (create, update, delete, or initial snapshot)
    → Kafka topic bizfinder.business.businesses
    → flat record keyed by id, or a tombstone
    → index businesses  (_id = id)
```

| Catalog event | Document |
|---------------|----------|
| Insert, update, snapshot read | Upsert full document |
| Delete | Remove `_id` |
| Same id delivered again | Still one document, latest values |
| Failed catalog write | No event |

Freshness target while profile `cdc` is running: visible to search within 10 seconds of the commit.

## Search backend state

```text
index answers  → return its hits (empty hits stay empty)
index fails    → catalog list query (name substring, same category, location, order, page)
both fail      → error, no invented rows
index healthy again after the open interval → next trial uses the index
```

Failure means timeout (2s), transport error, or missing index. Three consecutive failures skip the index for 30 seconds. Zero hits are not a failure.

During `reindex-search` the index is deleted and then filled from the catalog. The missing index is the failure case above, so search stays on the catalog until the new index answers.
