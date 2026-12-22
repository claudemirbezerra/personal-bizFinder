---
description: "Task list for authenticating every business and review write (story 13)"
---

# Tasks: Authenticate All Writes

**Input**: Design documents from `/specs/011-auth-on-writes/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Constitution V and plan.md require unit and e2e coverage for the new `401` paths and for the unchanged happy paths. Go tests are written before the code they cover and must fail first (a compile error on a missing symbol counts as failing). Kong has no automated test harness in this repo and this feature does not add one: edge behavior is proven by the quickstart steps, listed here as explicit tasks. Nothing needs a paid service or a cloud account; proof runs on Docker Compose and then on the local minikube.

**Organization**: Phases follow spec.md US1 to US5. Paths are relative to the repo root. The edge work (Kong) and the capability work (Go middleware) are independent, so US1 to US3 need no Go change and US4 needs no Kong change. Go changes target `business-bizfinder` and `review-bizfinder` only (Fiber + `log/slog`, not chi). No Go auth service, no new module, no migration, no schema change.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1 to US5 from spec.md
- Include exact file paths in descriptions

## Path Conventions

- Edge: `infra/kong/kong.yml` (Compose bind mount; Helm ConfigMap `kong-declarative` built from the same file by `make k8s/deploy`)
- Business: `business-bizfinder/cmd/`, `business-bizfinder/internal/common/`, `business-bizfinder/internal/business/`, `business-bizfinder/docs/`
- Review: `review-bizfinder/cmd/`, `review-bizfinder/internal/common/`, `review-bizfinder/internal/review/`
- Docs: `README.md`, `stories/03-business-service.md`, `business-bizfinder/README.md`, `specs/011-auth-on-writes/`
- Commands from the repo root use bash (the `Makefile` requires it). On Windows run them in Git Bash. A command that needs another directory runs in a subshell, `(cd business-bizfinder && go test ./...)`, so the shell stays in the repo root for the next `make` command.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Start from a known-green baseline so any later failure is attributable to this feature

- [X] T001 Confirm branch `011-auth-on-writes` is current with `origin/main`, then run the untagged tests in both modules and record that they pass before any change: `(cd business-bizfinder && go test ./... -count=1)` and `(cd review-bizfinder && go test ./... -count=1)`

**Checkpoint**: Both modules are green on the untouched code

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: A running lab and a recorded "before" picture, so the edge and direct-call proofs in US1 to US4 have something to compare against

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T002 Make sure `.env` has `KC_BOOTSTRAP_ADMIN_USERNAME`, `KC_BOOTSTRAP_ADMIN_PASSWORD` and the Postgres settings (copy from `.env.example` if missing; never commit it), then start the Compose lab with `make gateway/up`. Source the `get_token` and `sub_of` helpers and the `ADA_TOKEN`/`GRACE_TOKEN` variables from `specs/011-auth-on-writes/quickstart.md` section 3. Expected: `curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8000/api/businesses?size=1"` prints `200`
- [X] T003 Record the "before" behavior from `specs/011-auth-on-writes/quickstart.md` (sections 4, 5 and 8) in your notes for the PR description: anonymous `POST http://localhost:8000/api/businesses` returns `201` (the hole), anonymous review `POST` returns `401`, direct `POST http://localhost:18080/businesses` with no header returns `201`, direct review `POST http://localhost:18081/businesses/{id}/reviews` with no header returns `401`. Use a distinctive name such as "Before 13" for the business row created
- [X] T004 [P] Run the tagged suites once on the untouched code so later failures are attributable: `make test/e2e` and `make test/e2e-review` (Docker must be running; they use disposable Postgres)

**Checkpoint**: Lab is up and healthy; the open `POST /api/businesses` is demonstrated; e2e suites are green before changes

---

## Phase 3: User Story 1 - Create a business only when signed in (Priority: P1) 🎯 MVP

**Goal**: `POST /api/businesses` requires a current realm sign-in at the edge. A caller without one cannot create a business; a forged author header never reaches the capability; reads are untouched.

**Independent Test**: `specs/011-auth-on-writes/quickstart.md` section 4 on the Compose lab. Anonymous, garbage-token, and forged-header-without-token creates are `401` and store nothing. Ada's token with a forged `X-User-Id` and a body `user_id` returns `201`, the response JSON has no owner field, and the business log line carries `"user_id":"<ADA_SUB>"`.

