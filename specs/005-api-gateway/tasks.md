---
description: "Task list for the public API entry and local sign-in"
---

# Tasks: Public API Entry and Sign-In

**Input**: Design documents from `/specs/005-api-gateway/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/gateway-routes.md, quickstart.md

**Tests**: Included for the review service. plan.md and constitution V require the existing review unit, integration, and e2e tests to learn the UUID author. Do not add a testcontainers stack for Kong or Keycloak, and do not add a GitHub Actions workflow. Gateway proof is `specs/005-api-gateway/quickstart.md`. Update the review tests first and confirm they fail before the US1 implementation tasks.

**Organization**: Phases follow spec.md (US1→US5). Paths are relative to the repo root. `infra/kong/kong.yml` is shared, so US1, US2, US3, and US5 edit it in that order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US5 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Lab entry points that do not change Postgres or the running APIs

- [X] T001 Add `KC_BOOTSTRAP_ADMIN_USERNAME` and `KC_BOOTSTRAP_ADMIN_PASSWORD` to `.env.example` with placeholder values and a comment that the real values stay in `.env` (gitignored) and must not be committed. Do not put a working admin password in the example
- [X] T002 [P] Add `gateway/up` and `gateway/down` to `Makefile`. `gateway/up` runs `make deps/up` first, then `docker compose --env-file ../.env --profile gateway up --build -d --wait` from `infra/`, so migrations including `000006` exist before business and review start. `gateway/down` stops the `gateway` profile and does not delete volumes. Leave `deps/up` without the profile

**Checkpoint**: `make deps/up` still starts only Postgres, Redis, and Elasticsearch. The new Make targets exist

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: A local realm that issues tokens and a Compose profile that boots Kong, Keycloak, business, and review. No visitor route yet

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T003 [P] Generate one RSA-2048 key and commit it in `infra/keycloak/bizfinder-realm.json` as an active `org.keycloak.keys.KeyProvider` (`providerId` `rsa`, algorithm `RS256`, priority `100`). Realm `bizfinder`: `sslRequired` `none`, `registrationAllowed` true, no realm roles and no client roles. Client `web`: public, standard flow on, direct access grants on, PKCE S256 (`pkce.code.challenge.method`), redirect `http://localhost:5173/*`, web origin `http://localhost:5173`, audience mapper that adds client `bizfinder-api` to the access token. Client `bizfinder-api` exists only as that audience and has no standard flow. Users `ada@example.com` and `grace@example.com`, email verified, password `password`, non-temporary. Do not put the Keycloak admin username or password in this file (research R2, R3, R7)
- [X] T004 [P] Add Compose profile `gateway` to `infra/docker-compose.yml` for `keycloak`, `kong`, `business`, and `review`. Images: `quay.io/keycloak/keycloak:26.8.2` (`start-dev --import-realm`, `KC_HOSTNAME=http://localhost:8080`, `KC_HTTP_ENABLED=true`, `KC_HOSTNAME_STRICT=false`, `KC_HEALTH_ENABLED=true`, admin username and password only from the environment) and `kong:3.9.0` (`KONG_DATABASE=off`, declarative file mounted read-only, proxy `0.0.0.0:8000` published as host `8000`, admin `0.0.0.0:8001` with no host `ports:` entry). Volume `keycloak_data` on `/opt/keycloak/data`, realm file mounted at `/opt/keycloak/data/import/bizfinder-realm.json`. Business image from `business-bizfinder/Dockerfile`, container port `8080`, host `18080`. Review image from `review-bizfinder/Dockerfile`, container port `8081`, host `18081`. Inside those containers set `DB_HOST_POSTGRES_WRITE` and `DB_HOST_POSTGRES_READ` to `db`, `ELASTICSEARCH_URL` to `http://elasticsearch:9200`, and `REDIS_URL` to `redis://redis:6379/0`. Do not add a shell healthcheck to the distroless images. Do not publish business on host `8080` (research R1)
- [X] T005 Create `infra/kong/kong.yml` at `_format_version: "3.0"` with services `business` at `http://business:8080` and `review` at `http://review:8081`, no routes yet, and one consumer `bizfinder-realm`. Its JWT credential uses `algorithm: RS256`, `key` exactly `http://localhost:8080/realms/bizfinder`, the public PEM from T003, and a non-empty unused `secret`. Kong 3.9 verifies RS256 with `rsa_public_key` only (research R3)

