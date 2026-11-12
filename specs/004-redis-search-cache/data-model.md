# Data Model: Search Result Cache

No catalog table changes and no migration. This feature stores short-lived copies of two reads the business service already returns. HTTP fields stay the ones in the search and detail responses (`id`, `name`, `description`, `category`, `city`, `state`, `avg_rating`, `review_count`, `ranking_score`). Key and log rules are in [contracts/cache-behavior.md](./contracts/cache-behavior.md).

## Stored search page

One Redis string per distinct search.

| Piece | Rule |
|-------|------|
| Identity | Lowercased term, exact category, exact location, page, page size, after the defaults the search already applies |
| Key | `search:v1:` + hex SHA-256 of the canonical JSON in [research.md](./research.md) R4 |
| Value | JSON array of public business summaries. Empty success is `[]` |
| Life | 120 seconds from the `SET` that stored this value |
| Who shares it | Every visitor. There is no user id in the key |

Relationships:

- The page is a copy of one successful Elasticsearch answer, not of the catalog.
- A newer successful index answer for the same identity overwrites the string and starts a new 120 seconds.
- A catalog change does not delete the key. The page may disagree with the catalog until the life ends.
- A catalog-fallback answer, an error, and a rejected request create no key.

State:

```text
absent --index success--> stored --120s or overwrite--> absent
absent --fallback, error, or rejected--> absent
```

## Stored business detail

One Redis string per business id.

| Piece | Rule |
|-------|------|
| Key | `business:{id}` where `id` is the trimmed path id |
| Value | JSON object of one public business detail |
| Life | 5 minutes from the `SET`, or sooner when this service forgets the key |
| Missing business | Not stored. A not-found error does not create a key |

Relationships:

- The detail is a copy of one successful catalog read.
- Insert does not forget a key. A new id has nothing stored, and a previous not-found was not stored.
- A catalog update or delete performed by this service forgets `business:{id}` when Redis accepts the `DEL`.
- A ranking change written by the review service does not forget the key. The copy may remain until the 5 minute life ends.
- A failed `DEL` leaves the stored detail in place until the life ends. The catalog write still commits.

State:

```text
absent --successful detail read--> stored --5 min, or DEL--> absent
absent --not found or error--> absent
stored --DEL failed--> stored until the life ends
```

## What is not a cache entity

- The business list (`GET /businesses`), including its `sort`.
- Review reads.
- Elasticsearch documents and catalog rows. They stay owned by the search and ranking features.
- Errors, 400 responses, and 404 responses.