### Implementation for User Story 1

- [X] T005 [US1] In `infra/kong/kong.yml`, edit route `business-public` of service `business`: set `methods` to `GET` and `OPTIONS` only (remove `POST`), and replace the comment "No jwt: business create stays open until story 13, and reads stay public." with a comment that this route is the public read route and every write method lives on `business-write` below (contracts/write-routes.md)
- [X] T006 [US1] In `infra/kong/kong.yml`, add route `business-write` to service `business`, directly after `business-public`: `paths: [/api/businesses]`, `methods: [POST, PUT, PATCH, DELETE]`, `strip_path: false`, plus plugin `jwt` with the config copied verbatim from route `review-create` (`key_claim_name: iss`, `claims_to_verify: [exp]`, `header_names: [authorization]`, `uri_param_names: []`, `cookie_names: []`, `run_on_preflight: false`). Do not touch the service-level plugins (`pre-function`, `cors`, `request-transformer`, `post-function`): they already strip a client `X-User-Id` and stamp the validated `sub` after `jwt` (research R1). Add a comment that any non-safe method under `/api/businesses` must stay on a `jwt` route (depends on T005, same file)
- [X] T007 [US1] Reload Kong and prove it still boots: `docker compose -f infra/docker-compose.yml --env-file .env --profile gateway restart kong`, then `docker logs personal-bizfinder-kong --tail 30` shows no declarative-config error and `curl -s -o /dev/null -w "%{http_code}\n" "http://localhost:8000/api/businesses?size=1"` prints `200` (depends on T006). If Kong exits, fix the YAML before continuing
- [X] T008 [US1] Run `specs/011-auth-on-writes/quickstart.md` section 4 in full against the Compose lab and confirm each expected result: three `401` cases with no row created, the signed-in `201` with no owner field in the JSON, the business log line with `"status":201` and `"user_id":"<ADA_SUB>"` (not `...0099`), and Grace's `201`. If a step returns `429`, wait for the next 60-second window (depends on T007)

**Checkpoint**: At this point `POST /api/businesses` is authenticated at the edge and the story is demonstrable on its own

---

## Phase 4: User Story 2 - Keep every other write behind the same sign-in (Priority: P1)

**Goal**: Review create keeps working exactly as in story 08, and every other non-safe method under the two public prefixes is refused anonymously at the edge, whether or not a capability route exists yet.

**Independent Test**: `specs/011-auth-on-writes/quickstart.md` sections 5 and 7. Review create: `401` without a token, `201` with Ada's, `409` the second time, `201` for Grace. `PUT`/`PATCH`/`DELETE` on `/api/businesses/{id}` and `/api/reviews/1`, and `POST /api/reviews`, are `401` anonymously and not `401` with a token.

### Implementation for User Story 2

- [ ] T009 [US2] In `infra/kong/kong.yml`, add route `review-write` to service `review`, after `review-read`: `paths: [/api/reviews]`, `methods: [POST, PUT, PATCH, DELETE]`, `strip_path: false`, plus plugin `jwt` with the same config block as `review-create`. Leave `review-create`, `review-list` and `review-read` unchanged. Add a comment that any non-safe method under `/api/reviews` must stay on a `jwt` route (depends on T006, same file)
- [ ] T010 [US2] Reload Kong as in T007 and run `specs/011-auth-on-writes/quickstart.md` sections 5 and 7. Confirm the review create results above, that every `anon=` line in section 7 is `401`, and that every `ada=` line is `404` or `405` (never `401`). The regex route `review-create` must still win `POST /api/businesses/{id}/reviews` over the new prefix routes (depends on T009)

**Checkpoint**: Business create and review create are both authenticated, and the default-deny rule covers the write verbs that have no handler yet

---

## Phase 5: User Story 3 - Browse without signing in (Priority: P1)

**Goal**: Splitting the business route and adding sign-in on writes does not break a single public read, a browser preflight, or the quota.

**Independent Test**: `specs/011-auth-on-writes/quickstart.md` section 6 plus a preflight and a quota check, all with no sign-in.

### Verification for User Story 3

