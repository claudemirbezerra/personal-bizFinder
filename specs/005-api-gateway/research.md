# Research: 005-api-gateway

## R1 — Where the entry runs

**Decision**: Compose profile `gateway` adds four services to the file that already starts Postgres, Redis, and Elasticsearch: `keycloak` (`quay.io/keycloak/keycloak:26.8.2`), `kong` (`kong:3.9.0`), `business` (existing `business-bizfinder/Dockerfile`), and `review` (existing `review-bizfinder/Dockerfile`). `make deps/up` does not pass the profile. `make gateway/up` runs `make deps/up` first (base stack and migrations), then `docker compose --profile gateway up --build -d --wait` from `infra/`. Business and review boot against a database that already has `000006`. `make gateway/down` stops the profile and does not delete the Postgres volume.

Published host ports while the profile is up:

| Service | Host port | Who uses it |
|---------|-----------|-------------|
| Keycloak | `8080` | Browser and curl. This is the issuer host |
| Kong proxy | `8000` | Visitors. Admin `8001` listens on the Docker network only and has no `ports:` entry |
| Business | `18080` → container `8080` | Direct debug. Not the visitor door |
| Review | `18081` → container `8081` | Direct UUID check in the quickstart |

Kong upstreams are `http://business:8080` and `http://review:8081`. Inside those containers, `DB_HOST_POSTGRES_WRITE` and `DB_HOST_POSTGRES_READ` are `db`, `ELASTICSEARCH_URL` is `http://elasticsearch:9200`, and `REDIS_URL` is `redis://redis:6379/0`. Do not run `make run/business` while the profile is up: that process also wants host port `8080`.

**Rationale**: The spec fixes the issuer at `http://localhost:8080/realms/bizfinder`, and the business API already uses host `8080` for `make run/business`. Giving Keycloak the host port and moving the debug ports avoids changing the issuer. Story 08 asks for Compose DNS names as upstreams, and those names exist only when the two services are on the Compose network. Distroless images have no shell, so business and review have no HTTP healthcheck; the quickstart retries Kong, which is the visitor door. Keycloak enables `KC_HEALTH_ENABLED=true` and Compose waits on its management port `9000`.

**Alternatives considered**:

- Put Keycloak on another host port — the spec's issuer string would be wrong.
- Point Kong at `host.docker.internal` and keep `make run/*` — the story asks for Compose service names, and the proof would depend on two extra processes.
- Add Kong and Keycloak to the default `deps/up` — every lab start would take port `8080` and pull two heavy images. The profile keeps today's happy path.

## R2 — Issuer hostname

**Decision**: `KC_HOSTNAME=http://localhost:8080`, `KC_HTTP_ENABLED=true`, `KC_HOSTNAME_STRICT=false`, command `start-dev --import-realm`. Realm file mounted at `/opt/keycloak/data/import/bizfinder-realm.json`. Named volume `keycloak_data` on `/opt/keycloak/data`.

**Rationale**: Keycloak 26 hostname v2 treats a bare `KC_HOSTNAME=localhost` as a hostname and can omit the port, so the token `iss` becomes `http://localhost/realms/bizfinder`. The full URL is the 26.x form of the story's "hostname localhost, port 8080" requirement, and it pins `iss` to the spec value from both the host and a container. `KC_HOSTNAME_STRICT=false` lets a container call `http://keycloak:8080` without Keycloak rejecting the host. `start-dev` is what the story asks for. Import runs only when the realm is absent (`IGNORE_EXISTING`). A changed realm file is picked up by removing the `keycloak_data` volume, which the quickstart states.

Admin credentials are `KC_BOOTSTRAP_ADMIN_USERNAME` and `KC_BOOTSTRAP_ADMIN_PASSWORD` from the environment. `.env.example` names them with a placeholder. Compose has no default password. `.env` is gitignored.

**Alternatives considered**:

- `KC_HOSTNAME=localhost` plus `KC_HOSTNAME_PORT=8080` — works on some 26.x builds and is dropped on hostname v2. The full URL is the setting the 26.8 getting-started path documents.
- Production mode with Postgres — the story asks for `start-dev` and a volume so the dev key survives restarts. A second database is out of this feature.

## R3 — Signing key the entry can trust

**Decision**: Generate one RSA-2048 key once. Put the PKCS#8 private key and certificate in the realm JSON under `org.keycloak.keys.KeyProvider` (`providerId: rsa`, algorithm `RS256`, `active` and `enabled` true, priority `100`). Put the matching public PEM on the single Kong JWT credential. Do not generate a key at container start.

Kong credential, format version `3.0`:

