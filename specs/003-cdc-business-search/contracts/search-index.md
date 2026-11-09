# Search index contract

HTTP request and response: [business-search.yaml](./business-search.yaml). Field list: [data-model.md](../data-model.md).

## Index

| Item | Value |
|------|--------|
| Cluster | Existing Compose service `elasticsearch`, `http://elasticsearch:9200`, security disabled |
| Index | `businesses` |
| Template | `infra/elasticsearch/businesses-index-template.json` |
| Document `_id` | Decimal `business.businesses.id` |
| Dynamic mapping | Strict. Types in research R4 |

The public JSON never includes `country`, `lat`, `lng`, `created_at`, or `updated_at`, even though the document stores them.

## Capture

Profile `cdc` only. Catalog writes do not wait for the index.

| Step | Contract |
|------|----------|
| Source | `business.businesses` via `pgoutput`, topic `bizfinder.business.businesses` |
| Apply | Upsert the new row on create, update, and snapshot. Delete the `_id` on delete or tombstone |
| Identity | One document per id. A replayed event does not insert a second document |
| Numbers | `avg_rating` and `ranking_score` are doubles. `review_count` is an integer. `id` sorts as a number |
| Freshness | With the profile running, a committed change is searchable within 10 seconds |
| First boot | `snapshot.mode=initial` loads rows already in the catalog |

`wal_level=logical` is on the everyday `db` service. Kafka and Connect are not.

## When search uses which backend

| Index result | Visitor gets |
|--------------|----------------|
| Query succeeded, including zero hits | Those hits. Term is word match on name and description |
| Timeout (2s), connection error, or index missing | Catalog list: term is a name substring; category, location, order, and page match the search contract |
| Three failures in a row | Catalog path for 30 seconds, then one trial against the index |
| Index and catalog both fail | HTTP 500, body `message` |

Operator signal, both required:

- Log field `search_backend` is `elasticsearch` or `catalog`
- Counter `business_search_requests_total` with label `backend` of those same two values

## Rebuild

`reindex-search` (Make target `reindex/search`):

1. Delete `businesses` if present.
2. Create it from the template.
3. Bulk load every current catalog row, `_id` = id.

Until step 3 has created an index that answers, search uses the catalog path. When it finishes, a fixed search matches the businesses the catalog would consider eligible under the index rules (word match, not the fallback substring).