**Checkpoint**: `make gateway/up` reaches a discovery document whose `issuer` is `http://localhost:8080/realms/bizfinder`. A password grant for `ada@example.com` / `password` on client `web` returns an access token. `http://localhost:8001/status` from the host does not connect. Kong has no visitor route yet

---

## Phase 3: User Story 1 — Create a review through one public entry (Priority: P1) 🎯 MVP

**Goal**: A current realm sign-in can create a review through Kong. The stored author is that token's `sub`. A missing, expired, or altered sign-in stores nothing. A caller-supplied author is ignored

**Independent Test**: Sign in as Ada, `POST /api/businesses/{id}/reviews` through `http://localhost:8000` with a different `X-User-Id`, and confirm the stored `user_id` is Ada's `sub`. Repeat with no token and with a bad token and confirm `401` and no new row

### Tests for User Story 1

- [ ] T006 [P] [US1] Update `review-bizfinder/internal/review/handler_test.go` and `review-bizfinder/internal/review/ranking_e2e_test.go` so `X-User-Id` is a lowercase UUID string (`github.com/google/uuid` `String()` form, 36 hexadecimal characters with hyphens). Missing header stays `401` with `X-User-Id header is required`. A numeric value such as `1` and any non-UUID stay `401` with `X-User-Id is invalid`. A body `user_id` is still ignored. Stop inserting `auth.users`. These tests must fail while `requireUserID` still parses an int64
- [ ] T007 [P] [US1] Update `review-bizfinder/internal/repository/postgres/review_test.go`, `review-bizfinder/internal/repository/postgres/review_list_test.go`, `review-bizfinder/internal/repository/postgres/review_get_test.go`, `review-bizfinder/internal/repository/postgres/common_test.go`, and `review-bizfinder/internal/repository/postgres/mock_review.go` to pass the author as that UUID string. Insert reviews with a UUID `user_id` and no `auth.users` row. Keep `business_id` as the existing integer. A second insert for the same author and business still conflicts on `reviews_user_id_business_id_key`
- [ ] T008 [P] [US1] Update `review-bizfinder/internal/review/service_test.go`, `review-bizfinder/internal/ranking/refresh_integration_test.go`, `review-bizfinder/internal/testutil/postgres.go`, and `business-bizfinder/internal/testutil/postgres.go`. `Create` takes a string author. `TruncateTablesSQL` no longer names `auth.users`. Ranking setup inserts a business and a review with a UUID author only

### Implementation for User Story 1

- [ ] T009 [P] [US1] Add `infra/migrate/migrations/000006_review_author_uuid.up.sql` and `.down.sql`, and edit `infra/migrate/migrations/000004_seed.up.sql` and `000004_seed.down.sql`. Up deletes every `review.reviews` row, drops `reviews_user_id_fkey` and `reviews_user_id_business_id_key`, changes `user_id` to `uuid NOT NULL` with no foreign key (`USING NULL` only because the table is empty), re-adds `UNIQUE (user_id, business_id)` under the name `reviews_user_id_business_id_key`, and drops `auth.users`. Leave schema `auth` and extension `citext`. Down recreates `auth.users` in the `000001` shape (`id bigserial`, `email citext` unique, `password_hash text`, `created_at`), deletes UUID reviews, restores `user_id bigint` with the foreign key and the same unique name, and states that old authors are not recreated. Seed up inserts the three demo businesses only. Seed down does not delete `auth.users` (research R8, data-model.md)
- [ ] T010 [P] [US1] In `review-bizfinder/internal/review/handler.go`, `review-bizfinder/internal/review/service.go`, and `review-bizfinder/internal/repository/postgres/review.go`, accept the author as a string. `requireUserID` trims `X-User-Id`, returns `401` `X-User-Id header is required` when empty, and `401` `X-User-Id is invalid` when `github.com/google/uuid` `Parse` fails. Persist `id.String()`. `businessID` stays `int64`. `user_id::text` remains in the select list. Delete the `23503` branch that mapped a `user_id` foreign key to `ErrUserNotFound`. An unknown business stays `23503` on `business_id` and `409` stays `23505`. Update the `X-User-Id` godoc to say the value is the realm subject UUID. Run `go mod tidy` in `review-bizfinder` so `github.com/google/uuid` is direct if the module asks. Adjust the `auth.users` comment in `review-bizfinder/internal/repository/postgres/common.go`
- [ ] T011 [US1] In `infra/kong/kong.yml`, add the review-create route `~/api/businesses/[^/]+/reviews$` for `POST` and `OPTIONS` only, `regex_priority` 200, `strip_path: false`, upstream `review`. On that route only, add `jwt` with `key_claim_name: iss`, `claims_to_verify: [exp]`, `header_names: [authorization]`, empty `uri_param_names` and `cookie_names`, `run_on_preflight: false`, and no anonymous consumer. On both services add `request-transformer` removing `X-User-Id`, `X-Quota-Anon`, and `X-Quota-Auth`, and `pre-function` instance `stamp-author` ordered `after` `request-transformer` in the access phase. `stamp-author` deletes one leading `/api` from the path. When `kong.ctx.shared.authenticated_jwt_token` is a string, base64url-decode its payload with `ngx.decode_base64` and `cjson.safe` (Kong 3.9 stores the raw compact token, not `.claims`) and, when `sub` is a UUID, set `X-User-Id` to that `sub`. Do not verify the signature again. Do not add `jwt` to any GET route or to `POST /api/businesses` (research R4, R5)

