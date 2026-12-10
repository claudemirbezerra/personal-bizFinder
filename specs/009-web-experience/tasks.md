# Tasks: Web Experience

**Input**: Design documents from `/specs/009-web-experience/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Story 11 and the visitor contract ask for three Vitest smoke cases (search render, signed-out review does not POST, HTTP 409 sentence). Those tasks are included. Write each test so it fails before its implementation. No other test suite is in scope.

**Organization**: Tasks are grouped by user story. Setup and foundational work block every story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1–US6)
- Include exact file paths in descriptions

## Path Conventions

- **Companion product**: paths under `personal-bizFinder-front/` are the checkout of `https://github.com/claudemirbezerra/personal-bizFinder-front`. Do not create `apps/web` in this lab.
- **This lab**: paths without that prefix (`infra/...`, `README.md`, `specs/009-web-experience/...`) are this repository.
- Implementation of companion tasks happens in that other checkout, on its own branch and pull request. Tasks in this file stay here.

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Empty companion app and the env contract the later stories read

- [ ] T001 Scaffold Vite + React 18 + TypeScript in the companion checkout so `personal-bizFinder-front/package.json`, `personal-bizFinder-front/index.html`, `personal-bizFinder-front/vite.config.ts`, and `personal-bizFinder-front/tsconfig.json` exist. Keep the existing Git remote. Do not add a tree under this lab.
- [ ] T002 Add `react-router-dom`, `ky`, `keycloak-js`, `vitest`, `@testing-library/react`, and `jsdom` to `personal-bizFinder-front/package.json`, with an `npm test` script that runs Vitest once
- [ ] T003 [P] Write `personal-bizFinder-front/.env.example` with `VITE_API_BASE_URL`, `VITE_KEYCLOAK_URL`, `VITE_KEYCLOAK_REALM=bizfinder`, and `VITE_KEYCLOAK_CLIENT_ID=web`. Comment that dev uses `http://localhost:8000` and `http://localhost:8080`, and the cluster image uses `http://127.0.0.1` and `http://localhost:8080`.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Types, catalog client, routes, and shared states every story renders

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T004 Create `personal-bizFinder-front/src/api/types.ts` with the Business and Review fields from `specs/009-web-experience/data-model.md`. Business shows `name`, `description`, `category`, `city`, `state`, `avg_rating`, `review_count` and hides `ranking_score`. Review shows `rating`, `comment`, and `created_at` and hides `user_id`, `business_id`, and `updated_at`. `id` is the route key only.
- [ ] T005 [P] Create `personal-bizFinder-front/src/api/client.ts` with a `ky` instance whose prefix is `import.meta.env.VITE_API_BASE_URL` plus `/api`. Send no `Authorization` header unless a caller passes one. Never set `X-User-Id`.
- [ ] T006 [P] Create `personal-bizFinder-front/src/components/status.tsx` with loading, empty, not-found, and failure states. Failure offers a retry or a way back to search and does not render a raw response body as the page.
- [ ] T007 Create `personal-bizFinder-front/src/app.tsx` and wire it from `personal-bizFinder-front/src/main.tsx` with routes `/`, `/businesses/:id`, and a catch-all not-found route that links back to `/`. Placeholder pages are enough until their story lands.
- [ ] T008 [P] Add `personal-bizFinder-front/src/styles.css` as one column with no stat strip, no promo block, and no second task on the first view. Import it from `personal-bizFinder-front/src/main.tsx`.

**Checkpoint**: Foundation ready — user stories can begin

---

## Phase 3: User Story 1 - Find a business (Priority: P1) 🎯 MVP

**Goal**: A signed-out visitor searches by words, category, and place and sees ranked catalog rows or an empty state

**Independent Test**: With the catalog mocked, a search response of two businesses renders both names. Against Compose, an empty match shows the empty state, not a failure (`specs/009-web-experience/quickstart.md` section 1).

### Tests for User Story 1 ⚠️

> **NOTE: Write this test FIRST, ensure it FAILS before implementation**

- [ ] T009 [US1] Add a Vitest test in `personal-bizFinder-front/src/pages/search-page.test.tsx` that feeds two businesses and expects both names on the page

### Implementation for User Story 1