- Consumer username `bizfinder-realm` (the only consumer).
- `key`: `http://localhost:8080/realms/bizfinder` (matches `key_claim_name: iss`).
- `algorithm: RS256`.
- `rsa_public_key`: the PEM.
- `secret`: a non-empty placeholder. Kong 3.9 still requires the field on the credential entity. RS256 verification uses `rsa_public_key` only (`kong/plugins/jwt/handler.lua` in 3.9.0).

The volume keeps that imported key across `docker compose restart keycloak`, which is the quickstart restart check. Replacing the key later means editing both files and recreating `keycloak_data`. This feature does not rotate keys.

**Rationale**: The OSS `jwt` plugin does not fetch JWKS. A key that `start-dev` generates on an empty volume is not known when `kong.yml` is written. A committed lab key makes the credential static. It is the same class of local fixture as the smoke password `password`. The realm admin password is a different secret and stays out of git.

**Alternatives considered**:

- An init container that reads JWKS and rewrites `kong.yml` — more moving parts, and the story accepts a manual credential update on rotation.
- Kong Enterprise `openid-connect` — paid, rejected by the spec.

## R4 — Routes and the `/api` prefix

**Decision**: DB-less Kong (`KONG_DATABASE=off`, `KONG_DECLARATIVE_CONFIG` mounted read-only). `KONG_PROXY_LISTEN=0.0.0.0:8000` is published. `KONG_ADMIN_LISTEN=0.0.0.0:8001` is not published. Router flavor stays the image default (`traditional_compatible`).

| Route | Methods | Upstream | `regex_priority` | `jwt` |
|-------|---------|----------|------------------|-------|
| `~/api/businesses/[^/]+/reviews$` | `POST`, `OPTIONS` | `review:8081` | 200 | yes |
| `~/api/businesses/[^/]+/reviews$` | `GET`, `OPTIONS` | `review:8081` | 200 | no |
| `/api/reviews` | `GET`, `OPTIONS` | `review:8081` | 0 | no |
| `/api/businesses` | `GET`, `POST`, `OPTIONS` | `business:8080` | 0 | no |

`strip_path: false` on every route. A `pre-function` rewrites the path by deleting one leading `/api`, so `/api/businesses/search` arrives as `/businesses/search` and `/api/businesses/7/reviews` arrives as `/businesses/7/reviews`. The review regex is longer and has the higher priority, so those URLs are not served by the business prefix.

`jwt` looks only at the `Authorization` header (`header_names: [authorization]`, empty `uri_param_names` and `cookie_names`). `claims_to_verify: [exp]`. `run_on_preflight: false`. No `anonymous` consumer, so a missing or bad token on the POST route exits `401` and never reaches review.

**Rationale**: `strip_path: true` on a route whose path is `/api/businesses` would also strip `/businesses` and send `/search` upstream. A one-line prefix trim keeps the capability paths the services already expose. Splitting GET and POST is required because a `jwt` plugin on a shared route would reject a review read that carries a bad token, and the spec says that read still succeeds.

**Alternatives considered**:

- One `/api` route with `strip_path: true` — cannot choose two upstreams.
- Kong Enterprise route expressions — not required. Regex plus `regex_priority` is enough on 3.9.

## R5 — Author header order

**Decision**: Two `pre-function` instances, plus `request-transformer`, plus `jwt` on the POST route only.

Access-phase order on review create:

1. `pre-function` `quota-keys` (static priority, no `ordering` rule). Sets the quota headers in R6. Overwrites anything the client sent.
2. `cors` (priority 2000). Preflight ends here.
3. `jwt` (priority 1450). On success, Kong 3.9 stores the raw compact token in `kong.ctx.shared.authenticated_jwt_token`. The value is the string, not a decoded object (`set_consumer` in `kong/plugins/jwt/handler.lua` at tag 3.9.0).
4. `rate-limiting` (priority 910). Both instances from R6.
5. `request-transformer` (priority 801). Removes `X-User-Id`, `X-Quota-Anon`, and `X-Quota-Auth`.
6. `pre-function` `stamp-author`, with:

```yaml
ordering:
  after:
    access:
      - request-transformer
```

`stamp-author` trims the `/api` prefix and, only when `authenticated_jwt_token` is a string, base64url-decodes the payload segment with `ngx.decode_base64` and `cjson.safe`. If `sub` matches a UUID, it sets `X-User-Id` to that `sub`. It does not verify the signature again. The `jwt` plugin already did, and this instance is ordered after that plugin because `jwt` (1450) runs before `request-transformer` (801).