- [ ] T011 [US3] Run `specs/011-auth-on-writes/quickstart.md` section 6 on the Compose lab: `GET /api/businesses`, `/api/businesses/search`, `/api/businesses/{id}`, `/api/businesses/{id}/reviews` each return `200` with no token, with `Authorization: Bearer not-a-token`, and with a client `X-User-Id: 1`; `GET /api/reviews/{review id}` returns `200`. A client `X-User-Id` on a read never changes the result
- [ ] T012 [US3] Check that a browser preflight for a write is still answered by the entry with no sign-in: `curl -s -D - -o /dev/null -X OPTIONS -H 'Origin: http://localhost:5173' -H 'Access-Control-Request-Method: POST' -H 'Access-Control-Request-Headers: authorization,content-type' http://localhost:8000/api/businesses` returns a `2xx` with `Access-Control-Allow-Origin: http://localhost:5173`, and the same with `Origin: http://evil.example` returns no allow-origin for that origin. This proves `OPTIONS` stays on `business-public` (T005) and never reaches `jwt`
- [ ] T013 [US3] Check that the quota is unchanged: from the host with no `Authorization`, call `GET http://localhost:8000/api/businesses` 31 times inside one minute and confirm a `429` with `Retry-After` appears, as in `specs/005-api-gateway/quickstart.md` section 6. A `401` from a refused write must not count toward it (a quick sequence of anonymous `POST`s followed by one `GET` is not `429` because of them)

**Checkpoint**: Reads, preflight and quota behave exactly as before this feature

---

## Phase 6: User Story 4 - Refuse writes that skip the public entry (Priority: P1)

**Goal**: Both services refuse `POST`, `PUT`, `PATCH` and `DELETE` that do not carry a present, UUID `X-User-Id`, before any handler runs, and never refuse a read. The rule is method-based, registered once, so a future write route is covered without another line.

**Independent Test**: `specs/011-auth-on-writes/quickstart.md` section 8 on the Compose debug ports `18080` and `18081`: no header and `X-User-Id: 1` are `401` on every write, a UUID header continues to the existing flow (`201` or `409`), and `/health` plus the reads need no header.

### Tests for User Story 4 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T014 [P] [US4] Create `business-bizfinder/internal/common/identity_test.go` (package `common`): table test over method x header using `fiber.New()` and `app.Test`. Cases: header absent and blank (`   `), `1`, `abc`, a valid lower-case UUID, a valid upper-case UUID. For `POST`, `PUT`, `PATCH`, `DELETE`: absent or blank returns `401` with body `{"message":"X-User-Id header is required"}`; `1` and `abc` return `401` with `{"message":"X-User-Id is invalid"}`; the next handler is **not** called on any `401`; a valid UUID calls the next handler and `UserID(c)` returns the canonical lower-case form. For `GET`, `HEAD`, `OPTIONS` the next handler is always called with or without the header (contracts/capability-identity.md)
- [ ] T015 [P] [US4] Create `review-bizfinder/internal/common/identity_test.go` with the same table test and assertions as T014 (the module is separate; the file is a copy in shape)
- [ ] T016 [P] [US4] Extend `business-bizfinder/cmd/api_test.go` through `cmd.CreateApp()` (no database needed, same pattern as `TestHealthAndReadyWithoutDB`): `POST /businesses`, `PUT /businesses/1`, `PATCH /businesses/1`, `DELETE /businesses/1` with no header return `401`; the same with `X-User-Id: 1` return `401`; `PUT /businesses/1` with a valid UUID header is not `401` (`404` or `405`); `GET /health` still returns `200` with body `OK`. Do not send a valid-UUID `POST /businesses` here (it would reach the database)
- [ ] T017 [P] [US4] Extend `review-bizfinder/cmd/api_test.go` through `cmd.CreateApp()` the same way for `POST /businesses/1/reviews`, `PUT /reviews/1`, `PATCH /reviews/1`, `DELETE /reviews/1`: no header and `X-User-Id: 1` return `401`; `PUT /reviews/1` with a valid UUID is not `401`; `GET /health` is `200`. Do not send a valid-UUID `POST /businesses/1/reviews` (it would reach the database)

### Implementation for User Story 4