- [ ] T010 [US1] Implement `searchBusinesses` in `personal-bizFinder-front/src/api/businesses.ts` as `GET /api/businesses/search` with optional `q`, `category`, `location`, `page`, and `size`. Treat HTTP 200 and `[]` as an empty success. Do not call `GET /api/businesses`.
- [ ] T011 [US1] Build `personal-bizFinder-front/src/pages/search-page.tsx` so the first view is the product name, one short supporting line, and the search. Show `name`, `description` (an empty description leaves a blank line, not a placeholder paragraph), `category`, `city`, `state`, `avg_rating` to one decimal, and `review_count` (zero stays visible). Hide `ranking_score`. `page` starts at 1 and `size` stays 10. Show the next page only when the array length equals `size`. A short page is the last page. Loading and failure use `personal-bizFinder-front/src/components/status.tsx`.
- [ ] T012 [US1] Render the search page on `/` from `personal-bizFinder-front/src/app.tsx` and make the first visit run with the three fields empty so the catalog’s first page appears

**Checkpoint**: User Story 1 is testable alone (`npm test` plus a signed-out search)

---

## Phase 4: User Story 2 - Read a business and its reviews (Priority: P1)

**Goal**: Opening one business shows its details and reviews, newest first, without sign-in

**Independent Test**: Open `/businesses/{id}` while signed out. A known id shows the business and its reviews. No reviews shows the empty review state. An unknown id shows not-found and a way back to search.

### Implementation for User Story 2

- [ ] T013 [P] [US2] Add `getBusiness` to `personal-bizFinder-front/src/api/businesses.ts` as `GET /api/businesses/{id}`. HTTP 404 is the not-found state, not a thrown stack.
- [ ] T014 [P] [US2] Add `listReviews` to `personal-bizFinder-front/src/api/reviews.ts` as `GET /api/businesses/{id}/reviews` with `limit` 20 and `offset` 0 by default. Render `items` in the order returned (newest first). `items: []` is the empty review state, including an unknown business id. A further page sends a higher `offset`.
- [ ] T015 [US2] Build `personal-bizFinder-front/src/pages/business-page.tsx` with one business (`name`, `description`, `category`, `city`, `state`, `avg_rating` to one decimal, `review_count`) and each review’s `rating`, `comment`, and `created_at`. Hide `ranking_score`, `user_id`, and `updated_at`. A signed-out visitor is not asked to sign in just to read. Wire the route in `personal-bizFinder-front/src/app.tsx`.
- [ ] T016 [P] [US2] Link each search result to `/businesses/{id}` from `personal-bizFinder-front/src/pages/search-page.tsx`

**Checkpoint**: User Stories 1 and 2 both work signed out

---

## Phase 5: User Story 3 - Sign in or create an account (Priority: P1)

**Goal**: Sign-in and account creation use the lab realm and return the person to this product signed in

**Independent Test**: From the product, create an account and land signed in. Sign in as `ada@example.com` / `password`, see the signed-in state, then sign out and land signed out. A failed return stays signed out with a plain sentence. Search still works signed out.

### Implementation for User Story 3

- [ ] T017 [US3] Implement `personal-bizFinder-front/src/auth/session.tsx` with `keycloak-js`: `onLoad: 'check-sso'`, `pkceMethod: 'S256'`, `checkLoginIframe: false`, no silent-check iframe. `login()` and `register()` return to the same origin. Keep the access token on the adapter only. Do not write it to `localStorage` and do not collect a password.
- [ ] T018 [US3] Add `personal-bizFinder-front/src/components/session-bar.tsx` with Sign in, Create account, the signed-in state, and sign-out. If sign-in cannot be completed, stay signed out and show a plain-language explanation, not a broken page. Mount the bar from `personal-bizFinder-front/src/app.tsx`.
- [ ] T019 [US3] Wrap the tree in the session provider from `personal-bizFinder-front/src/main.tsx` using `VITE_KEYCLOAK_URL`, `VITE_KEYCLOAK_REALM`, and `VITE_KEYCLOAK_CLIENT_ID`

**Checkpoint**: Browsing stays public, and a realm session can sign the product in and out

---

## Phase 6: User Story 4 - Leave one review (Priority: P1)

**Goal**: A signed-in person submits one rating (and an optional comment). A second review is refused in plain language. A visitor cannot POST.

**Independent Test**: Sign in, submit a valid review, see it on the business. Submit again and see “You already reviewed this business.” Sign out and confirm the action does not POST (`personal-bizFinder-front/src/pages/review-form.test.tsx` and `personal-bizFinder-front/src/pages/business-page.test.tsx`).

### Tests for User Story 4 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T020 [P] [US4] Add a Vitest test in `personal-bizFinder-front/src/pages/business-page.test.tsx` that chooses review while signed out and expects no POST
- [ ] T021 [P] [US4] Add a Vitest test in `personal-bizFinder-front/src/pages/review-form.test.tsx` that returns HTTP 409 and expects the sentence “You already reviewed this business.”