On routes without `jwt`, step 3 is skipped. `stamp-author` still trims the path and does not set `X-User-Id`. The client header is already gone.

**Rationale**: A default `pre-function` runs at priority `1000000`, before `jwt`, so it cannot see the token, and a header it set would be removed by `request-transformer`. Ordering this one instance after `request-transformer` is the OSS way to get the story's "pre-function after jwt" sequence. Decoding the payload in the sandbox avoids `require "kong.plugins.jwt.jwt_parser"`, which the pre-function sandbox does not guarantee. Reading `.claims` on the shared context would be nil on 3.9.0.

**Alternatives considered**:

- `post-function` (priority `-1000`) — also runs after the transformer, but the story names `pre-function`.
- A custom Go or Lua plugin that forwards claims — another build, and the stock `jwt` plugin plus a few lines of `pre-function` is the whole requirement.
- Forward `X-Consumer-Username` — that would be the realm consumer, one value for every user.

## R6 — Two quotas with the stock plugin

**Decision**: Two `rate-limiting` instances on both upstream services. `policy: redis`, `sync_rate: -1`, `fault_tolerant: true`, `error_code: 429`, `hide_client_headers: false`. Redis is `redis:6379`, database `1`, so keys do not collide with the search cache on database `0`.

| Instance | `limit_by` | Header | `minute` |
|----------|------------|--------|----------|
| `quota-anon` | `header` | `X-Quota-Anon` | 30 |
| `quota-auth` | `header` | `X-Quota-Auth` | 120 |

`quota-keys` runs first and always overwrites both headers:

- `Authorization` empty or whitespace: `X-Quota-Anon` is `kong.client.get_forwarded_ip()`, and `X-Quota-Auth` is `bypass:` plus `ngx.var.request_id`.
- `Authorization` has a non-whitespace value: `X-Quota-Auth` is that header value, and `X-Quota-Anon` is `bypass:` plus `ngx.var.request_id`.

Kong does not trust client `X-Forwarded-For` (no `trusted_ips` change). The anonymous address is the address Kong sees. The quickstart's second address is a second container on the Compose network, not a spoofed header.

`fault_tolerant: true` is the plugin default: if Redis is down the plugins proxy the request. The spec leaves that case out of acceptance. The quickstart runs with Redis up. A stopped counter is not given a new behavior in this feature.

**Rationale**: One `rate-limiting` plugin has one limit. With `limit_by: header`, a missing header falls back to the client IP (`get_identifier` returns `identifier or kong.client.get_forwarded_ip()`), so a single plugin cannot count anonymous calls at 30 and signed-in calls at 120. Two instances would also double-count if both saw the real IP or the real token. The per-request `bypass:` key makes the plugin that should not apply increment a counter that never reaches its limit. `instance_name` is what lets Kong 3.9 attach `rate-limiting` twice. `sync_rate: -1` writes through, so the 31st curl in the same window is refused. The exceeded response sets `Retry-After` unless `hide_client_headers` is true.

A signed-in call does not increment the address counter. Two different `Authorization` values are two counters, including two tokens for one person. That is the spec, and it is the OSS limit the story accepts instead of `rate-limiting-advanced`.

**Alternatives considered**:

- `limit_by: consumer` — one consumer for the whole realm, so every user would share a bucket. The story rejects this.
- `limit_by: ip` plus `limit_by: header` with no bypass key — a signed-in caller would also consume the 30-call address quota. The spec forbids that.
- A custom Redis counter in Lua — reimplements the plugin the story asks for.
- Kong Enterprise sliding window per `sub` — paid, and the spec counts by token string, not by subject.

## R7 — CORS and the browser client

**Decision**: Kong `cors` on both services. `origins: [http://localhost:5173]`, methods `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS`, request headers `Authorization`, `Content-Type`, `Accept`, exposed header `Retry-After`, `credentials: false`. The realm client `web` uses the same origin for `webOrigins` and `http://localhost:5173/*` for redirect URIs. Changing the origin means editing `kong.yml` and `bizfinder-realm.json` together, then recreating the Keycloak volume so the import runs again. Document that pair in the root README.

Realm `bizfinder`:

- `sslRequired: none`, `registrationAllowed: true`.
- Client `web`: public, standard flow on, direct access grants on (lab smoke only), PKCE S256 (`pkce.code.challenge.method`), audience mapper adding client `bizfinder-api` to the access token.
- Client `bizfinder-api`: exists so that audience mapper has a target. No standard flow.
- Users `ada@example.com` and `grace@example.com`, email verified, password `password`, non-temporary.
- No realm roles and no client roles.

