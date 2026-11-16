# Quickstart: Public API Entry and Sign-In

Proves [spec.md](./spec.md) on a local machine. Addresses and headers: [contracts/gateway-routes.md](./contracts/gateway-routes.md). Stored author: [data-model.md](./data-model.md).

No step creates a cloud resource, a paid gateway, or a paid identity service. Keycloak, Kong, and the two APIs are the Compose profile `gateway`. Redis is the `redis` service already started with the lab.

## Prerequisites

- Docker Compose v2, `curl`, `python3` (to read the token payload)
- Repo `.env` from `.env.example`, including Postgres settings and:

```bash
KC_BOOTSTRAP_ADMIN_USERNAME=admin
KC_BOOTSTRAP_ADMIN_PASSWORD=replace-me
```

Use any admin password you want. It stays in `.env`, which is gitignored. Do not commit it.

- Ports free: Postgres `5432`, Redis `6379`, Elasticsearch `9200`, Keycloak `8080`, Kong `8000`, business debug `18080`, review debug `18081`
- Do not start `make run/business` or `make run/review` while this profile is up. Host `8080` belongs to Keycloak here.

## 1. Start the lab

```bash
make gateway/up
```

This builds the business and review images, starts profile `gateway` (and the everyday Postgres, Redis, and Elasticsearch), and applies migrations through `000006`.

Expected:

- `curl -sf http://localhost:8080/realms/bizfinder/.well-known/openid-configuration` returns JSON whose `issuer` is `http://localhost:8080/realms/bizfinder`
- `curl -sf -o /dev/null -w "%{http_code}" http://localhost:8001/status` cannot connect
- `docker compose -f infra/docker-compose.yml exec redis redis-cli ping` prints `PONG`

If you change `infra/keycloak/bizfinder-realm.json` after the first import, remove the Keycloak volume and start again. The import does not edit a realm that already exists.

## 2. Automated review tests

From `review-bizfinder`, after the UUID author change:

```bash
go test ./internal/review/ ./internal/repository/postgres/ ./internal/ranking/ -count=1
```

Expected: missing `X-User-Id` is 401, a numeric `X-User-Id` is 401, a UUID `X-User-Id` creates a review, a second create for that pair is 409. No test inserts `auth.users`.

## 3. Token

```bash
curl -s -X POST http://localhost:8080/realms/bizfinder/protocol/openid-connect/token \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  -d 'grant_type=password&client_id=web&username=ada@example.com&password=password&scope=openid'
```

Read `access_token`. The payload `iss` is `http://localhost:8080/realms/bizfinder`, `sub` is a UUID, and `aud` contains `bizfinder-api`. Repeat for `grace@example.com` and keep both tokens. The two `sub` values differ.

This call does not go through Kong.

## 4. Public read

```bash
curl -s -D - "http://localhost:8000/api/businesses/search?q=padaria" -o /tmp/search.json
```

Expected: HTTP 200 and a JSON array from the business service. The same URL on port `18080` without the `/api` prefix (`http://localhost:18080/businesses/search?q=padaria`) is the debug port, not the visitor door.

Take a business id from `GET http://localhost:8000/api/businesses` for the create calls below. Call it `$ID`.

A review read with a garbage bearer token still succeeds:

```bash
curl -s -o /dev/null -w "%{http_code}" \
  -H 'Authorization: Bearer not-a-token' \
  "http://localhost:8000/api/businesses/$ID/reviews"
```

Expected: `200`.

## 5. Review create

```bash
curl -s -o /dev/null -w "%{http_code}" \
  -X POST "http://localhost:8000/api/businesses/$ID/reviews" \
  -H 'Content-Type: application/json' \
  -d '{"rating":5,"comment":"via gateway"}'
```

Expected: `401`, and the review list does not gain a row.

```bash
curl -s -D - \
  -X POST "http://localhost:8000/api/businesses/$ID/reviews" \
  -H "Authorization: Bearer $ADA_TOKEN" \
  -H 'X-User-Id: 00000000-0000-0000-0000-000000000099' \
  -H 'Content-Type: application/json' \
  -d '{"rating":5,"comment":"via gateway","user_id":"00000000-0000-0000-0000-000000000099"}'
```

Expected: `201`. JSON `user_id` equals Ada's `sub`, not the zero UUID.

Grace's token against the same business returns `201` with Grace's `sub`. Ada's token a second time returns `409`.

Directly on the review container:

```bash
curl -s -o /dev/null -w "%{http_code}" \
  -X POST "http://localhost:18081/businesses/$ID/reviews" \
  -H 'X-User-Id: 1' \
  -H 'Content-Type: application/json' \
  -d '{"rating":4}'
```

Expected: `401`. The same call with `X-User-Id` set to a new UUID returns `201` or `409`.

## 6. Quota

Wait until a new 60-second window if step 5 just used these tokens. From the host, with no `Authorization` header, call `GET http://localhost:8000/api/businesses` 31 times within 60 seconds.

Expected: one of the last calls is `429` and the response has `Retry-After`. The business log does not have to show that refused call.

Then, from a second container on the Compose network (its own address), one `GET http://kong:8000/api/businesses` with no token.

Expected: not `429` because of the host's address bucket.

With Ada's token, 121 calls to the same URL within 60 seconds.

Expected: a `429` with `Retry-After` on that token. One call with Grace's token in that same window is not refused because of Ada's bucket.

## 7. Realm restart and the database

```bash
docker compose -f infra/docker-compose.yml --profile gateway restart keycloak
```

Wait until the discovery document answers again. Ada's token from step 3 still creates a review or returns `409` if that pair already exists. A new token's `iss` is still `http://localhost:8080/realms/bizfinder`.

```bash
docker compose -f infra/docker-compose.yml exec db \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT to_regclass('auth.users') AS users, (SELECT count(*) FROM information_schema.columns WHERE column_name = 'password_hash') AS password_hash_columns;"
```

Expected: `users` is blank and `password_hash_columns` is `0`.

```bash
docker compose -f infra/docker-compose.yml exec db \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT user_id FROM review.reviews LIMIT 3;"
```

Expected: UUID values only.

## 8. Browser origin

```bash
curl -s -D - -o /dev/null \
  -H 'Origin: http://localhost:5173' \
  "http://localhost:8000/api/businesses/search?q=cafe"
```

Expected: `Access-Control-Allow-Origin: http://localhost:5173`.

```bash
curl -s -D - -o /dev/null \
  -H 'Origin: http://evil.example' \
  "http://localhost:8000/api/businesses/search?q=cafe"
```

Expected: that response has no `Access-Control-Allow-Origin: http://evil.example`.

An authorization redirect for client `web` without a PKCE challenge is rejected by the realm. With `code_challenge_method=S256` and a challenge, the realm returns the login page rather than an unknown-client error.

## 9. Stop

```bash
make gateway/down
```

Postgres data is kept. `make deps/down` is the command that drops lab volumes, including `keycloak_data`.