**Checkpoint**: US1 independent test passes against `make gateway/up`. `go test` for the review packages updated above passes. Quotas, public GET routes, and CORS are not required yet

---

## Phase 4: User Story 2 — Browse without signing in (Priority: P1)

**Goal**: Search, business list, business detail, review list, and one review succeed through Kong with no sign-in. A review URL is handled by the review service. A bad token on a read does not 401

**Independent Test**: With no token, `GET /api/businesses/search`, `GET /api/businesses`, `GET /api/businesses/{id}`, `GET /api/businesses/{id}/reviews`, and `GET /api/reviews/{id}` through port `8000`. Repeat the review list with `Authorization: Bearer not-a-token` and confirm `200`

### Implementation for User Story 2

- [ ] T012 [US2] In `infra/kong/kong.yml`, add `GET` and `OPTIONS` `~/api/businesses/[^/]+/reviews$` to `review` with `regex_priority` 200 and `strip_path: false`, `GET` and `OPTIONS` `/api/reviews` to `review`, and `GET`, `POST`, and `OPTIONS` `/api/businesses` to `business`. Do not attach `jwt` to these routes. They inherit service-level `request-transformer` and `stamp-author` from T011, so `/api/businesses/search` arrives as `/businesses/search` and a caller-supplied `X-User-Id` is removed. Do not put `jwt` on `POST /api/businesses` (contracts/gateway-routes.md)

**Checkpoint**: US2 independent test passes. US1 create still requires a token. `POST /api/businesses` is still reachable without a sign-in

---

## Phase 5: User Story 3 — Stop one caller from flooding the entry (Priority: P1)

**Goal**: Anonymous calls share a 30-request bucket per address. A non-empty sign-in has its own 120-request bucket and does not consume the address bucket. The 31st and 121st calls in a 60-second window are `429` with `Retry-After`

**Independent Test**: 31 anonymous `GET /api/businesses` from one address in one window, then one call from a second container on the Compose network. 121 calls with Ada's token, then one call with Grace's token

### Implementation for User Story 3

- [ ] T013 [US3] In `infra/kong/kong.yml`, add `pre-function` instance `quota-keys` on both services with no `ordering` rule so it stays ahead of `rate-limiting`. It overwrites `X-Quota-Anon` and `X-Quota-Auth`. When `Authorization` is missing or whitespace, set `X-Quota-Anon` to `kong.client.get_forwarded_ip()` and `X-Quota-Auth` to `bypass:` plus `ngx.var.request_id`. Otherwise set `X-Quota-Auth` to the exact `Authorization` value and `X-Quota-Anon` to that bypass key. Add two `rate-limiting` instances on both services, `policy: redis`, `sync_rate: -1`, `fault_tolerant: true`, `error_code: 429`, `hide_client_headers: false`, Redis host `redis` port `6379` database `1`. Instance `quota-anon`: `limit_by: header`, header `X-Quota-Anon`, `minute: 30`. Instance `quota-auth`: `limit_by: header`, header `X-Quota-Auth`, `minute: 120`. Do not set `trusted_ips`. Do not use `limit_by: consumer` (research R6, data-model.md quota bucket)

