# Contract: Public entry

The visitor door is Kong on `http://localhost:8000`. Capability paths are unchanged once the `/api` prefix is removed. Business JSON and review JSON stay the contracts those services already publish. This file adds the entry rules from [spec.md](../spec.md).

Author storage is in [data-model.md](../data-model.md). Plugin order and quota keys are in [research.md](../research.md) R5 and R6.

## Addresses

| Visitor request | Upstream request | Sign-in |
|-----------------|------------------|---------|
| `GET /api/businesses` | `GET /businesses` on business | none |
| `GET /api/businesses/search` | `GET /businesses/search` on business | none |
| `GET /api/businesses/{id}` | `GET /businesses/{id}` on business | none |
| `POST /api/businesses` | `POST /businesses` on business | none in this feature |
| `GET /api/businesses/{id}/reviews` | `GET /businesses/{id}/reviews` on review | none |
| `POST /api/businesses/{id}/reviews` | `POST /businesses/{id}/reviews` on review | current realm token |
| `GET /api/reviews/{id}` | `GET /reviews/{id}` on review | none |

`{id}` is one path segment. A review URL is served by review, not by the `/api/businesses` route.

Query strings are forwarded as the caller sent them. Bodies are forwarded as the caller sent them.

These are not entry routes: `/health`, `/metrics`, `/swagger`, Keycloak, and the Keycloak admin console. Sign-in, registration, and token requests go to `http://localhost:8080`.

## Sign-in on review create

`POST /api/businesses/{id}/reviews` includes:

```http
Authorization: Bearer <access token>
```

The token is RS256, `iss` is `http://localhost:8080/realms/bizfinder`, and `exp` is in the future. Kong checks the signature against the realm public key in `infra/kong/kong.yml`.

| Token | Entry result | Review row |
|-------|--------------|------------|
| Absent | `401` | none |
| Expired, altered, or other issuer | `401` | none |
| Current, for this issuer | proxied | `user_id` = token `sub` |

A current token requested from client `web` includes audience `bizfinder-api`. The entry does not reject a token for a different audience.

A public GET with an expired or altered token still returns the read. The token is not required there.

## Author header

On every proxied request the entry removes `X-User-Id` before it applies its own value.

On a review create that passed the token check, the entry sets:

```http
X-User-Id: <sub>
```

`sub` is a UUID. The review service accepts that form and rejects a missing header or a non-UUID with `401`. It ignores `user_id` in the JSON body. A direct call to the review container uses the same header rules. A numeric id such as `1` is `401` and stores nothing.

`POST /api/businesses` does not gain an `X-User-Id` from the entry. A caller-supplied value on that route is still removed.

## Quotas

Every request to the addresses above consumes one bucket. `OPTIONS` is answered by CORS and does not consume a bucket.

| Caller | Bucket | Limit in a 60-second window | Refusal |
|--------|--------|-----------------------------|---------|
| No `Authorization`, or only whitespace | client address Kong sees | 30 | `429` and `Retry-After` |
| Non-empty `Authorization` | that header value | 120 | `429` and `Retry-After` |

A signed-in request does not also consume the address bucket. Two `Authorization` values are two buckets. The upstream does not see a request that was refused for quota.

The counter is Redis database `1` on the Compose `redis` service. The quickstart runs while that Redis is up.

## Browser permission

A response to origin `http://localhost:5173` includes `Access-Control-Allow-Origin: http://localhost:5173`. Request headers allowed on that origin include `Authorization`, `Content-Type`, and `Accept`. `Retry-After` is exposed. Another `Origin` does not receive that allow-origin value.

The realm allows the same origin on client `web`, with redirect `http://localhost:5173/*`.

## Token endpoint

Not proxied by the entry.

```http
POST http://localhost:8080/realms/bizfinder/protocol/openid-connect/token
Content-Type: application/x-www-form-urlencoded

grant_type=password&client_id=web&username=ada@example.com&password=password&scope=openid
```

`200` JSON contains `access_token`. The payload's `iss` is `http://localhost:8080/realms/bizfinder`, `sub` is a UUID, and `aud` contains `bizfinder-api`. The same call with `grace@example.com` returns a different `sub`.

Browser sign-in is the authorization-code redirect on client `web` with PKCE S256. Registration is enabled on the realm. Neither screen is served by Kong.

## Status codes this entry adds

| Code | When |
|------|------|
| `401` | Review create without a current token for this issuer |
| `429` | Quota exhausted. `Retry-After` is set |

Create, conflict, validation, and not-found codes from the review service are unchanged once the request is proxied. Search and business reads keep their current codes.

## Out of this contract

- Sign-in required on `POST /api/businesses` or on any later business update or delete. Story 13.
- A service rejecting a write that never passed through Kong, beyond the review service's existing `X-User-Id` check. Story 13 extends that check.
- Audience enforcement, roles, and a quota keyed by `sub`.