- [ ] T018 [P] [US4] Create `business-bizfinder/internal/common/identity.go`: `func RequireUserIDOnWrites(c *fiber.Ctx) error` and `func UserID(c *fiber.Ctx) string`. For methods `POST`, `PUT`, `PATCH`, `DELETE` read `X-User-Id`, `strings.TrimSpace`, then `uuid.Parse`; blank returns `Unauthorized(c, "X-User-Id header is required")`, unparsable returns `Unauthorized(c, "X-User-Id is invalid")`, valid stores `id.String()` in `c.Locals("user_id")` and calls `c.Next()`. Every other method calls `c.Next()` without reading the header. Reuse `Unauthorized` from `internal/common/response.go`. Do not parse or validate any token (depends on T014)
- [ ] T019 [P] [US4] Create `review-bizfinder/internal/common/identity.go` with the same code and messages as T018 (depends on T015)
- [ ] T020 [US4] In `business-bizfinder/cmd/api.go` function `CreateApp`, add `app.Use(common.RequireUserIDOnWrites)` after `app.Use(recover.New())` and before `app.Get("/metrics", ...)`, so refused calls are still logged by `requestLog` and no route can bypass it (depends on T018)
- [ ] T021 [US4] In `review-bizfinder/cmd/api.go` function `CreateApp`, add `app.Use(common.RequireUserIDOnWrites)` in the same position (after `app.Use(recover.New())`, before the routes) (depends on T019)
- [ ] T022 [US4] In `review-bizfinder/internal/review/handler.go`, replace the call to `requireUserID(c)` in `PostReview` with `userID := common.UserID(c)`, delete the `requireUserID` function and the now-unused `github.com/google/uuid` import (keep the `userIDHeader` constant, the tests use it), and leave the Swagger annotations as they are. The `401` text must not change (depends on T019)
- [ ] T023 [US4] In `review-bizfinder/internal/review/handler_test.go` (tag `e2e`), make `newReviewApp()` mount `app.Use(common.RequireUserIDOnWrites)` before the routes so the test app matches `CreateApp`. The existing missing-header, numeric-header and `409` cases must pass unchanged (depends on T019, T022)
- [ ] T024 [US4] In `business-bizfinder/internal/business/handler_test.go` (tag `e2e`): make `newBusinessApp()` mount `app.Use(common.RequireUserIDOnWrites)`; define one valid test UUID constant; make the test request helper set `X-User-Id` on `POST` (used by `postBusiness` and `TestE2EPostBusinessRejectsInvalidBody`, whose `400` assertions must still pass); add `TestE2EPostBusinessRequiresUserID`: no header returns `401` with `{"message":"X-User-Id header is required"}` and a following `GET /businesses` is still the empty `404`; a valid header with extra body fields `user_id` and `owner` returns `201` and the response keeps exactly the keys `assertBusinessKeys` expects (no owner or author) (depends on T018)
- [ ] T025 [P] [US4] In `business-bizfinder/internal/business/handler.go`, update the Swaggo block of `PostBusiness`: add `@Param X-User-Id header string true "Realm subject UUID"` and `@Failure 401 {object} common.DefaultResponse`, and extend `@Description` with "Requires the X-User-Id header (the realm subject UUID the gateway sets). No owner is stored." The handler body and `domain.BusinessDTO` do not change (contracts/capability-identity.md)
- [ ] T026 [US4] Regenerate Swagger with `make docs/business` and `make docs/review`, then confirm `business-bizfinder/docs/docs.go`, `swagger.json` and `swagger.yaml` show the `X-User-Id` header and `401` on `POST /businesses`, and that `review-bizfinder/docs/` has no unexpected diff (depends on T025)
- [ ] T027 [US4] Run the tests: `(cd business-bizfinder && go test ./... -count=1 && go vet ./...)`, the same in `review-bizfinder`, then `make test/e2e` and `make test/e2e-review`. All tests, including T014 to T017, T023 and T024, pass (depends on T020 to T024, T026)
- [ ] T028 [US4] Rebuild the lab with `make gateway/up` and run `specs/011-auth-on-writes/quickstart.md` section 8 (direct calls on `18080` and `18081`): business `401`, `401`, `401`, `201`; review `401`, `401`, `201`; the capability reads and `/health` return `200` with no header. Then repeat section 4 through Kong once more to confirm the full chain (token, stamped header, middleware, `201`) still works (depends on T027)