**Checkpoint**: US3 independent test passes inside one 60-second window. A refused call is not answered by business or review. Search-cache keys on Redis database `0` are untouched

---

## Phase 6: User Story 4 — Passwords leave the application database (Priority: P1)

**Goal**: The application database has no login table and no password hash. Lab people exist only in the realm. Reader-facing docs match that

**Independent Test**: After `make gateway/up`, `to_regclass('auth.users')` is null and no column is named `password_hash`. Ada and Grace obtain tokens without a row in Postgres. A direct `POST` to `http://localhost:18081` with `X-User-Id: 1` is `401`

The column change and the test updates already landed in T006–T010 so US1 could store a subject. This phase does not migrate again.

### Implementation for User Story 4

- [ ] T014 [P] [US4] Update the schema section of `README.md`. `review.reviews.user_id` is a `uuid NOT NULL` with no foreign key to a login table, unique with `business_id` under `reviews_user_id_business_id_key`. There is no `auth.users` table and no `password_hash` column. Login and the lab password live in the Keycloak realm. Businesses remain. Do not document a numeric author
- [ ] T015 [P] [US4] Update `review-bizfinder/README.md` so the trusted author is the realm subject UUID from `X-User-Id`, not an integer account id. State that the service does not parse the access token and does not read a body `user_id`

**Checkpoint**: The SQL checks in quickstart section 7 match the README. Direct numeric `X-User-Id` stays `401` from T010

---

## Phase 7: User Story 5 — Sign in from the browser and prove the path in the local lab (Priority: P2)

**Goal**: Origin `http://localhost:5173` may call Kong and the realm. An unconfigured origin may not. Restarting Keycloak keeps the issuer and accepts an unexpired token. Nothing in the path is a paid service

**Independent Test**: `curl` with `Origin: http://localhost:5173` receives `Access-Control-Allow-Origin` for that origin. `Origin: http://evil.example` does not. Restart the `keycloak` container and reuse Ada's token. An authorization redirect for client `web` without PKCE is rejected

Realm registration, PKCE S256, the fixed signing key, and volume `keycloak_data` are already in T003 and T004. This phase adds browser permission at the entry.

### Implementation for User Story 5

- [ ] T016 [US5] Add the `cors` plugin on both services in `infra/kong/kong.yml`. `origins: [http://localhost:5173]`, methods `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `OPTIONS`, request headers `Authorization`, `Content-Type`, and `Accept`, exposed header `Retry-After`, `credentials: false`. Do not list `X-User-Id` as a browser request header. Do not proxy Keycloak through Kong (research R7, contracts/gateway-routes.md)

**Checkpoint**: US5 independent test passes. Quickstart sections 1, 7, and 8 succeed without a cloud account. Changing the origin still means editing `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` together and recreating `keycloak_data`

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Operator notes that cover every story, generated review docs, and the full local proof

- [ ] T017 [P] Extend `README.md` with the visitor door `http://localhost:8000`, issuer `http://localhost:8080/realms/bizfinder`, lab users and the lab password, quotas of 30 per address and 120 per `Authorization` value in a fixed 60-second window, which of the contract routes require a sign-in, the default origin `http://localhost:5173`, and that story 13 still owns sign-in on business writes and on calls that skip Kong. State that admin credentials are environment-only, that no paid gateway or identity host is required, and that a changed realm file is picked up by removing volume `keycloak_data`
- [ ] T018 [P] Regenerate Swagger with `make docs/review` so `review-bizfinder/docs/` describes `X-User-Id` as the realm subject UUID. Do not change create status codes
- [ ] T019 Run `specs/005-api-gateway/quickstart.md` sections 2 through 8 on a local Compose lab. Confirm review `go test` passes with UUID authors, public search returns 200 without a token, review create without a token is 401, a forged `X-User-Id` is not stored, the 31st anonymous call and the 121st call of one token are 429 with `Retry-After`, `auth.users` and `password_hash` are gone, and a second origin is not allowed

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Phase 1 — blocks all user stories
- **US1 (Phase 3)**: Depends on Phase 2 — no dependency on US2–US5
- **US2 (Phase 4)**: Depends on T011, because GET routes reuse the service-level path strip and header removal
- **US3 (Phase 5)**: Depends on Phase 2 and should follow US2 so `infra/kong/kong.yml` has one writer at a time
- **US4 (Phase 6)**: Depends on T009 and T010. Docs only; no second migration
- **US5 (Phase 7)**: Depends on Phase 2. Follow US3 so the CORS edit is the last change to `infra/kong/kong.yml`
- **Polish (Phase 8)**: Depends on the stories you ship. T017 should follow T014 and T016 so the README describes quotas and CORS that already exist