### Implementation for User Story 4

- [ ] T022 [US4] Add `createReview` to `personal-bizFinder-front/src/api/reviews.ts`. POST `{ "rating": number, "comment"?: string }` to `/api/businesses/{id}/reviews` with `Content-Type: application/json` and `Authorization: Bearer` from the adapter after `updateToken`. Omit a blank comment. Never send `user_id` or `X-User-Id`.
- [ ] T023 [US4] Build `personal-bizFinder-front/src/components/review-form.tsx`. Rating is required and is an integer 1 through 5; a missing or out-of-range rating is explained on the form and is not POSTed. Comment is optional; a blank comment becomes absent; longer than 2000 characters is rejected on the form and is not POSTed. Signed out: ask the visitor to sign in and do not POST. HTTP 409 shows “You already reviewed this business.” and leaves the first review. HTTP 401 asks for sign-in again and does not claim the review was saved. HTTP 429 says to wait and try again, and may show `Retry-After` as seconds when that header is present. Any other failure is a plain sentence plus retry, not the response body.
- [ ] T024 [US4] Mount the form only on `personal-bizFinder-front/src/pages/business-page.tsx`. On 201, show the new review and load the business summary again. Do not put the form on the search page.

**Checkpoint**: The write path matches the catalog’s one-review rule

---

## Phase 7: User Story 5 - Use it on a phone and on a wide screen (Priority: P2)

**Goal**: Search, the business page, and the review form work at phone width and desktop width without a second layout

**Independent Test**: At 390 pixels and at 1280 pixels, complete search, open a business, and reach the form with no horizontal scrolling of the page. The first view is still only the name, one line, and the search.

### Implementation for User Story 5

- [ ] T025 [US5] Finish the layout in `personal-bizFinder-front/src/styles.css` so each route is one column and one job. The first view has the product name, one short supporting line, and the search, and it has no stat strip, promo block, or second task. At a 390-pixel width and at a 1280-pixel width, search, the business page, and the form do not scroll sideways.
- [ ] T026 [US5] Keep loading, empty, not-found, and failure inside the same page in `personal-bizFinder-front/src/components/status.tsx`, `personal-bizFinder-front/src/pages/search-page.tsx`, and `personal-bizFinder-front/src/pages/business-page.tsx`. Do not add a second layout for those states.

**Checkpoint**: The three tasks fit both widths

---

## Phase 8: User Story 6 - Open the product on the local cluster (Priority: P2)

**Goal**: The product is its own workload at `http://web.local/` on the lab’s minikube, and the catalog door on `127.0.0.1` still answers

**Independent Test**: Follow `specs/009-web-experience/quickstart.md` sections 2 and 3. `http://web.local/` serves the app, sign-in returns there, a review submits, and `GET http://127.0.0.1/api/businesses` stays HTTP 200.

### Implementation for User Story 6

- [ ] T027 [P] [US6] Add `personal-bizFinder-front/Dockerfile` and `personal-bizFinder-front/nginx.conf`. The build stage is Node LTS and runs `npm run build` with `VITE_API_BASE_URL=http://127.0.0.1`, `VITE_KEYCLOAK_URL=http://localhost:8080`, `VITE_KEYCLOAK_REALM=bizfinder`, and `VITE_KEYCLOAK_CLIENT_ID=web` present as env. The runtime is `nginxinc/nginx-unprivileged` on port 8080 and falls back to `index.html` for client routes.
- [ ] T028 [P] [US6] Add the Helm chart under `personal-bizFinder-front/deploy/helm/bizfinder-web/` (`Chart.yaml`, `values.yaml`, Deployment, Service, Ingress). Release name `bizfinder-web`, namespace `bizfinder`, image `bizfinder-web:local`, pull policy `IfNotPresent`, container port 8080, ingress class `nginx`, host `web.local`, path `/`, HTTP probe `GET /`, replicas 1. No database, volume, or secret.
- [ ] T029 [P] [US6] In `infra/kong/kong.yml`, keep `^^http://localhost:5173$` and add `^^http://web.local$` on both `cors` plugins. Do not replace those entries with plain origins. Leave methods, headers, `Retry-After`, `credentials: false`, and `preflight_continue: false` unchanged.
- [ ] T030 [P] [US6] In `infra/keycloak/bizfinder-realm.json`, on client `web` (`00000000-0000-4000-8000-0000000000c1`), keep redirect `http://localhost:5173/*` and web origin `http://localhost:5173`, and add redirect `http://web.local/*` and web origin `http://web.local`.
- [ ] T031 [US6] Document image build, `minikube image load`, `helm upgrade --install bizfinder-web`, and `helm uninstall bizfinder-web -n bizfinder` in `personal-bizFinder-front/README.md`. State that `--import-realm` skips a realm that already exists, so a running lab reads that client, adds any missing redirect and web origin, writes it back, and does not remove the Vite entries. Point operators at `specs/009-web-experience/quickstart.md`.