**Checkpoint**: Writes that skip the entry are refused by both services, and the signed-in path through Kong still works end to end

---

## Phase 7: User Story 5 - Prove the path in the local lab without paid services (Priority: P2)

**Goal**: An operator can read the write contract in the README and run the whole proof on Compose and on the local minikube with no paid service or cloud account.

**Independent Test**: Follow `specs/011-auth-on-writes/quickstart.md` from section 2 to section 11 in one session. Every expected result matches, and the README table lists each business and review method and path as public or authenticated.

### Documentation for User Story 5

- [ ] T029 [P] [US5] In `README.md` section "Entrada pública" (Portuguese), replace the sentence that says only `POST /api/businesses/{id}/reviews` requires sign-in and that story 13 still owns business writes with: a table of method + path (the rows of `specs/011-auth-on-writes/contracts/write-routes.md`) marking each as público or autenticado, a sentence that qualquer `PUT`/`PATCH`/`DELETE` e `POST` sob `/api/businesses` e `/api/reviews` exige access token do Keycloak (default-deny), and a sentence that os serviços esperam `X-User-Id` (UUID do `sub`) só nas escritas e respondem `401` sem ele, e que leituras seguem sem token nem header. Keep the quota paragraph as it is
- [ ] T030 [P] [US5] In `stories/03-business-service.md` line 34, remove the "(JWT no Kong e `X-User-Id` no service ficam na story 13; até lá, interno/dev)" caveat so it states that `POST /businesses` exige `X-User-Id` e passa pelo Kong com JWT (story 13)
- [ ] T031 [P] [US5] In `business-bizfinder/README.md`, add a short "Writes" note next to where `POST /businesses` is described: it requires `X-User-Id` (realm subject UUID set by the gateway) and returns `401` without it; the service does not parse the access token and stores no owner. Mirror the wording in `review-bizfinder/README.md` line 3. If the README has no section on that endpoint, add the note under the opening description

### Proof for User Story 5

- [ ] T032 [US5] Run `specs/011-auth-on-writes/quickstart.md` sections 2 to 9 in one fresh session on Compose, from `make gateway/down` then `make gateway/up`, and record pass/fail per section. Include section 9 (`\d business.businesses` shows no owner, author or `user_id` column). This is the SC-008 session and also checks that nothing paid is needed (depends on T028, T029)
- [ ] T033 [US5] Run the sampled proof, `specs/011-auth-on-writes/quickstart.md` section 10, on the Compose lab. It collects the samples that `spec.md` SC-001 to SC-007 require (20 calls for the create, read, forged-author and direct-call checks; at least 10 anonymous trials per write method and address; no sign-in, altered, foreign-issuer and expired sign-ins for US1 scenario 3), measures the row totals before and after so "nothing stored" is checked, and handles the 30-per-minute anonymous quota by waiting for a fresh window before the read sample. Every printed line must be `PASS`; paste the output in the pull request description as the recorded outcome. These acceptance gates are not met by the single calls in T008, T010, T011 and T028 alone (depends on T032)
- [ ] T034 [US5] Run the minikube pass, `specs/011-auth-on-writes/quickstart.md` section 11, on the minikube that is already running (do not delete it). Steps: `make gateway/down` (frees port 8080), then deploy with a tag that is new for this run, `make k8s/deploy TAG="auth13-$(date +%s)"` (with the default `TAG=local` on an existing release the Pod templates are unchanged, so `rollout status` can pass while the old service processes keep running), then `kubectl -n bizfinder rollout status deploy/kong deploy/business deploy/review` and confirm both Deployments use the new image tag. Then four long-running processes, each in its own terminal: `minikube tunnel`, `kubectl -n bizfinder port-forward svc/keycloak 8080:8080`, `kubectl -n bizfinder port-forward svc/business 18080:8080`, `kubectl -n bizfinder port-forward svc/review 18081:8081`. `minikube tunnel` may need elevated permission, so ask the user to start it and the port-forwards if they cannot be started from this session. Then repeat sections 3 to 8 and the sampled proof of section 10 against `http://127.0.0.1`. The chart runs two business replicas, so read the business log from all Pods, `kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --tail=50`, never `logs deploy/business`. Expected: the same status codes and the same `user_id` as on Compose (depends on T033)
- [ ] T035 [US5] Fold any correction found in T032, T033 or T034 (a command, a status code, a field name, a timing note) back into `specs/011-auth-on-writes/quickstart.md`, so the guide matches what actually ran (depends on T034)