### User Story Dependencies

- **US1 (P1)**: First story after the foundation. MVP
- **US2 (P1)**: Needs the Kong services and `stamp-author` from US1. Does not need quotas
- **US3 (P1)**: Needs Kong and Redis from Phase 2. Does not need a stored review. Sequenced after US2 only because both edit `infra/kong/kong.yml`
- **US4 (P1)**: Needs the migration and the UUID handler from US1. Independent of US2, US3, and US5
- **US5 (P2)**: Needs the realm and the entry from Phase 2. Browser permission is independent of quotas and of the UUID column

### Within Each User Story

- US1 tests are updated and fail before T009, T010, and T011
- Migration and Go author change before the live create check
- Kong route wiring can be written beside the Go change, and the checkpoint waits for both
- Do not start the next edit of `infra/kong/kong.yml` until the current story's checkpoint passes

### Parallel Opportunities

- T001 and T002 touch different files
- T003 and T004 touch different files. T005 waits for the public key from T003
- T006, T007, and T008 touch different test files and can run together before US1 implementation
- T009 and T010 touch migrations and Go packages. They can run together after those tests. T011 waits only for T005 and can be written in the same window, in `infra/kong/kong.yml`
- T014 and T015 touch different READMEs
- T017 and T018 touch different files after the story checkpoints
- Do not parallelize T011, T012, T013, and T016. They are successive edits of `infra/kong/kong.yml`

---

## Parallel Example: User Story 1

```bash
# Tests first, different files:
Task: "Update review-bizfinder/internal/review/handler_test.go and ranking_e2e_test.go for UUID authors"
Task: "Update repository tests and mock_review.go for a UUID author"
Task: "Update service tests, ranking integration, and both TruncateTablesSQL strings"

# Then, different trees:
Task: "Add migration 000006 and edit seed 000004"
Task: "Parse X-User-Id as a UUID in the review handler, service, and repository"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Finish Phase 1 and Phase 2
2. Finish Phase 3
3. Stop and run the US1 independent test plus `go test` in `review-bizfinder/internal/review/` and `review-bizfinder/internal/repository/postgres/`
4. Demo a review created through port `8000` whose `user_id` is the token `sub`

### Incremental Delivery

1. Setup + foundation → realm token and an empty Kong
2. US1 → protected review create and UUID author
3. US2 → public reads through the same entry
4. US3 → 30/120 quotas
5. US4 → schema docs match the dropped login table
6. US5 → browser origin and restart
7. Polish → README, Swagger, full quickstart

US1–US4 are the P1 bar from spec.md. US5 is the P2 browser contract.

### Parallel Team Strategy

1. Together: Phase 1 and Phase 2
2. One person updates the review tests and the UUID author (T006–T010)
3. One person writes `infra/kong/kong.yml` in order T011 → T012 → T013 → T016
4. Docs (T014, T015, T017, T018) after the checkpoints they describe
5. One person runs T019

---

## Notes

- [P] tasks use different files and do not depend on an unfinished task
- Do not add `services/auth` or a Go gateway
- Do not use Kong Enterprise plugins (`openid-connect`, `rate-limiting-advanced`)
- Do not put `jwt` on GET routes or on `POST /api/businesses`. Story 13 owns the remaining writes
- Do not count quotas with `limit_by: consumer` or by `sub`
- Do not trust client `X-Forwarded-For`
- Do not publish Kong Admin on the host
- Do not commit `KC_BOOTSTRAP_ADMIN_PASSWORD`
- Commit after each phase checkpoint
