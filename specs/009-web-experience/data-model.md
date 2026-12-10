# Data Model: Web Experience

No new table, schema, or catalog field. The product reads the contracts the lab already serves. This file is the visitor-facing shape and the two addresses that have to be allowed.

## Business

A place on a search result and on its own page.

| Field | Shown | Rule |
|-------|-------|------|
| `id` | No, used in the address | Catalog id. The page address is `/businesses/{id}` |
| `name` | Yes | Required on the card and the page |
| `description` | Yes | May be empty. An empty description leaves a blank line, not a placeholder paragraph |
| `category` | Yes | Exact match when the visitor filled the category field |
| `city`, `state` | Yes | The place line. `location` matches either one exactly |
| `avg_rating` | Yes | One decimal is enough |
| `review_count` | Yes | Zero is a real count, not a hidden field |
| `ranking_score` | No | The catalog uses it for order. The screen does not add a second score |

Search response: a JSON array, already ordered by the catalog. Page size defaults to 10. The visitor sent `page` and `size` only when leaving the first page. A full page means another page may exist. A short page is the last one.

Detail response: one object with the same fields, or HTTP 404.

## Review

One person’s note on one business. The product does not edit or delete it.

| Field | Shown | Rule |
|-------|-------|------|
| `id` | No | Present on the payload |
| `user_id` | No | Realm subject. The screen does not ask for it and does not send it |
| `business_id` | No | The page the visitor already opened |
| `rating` | Yes | Integer 1 through 5. Required. The form blocks anything else |
| `comment` | Yes | Optional. Blank becomes absent. Longer than 2000 characters is rejected on the form |
| `created_at` | Yes | The list is newest first, which is the catalog order |
| `updated_at` | No | Not a second timestamp on the card |

List response: `{ "items": [], "limit": number, "offset": number }`. Default `limit` 20, `offset` 0. An unknown business id is an empty `items` array, not a failure. The page the visitor opened by a bad id still uses the business detail call, which is the 404.

Create body: `{ "rating": number, "comment"?: string }`. Success is 201 and the same review shape. The page then shows that review and the refreshed business summary.

Duplicate: HTTP 409, body `{ "message": "review already exists for this user and business" }`. The screen shows “You already reviewed this business.” and leaves the first review in place.

Too many calls: HTTP 429 with `Retry-After`. The screen says to wait and try again.

## Session

Not a stored record in the product.

| Fact | Rule |
|------|------|
| Signed out | Default. Search and detail work. The review form asks the visitor to sign in and does not POST |
| Signed in | After `login()` or `register()` returns to the product, or after `check-sso` finds a realm session. The header shows that state and a sign-out action |
| Token | Held by the Keycloak adapter for the page. Sent only as `Authorization: Bearer` on review create |
| Expired token | `updateToken` fails or the create returns 401. The product asks for sign-in again and does not claim the review was saved |
| Password | Never collected here. Account creation and sign-in happen on the realm |

Sign-out clears the adapter session and returns the product to the signed-out state.

## Addresses

| Name | Value | Used by |
|------|-------|---------|
| Dev origin | `http://localhost:5173` | Vite. Already allowed by Kong and client `web` |
| Cluster origin | `http://web.local` | Ingress host `web.local`. Added by this feature |
| Dev catalog | `http://localhost:8000` | Compose proxy, baked into the dev `VITE_API_BASE_URL` |
| Cluster catalog | `http://127.0.0.1` | Tunnel, baked into the cluster image. Path stays `/api/...` |
| Issuer | `http://localhost:8080/realms/bizfinder` | Unchanged. Port-forward of `svc/keycloak`. Client `web` |

The cluster origin and the catalog origin are different sites. Kong must allow `http://web.local` on both services. Client `web` must allow redirect `http://web.local/*` and web origin `http://web.local`. Neither change removes the Vite pair.

## Workload

The companion release `bizfinder-web` in namespace `bizfinder`. One Deployment, one Service on port 8080, one Ingress. Image `bizfinder-web:local`, pull policy `IfNotPresent`. No database, no volume, no secret. Removing this release leaves the `bizfinder` release running.

## Relationships

- A search page has many businesses.
- A business page has one business and many reviews.
- A session may author at most one review per business. The catalog enforces that. The screen only explains the refusal.
- The web workload calls the public catalog. It does not call the `business` or `review` Services by their in-cluster names.