**Checkpoint**: The full flow is proven on Compose and on minikube, and the docs describe the final behavior

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Make the design documents match the shipped behavior and confirm nothing out of scope moved

- [ ] T036 [P] Re-read `specs/011-auth-on-writes/contracts/write-routes.md` and `specs/011-auth-on-writes/contracts/capability-identity.md` against the final code and the T032 to T034 results (status codes, the two `401` messages, which methods are guarded, the route table). Fix any wording that no longer matches, and update `specs/011-auth-on-writes/plan.md` only if a file or route listed there changed
- [ ] T037 Final scope review of `git diff origin/main`: confirm there is no change to quotas, CORS origins, the realm file `infra/keycloak/bizfinder-realm.json`, any migration under `infra/migrate/migrations/`, the Helm chart, or `domain.BusinessDTO`; confirm no token parsing was added to either service; tick every completed task in this file as `[X]`; then push the branch and update the open pull request

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup; blocks every story because the proofs need the lab and the "before" evidence
- **US1 (Phase 3)**, **US2 (Phase 4)**: Both edit `infra/kong/kong.yml`, so do them in order (T005, T006, then T009). Neither needs a Go change
- **US3 (Phase 5)**: A verification phase; needs US1 and US2 loaded in Kong
- **US4 (Phase 6)**: Independent of US1 to US3 (Go only). Can run in parallel with them if two people are working; the end-to-end re-check T028 needs the Kong changes loaded too
- **US5 (Phase 7)**: Docs tasks T029 to T031 can start any time after the behavior is settled. The proof tasks T032 to T034 need US1 to US4 complete
- **Polish (Phase 8)**: Needs everything above

### Within Each User Story

- US1 and US2: edit `kong.yml`, reload Kong, run the quickstart section
- US4: tests T014 to T017 first and failing, then the middleware files (T018, T019), then registration (T020, T021) and the handler and test-app wiring (T022 to T024), then Swagger (T025, T026), then the full run (T027, T028)

### Parallel Opportunities

- Setup/Foundational: T004 runs while the lab starts in T002
- US4 tests: T014, T015, T016, T017 touch four different files
- US4 implementation: T018 and T019 are different modules; T025 is independent of the middleware work
- US5 docs: T029, T030, T031 are three different files
- Polish: T036 is a read-and-fix pass that does not conflict with T037's review

---

## Parallel Example: User Story 4

```text
# Write the four failing tests together:
Task: "Create business-bizfinder/internal/common/identity_test.go"            (T014)
Task: "Create review-bizfinder/internal/common/identity_test.go"              (T015)
Task: "Extend business-bizfinder/cmd/api_test.go with the write 401 cases"    (T016)
Task: "Extend review-bizfinder/cmd/api_test.go with the write 401 cases"      (T017)

# Then the two middleware files together:
Task: "Create business-bizfinder/internal/common/identity.go"                 (T018)
Task: "Create review-bizfinder/internal/common/identity.go"                   (T019)
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 and Phase 2 (baseline and lab)
2. Complete Phase 3: US1 (the `kong.yml` split and the `jwt` on `business-write`)
3. **STOP and VALIDATE**: quickstart section 4. The open `POST /api/businesses` is closed at the edge
4. This alone is not the Definition of Done: constitution III also requires the capability check, so continue before merging

### Incremental Delivery

1. Setup + Foundational: lab up, "before" evidence recorded
2. US1: business create authenticated at the edge (MVP)
3. US2: review verbs and the default-deny prefixes
4. US3: reads, preflight and quota confirmed unchanged
5. US4: both services refuse unauthenticated writes
6. US5: docs and the full proof on Compose and minikube
7. Polish: contracts match the shipped behavior, final scope check, push

### Notes

- [P] tasks = different files, no dependencies
- [Story] label maps each task to a user story in spec.md
- Commit after each phase or logical group
- Do not add roles, per-owner authorization, an owner column, audience enforcement, or token parsing in the services (spec and plan keep these out)
- The anonymous quota is 30 calls per 60 seconds per address, so spread the manual proof calls over more than one minute if a step returns `429`
