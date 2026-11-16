# Data Model: 005-api-gateway

Visitor behavior is in [spec.md](./spec.md). Route and header rules are in [contracts/gateway-routes.md](./contracts/gateway-routes.md). Why these shapes won is in [research.md](./research.md).

## Review author

`review.reviews` keeps every column it has today except the type and the foreign key of `user_id`.

| Column | Before this feature | After |
|--------|---------------------|--------|
| `id` | `bigserial` | unchanged |
| `user_id` | `bigint NOT NULL REFERENCES auth.users(id) ON DELETE RESTRICT` | `uuid NOT NULL`, no foreign key |
| `business_id` | `bigint NOT NULL REFERENCES business.businesses(id) ON DELETE RESTRICT` | unchanged |
| `rating` | `smallint` 1–5 | unchanged |
| `comment` | `text`, optional | unchanged |
| `created_at`, `updated_at` | timestamps | unchanged |

Constraints that remain:

- `UNIQUE (user_id, business_id)` named `reviews_user_id_business_id_key`. A second insert for the same pair is Postgres `23505`, which the service already returns as HTTP 409.
- `idx_reviews_business_id` on `business_id`.
- `trig_reviews_updated_at`.

`user_id` is the Keycloak subject. The handler stores `github.com/google/uuid` `String()` form: 36 lowercase hexadecimal characters with hyphens. The JSON field `user_id` is that string. `business_id` in JSON stays the decimal business id.

Rows that existed with a numeric `user_id` are deleted by migration `000006`. They are not copied. Business rows are not deleted.

There is no author state machine. A review is inserted or it is refused (401 missing or non-UUID author, 400 bad rating or body, 404 unknown business, 409 duplicate pair, 500 unexpected).

## Application login table

`auth.users` is dropped. It had `id`, `email` (`citext`), `password_hash`, and `created_at`. After `000006` the application database has no `password_hash` column and `to_regclass('auth.users')` is null.

Schema `auth` and extension `citext` stay. Nothing in this feature reads them. The down migration recreates `auth.users` with the old column types and an empty table.

Seed `000004` inserts the three demo businesses only. It does not insert Ada, Grace, or a review.

## Sign-in

A sign-in is an access token from realm `bizfinder`. This feature stores the token only in transit.

| Claim | Rule |
|-------|------|
| `iss` | `http://localhost:8080/realms/bizfinder` |
| `sub` | UUID of the realm user. This is the value written to `review.reviews.user_id` and returned as `user_id` |
| `exp` | Required. Kong rejects an expired token on review create |
| `aud` | Includes `bizfinder-api` when the token was requested for client `web`. Kong does not read this claim |

Algorithm `RS256`. One realm signing key, committed in the realm import and matched by the Kong credential. Restarting Keycloak does not change the key or the issuer.

Lab accounts that ship in the realm file:

| Email | Password | Notes |
|-------|----------|--------|
| `ada@example.com` | `password` | Smoke user. Not a row in Postgres |
| `grace@example.com` | `password` | Second subject, so two people can review one business |

A person who registers through the realm gets a new `sub`. No role is required.

## Realm records

Imported from `infra/keycloak/bizfinder-realm.json`. Not stored in the application database.

| Record | Fields that matter |
|--------|--------------------|
| Realm `bizfinder` | Registration on. SSL not required. No roles |
| Client `web` | Public. Standard flow. PKCE S256. Direct access grants on for the lab token endpoint. Redirect `http://localhost:5173/*`. Web origin `http://localhost:5173`. Audience mapper for `bizfinder-api` |
| Client `bizfinder-api` | Audience target. No browser login |
| RSA key provider | Active RS256 key. Private key in the realm file. Public key in `infra/kong/kong.yml` |
| Admin user | Created from `KC_BOOTSTRAP_ADMIN_USERNAME` and `KC_BOOTSTRAP_ADMIN_PASSWORD`. Not in the realm file |

Keycloak's H2 files live on volume `keycloak_data`. The import does not update a realm that is already there.

## Quota bucket

Not a Postgres table. Kong `rate-limiting` stores counters in Redis database `1`.

| Bucket | Redis identity | Window | Limit |
|--------|----------------|--------|-------|
| Anonymous | `X-Quota-Anon` = client address Kong sees | 60 seconds, fixed | 30 |
| Sign-in | `X-Quota-Auth` = exact `Authorization` header value | 60 seconds, fixed | 120 |
| Bypass | `bypass:` + the request id, on the bucket that must not apply | 60 seconds | never reached |

A request consumes one real bucket. A request with a non-empty `Authorization` consumes the sign-in bucket only. A request without it consumes the address bucket only. The other plugin sees the bypass key.

These headers are removed before the upstream request. They are not part of the review or business JSON.

## Business

Unchanged. `business.businesses` is still the catalog. This feature does not add an owner column. Search, list, and detail keep their current JSON. `POST /api/businesses` is proxied and is not given a sign-in rule here.