Smoke token request, from the host, not through Kong:

```http
POST /realms/bizfinder/protocol/openid-connect/token
Content-Type: application/x-www-form-urlencoded

grant_type=password&client_id=web&username=ada@example.com&password=password&scope=openid
```

**Rationale**: The spec's default origin is the Vite origin story 11 already names. Direct access grants on `web` are what make the story's token-endpoint smoke work without a browser. The browser path stays authorization code plus PKCE. `credentials: false` matches a caller that sends `Authorization` itself. `X-User-Id` is not a CORS request header, so a browser on that origin cannot attach it; curl still can, and Kong still removes it.

**Alternatives considered**:

- A second confidential client only for the password grant — another client the story does not name. `web` is the client the frontend will use.
- `envsubst` on `kong.yml` — one lab origin does not need a template step. Two files plus a README line are the configuration.

## R8 — Author column

**Decision**: New migration `000006_review_author_uuid`, after the existing `000005` ranking index.

Up, in order:

1. `DELETE FROM review.reviews`. Numeric authors cannot become realm subjects. The seeded Ada review is in this set. Businesses stay.
2. Drop foreign key `reviews_user_id_fkey` and unique constraint `reviews_user_id_business_id_key`.
3. `ALTER COLUMN user_id TYPE uuid USING NULL` (the table is empty, so the `NOT NULL` column has no row to fill).
4. Re-add `UNIQUE (user_id, business_id)` under the same constraint name, so the repository's `23505` → 409 mapping keeps working.
5. `DROP TABLE auth.users`. Leave schema `auth` and extension `citext` in place.

Down recreates `auth.users` with the `000001` shape, deletes any UUID reviews, alters `user_id` back to `bigint` with the foreign key and the same unique constraint. It does not invent subjects for the deleted rows. The down file says that.

Edit `000004` so a fresh database does not insert `auth.users` or the Ada review. Business seed stays. `000004` down stops deleting those users. Databases that already applied the old `000004` are fixed by `000006`, which deletes the reviews and drops the table. golang-migrate will not re-run `000004`.

Review Go:

- `requireUserID` returns `(string, error)`. Empty header: `401` and `X-User-Id header is required`. `github.com/google/uuid` `Parse` failure: `401` and `X-User-Id is invalid`. Stored and returned value is `id.String()` (lowercase canonical form). Keycloak `sub` is already that form.
- `ReviewService.Create` and `ReviewRepository.CreateReview` take `userID string`. `businessID` stays `int64`. JSON `user_id` is already a string. `user_id::text` in the select list still works for `uuid`.
- Delete the `23503` branch that mapped a `user_id` foreign key to `ErrUserNotFound`. Nothing references `auth.users` anymore. An unknown business is still `23503` on `business_id`.
- Tests, the mock, and both `TruncateTablesSQL` strings stop inserting or truncating `auth.users`. They use fixed UUID strings. Promote `github.com/google/uuid` to a direct require if `go mod tidy` asks.
- Regenerate Swaggo. The header description says the value is the realm subject UUID.

**Rationale**: `bigint` does not cast to `uuid`. Deleting the lab rows is the spec's rule. Editing `000004` keeps a new database from creating accounts that `000006` immediately drops. The handler stays the only place that interprets the header, which matches constitution IV.

**Alternatives considered**:

- Keep `auth.users` as a profile table — the spec says login accounts and password hashes are absent.
- Map old integer ids onto the Ada and Grace UUIDs — those UUIDs are Keycloak's, and they are not known as a stable pair with `bigserial` values across databases. The spec says not to invent subjects.

## R9 — What this plan does not build

**Decision**:

- No `jwt` plugin on `POST /api/businesses` or on any review read. Story 13 adds the remaining write gates and the "skip Kong and call the container" middleware.
- No check of the `aud` claim in Kong. Tokens requested for the product still carry audience `bizfinder-api` via the realm mapper. Kong accepts a current token for this issuer after signature and `exp`.
- No per-subject quota and no sliding window.
- No new GitHub Actions workflow. `review-bizfinder` tests change so the existing workflow still passes. The Compose proof is [quickstart.md](./quickstart.md).
- No `services/auth` directory. Nothing in this repo creates one; the plan does not add one.
- Health, metrics, and Swagger stay on the service ports. They are not Kong routes.

**Rationale**: Each item is either story 13, a paid plugin, or a later story (frontend, cluster, dashboards). Putting them here would widen spec 005.

**Alternatives considered**:

- Protect every write now because constitution III says so — recorded as a justified sequencing gap in [plan.md](./plan.md). The spec is the contract for this feature.