**Checkpoint**: Uninstalling `bizfinder-web` leaves release `bizfinder` and `GET http://127.0.0.1/api/businesses` intact

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: Tell this lab about the new origin, then run the proof

- [ ] T032 [P] Update `README.md` next to the line that names `http://localhost:5173`. Add `http://web.local` as the cluster origin allowed by Kong and by client `web`. State that this pair can be added on a running realm in place (quickstart section 2). Leave the existing `keycloak_data` wipe guidance for other realm edits.
- [ ] T033 Run `specs/009-web-experience/quickstart.md` on the already running minikube. Do not delete the cluster. `npm test` passes the three smoke cases. After `helm uninstall bizfinder-web -n bizfinder`, `GET http://127.0.0.1/api/businesses` still returns HTTP 200. If a command in the quickstart is wrong, correct `specs/009-web-experience/quickstart.md`.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup — blocks all stories
- **User Stories (Phase 3+)**: Depend on Foundational
- **Polish (Phase 9)**: Depends on the stories you intend to prove. The cluster proof needs US1–US6.

### User Story Dependencies

- **User Story 1 (P1)**: After Foundational — no other story
- **User Story 2 (P1)**: After Foundational — independently reachable at `/businesses/{id}`. The search links (T016) need US1’s page.
- **User Story 3 (P1)**: After Foundational — no dependency on US1 or US2
- **User Story 4 (P1)**: After US2 (the business page) and US3 (the session). Do not start T022 until both exist.
- **User Story 5 (P2)**: After the search page, business page, and review form exist (US1, US2, US4)
- **User Story 6 (P2)**: After the app builds (US1–US5). Lab allow-list tasks T029 and T030 do not need the companion app and can start after Foundational.

### Within Each User Story

- Tests, where present, are written and failing before that story’s implementation
- Catalog functions before the page that calls them
- The story is independently checked at its checkpoint before the next priority

### Parallel Opportunities

- T003 can run beside T002
- T005, T006, and T008 can run beside T004
- After Foundational: US1, US2, and US3 can proceed together
- T013 and T014 can run together; T016 can run beside them
- T020 and T021 can run together
- T027 and T028 can run together; T029 and T030 can run together and do not wait on the image
- T032 can run beside the companion README (T031)

---

## Parallel Example: User Story 4

```text
Task: "T020 signed-out review does not POST in personal-bizFinder-front/src/pages/business-page.test.tsx"
Task: "T021 HTTP 409 sentence in personal-bizFinder-front/src/pages/review-form.test.tsx"
```

## Parallel Example: User Story 6

```text
Task: "T027 Dockerfile and nginx.conf in personal-bizFinder-front"
Task: "T028 Helm chart in personal-bizFinder-front/deploy/helm/bizfinder-web"
Task: "T029 CORS origins in infra/kong/kong.yml"
Task: "T030 client web origins in infra/keycloak/bizfinder-realm.json"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: `npm test` renders two names, and a signed-out search against Compose shows rows or an empty state

### Incremental Delivery

1. Setup + Foundational
2. User Story 1 → search works (MVP)
3. User Story 2 → a business and its reviews open signed out
4. User Story 3 → realm sign-in returns to the product
5. User Story 4 → one review, then the plain 409
6. User Story 5 → 390px and 1280px
7. User Story 6 → `web.local` on the existing minikube, catalog door unchanged
8. Polish → README line and the quickstart

### Parallel Team Strategy

1. Finish Setup and Foundational together
2. Then one person takes US1, one takes US2, one takes US3
3. US4 starts when US2 and US3 have merged
4. The lab allow-list (T029, T030, T032) can land in this repository while the companion stories are still open

---

## Notes

- [P] tasks = different files, no dependencies
- Companion code, image, Helm release, and the companion pull request stay in `personal-bizFinder-front`
- This lab only widens Kong and client `web`, plus the README line
- Do not take the host-less Ingress path `/` away from Kong
- Do not delete minikube to prove the feature
- Commit after each task or logical group
