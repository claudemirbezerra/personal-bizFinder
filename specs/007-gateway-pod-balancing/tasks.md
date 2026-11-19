---
description: "Task list for sharing each visit across ready copies on the local cluster"
---

# Tasks: Balanced Calls Across Ready Copies

**Input**: Design documents from `/specs/007-gateway-pod-balancing/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cluster-routing.md, quickstart.md

**Tests**: Unit tests only for the request log, because plan.md names `business-bizfinder/cmd/api_test.go` and `review-bizfinder/cmd/api_test.go`. Write those two tests first and confirm they fail before the middleware tasks. Do not add a minikube GitHub Actions job, a testcontainers cluster, or a LocalStack manifest. The cluster proof is `specs/007-gateway-pod-balancing/quickstart.md`.

**Organization**: Phases follow spec.md (US1→US4). Paths are relative to the repo root. `infra/kong/kong.yml` stays the only visitor-route file; the chart copies it at install time and does not fork it.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Chart skeleton and the three Make targets. No workloads yet

- [ ] T001 Create `infra/k8s/bizfinder/Chart.yaml` (`apiVersion: v2`, `name: bizfinder`, `version: 0.1.0`) and `infra/k8s/bizfinder/values.yaml` with `namespace: bizfinder`, `imagePullPolicy: IfNotPresent`, `replicaCount.business: 2`, `replicaCount.review: 2`, `replicaCount.kong: 1`, `replicaCount.redis: 1`, `replicaCount.db: 1`, `replicaCount.keycloak: 1`, images `business-bizfinder:local`, `review-bizfinder:local`, `bizfinder-migrate:local`, `kong:3.9.0`, `quay.io/keycloak/keycloak:26.8.2`, `postgres:16.3`, `redis:7-alpine`, `service.sessionAffinity: None`, `kong.upstreamKeepaliveRequests: 1`, `kong.proxyPort: 8000`, `kong.statusPort: 8100`, `kong.adminListen: 127.0.0.1:8001`, probe paths `/health` on `8080` and `8081` and `/status/ready` on `8100`, and `ingress.className: nginx` with `ingress.upstreamKeepaliveRequests: "1"`. Do not put passwords in this file
- [ ] T002 [P] Ignore generated copies in `.gitignore`: `infra/k8s/bizfinder/files/*` while keeping `infra/k8s/bizfinder/files/.gitkeep`. Those copies are `kong.yml` and `bizfinder-realm.json` produced by `k8s/up`, not a second source of truth
- [ ] T003 [P] Add `k8s/load`, `k8s/up`, and `k8s/down` to `Makefile`. `k8s/load` builds `business-bizfinder:local` from `business-bizfinder/Dockerfile`, `review-bizfinder:local` from `review-bizfinder/Dockerfile`, and `bizfinder-migrate:local` from `infra/migrate/Dockerfile`, then runs `minikube image load` for those three tags. Do not change the existing `docker/build-business`, `docker/build-review`, or `docker/build-migrate` tags (`business:local`, `review:local`, `migrate:local`). `k8s/up` copies `infra/kong/kong.yml` to `infra/k8s/bizfinder/files/kong.yml` and `infra/keycloak/bizfinder-realm.json` to `infra/k8s/bizfinder/files/bizfinder-realm.json`, then `helm upgrade --install bizfinder infra/k8s/bizfinder -n bizfinder --create-namespace`, passing `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `KC_BOOTSTRAP_ADMIN_USERNAME`, and `KC_BOOTSTRAP_ADMIN_PASSWORD` from the repo `.env`. `k8s/down` runs `helm uninstall bizfinder -n bizfinder`. Leave `gateway/up` and `deps/up` unchanged

**Checkpoint**: `make -n k8s/load` prints the three image builds. `values.yaml` contains no password. Compose targets are unchanged

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: The single-copy data plane the proof needs, because the repo has no chart yet. No visitor routing and no second copy yet

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T004 [P] Add `infra/k8s/bizfinder/templates/db.yaml`. Deployment and Service name `db`, `replicaCount.db` (1), image `postgres:16.3`, port `5432`, credentials only from the Secret in T007. One PVC for the data directory. This Service name is the hostname the apps already use (`DB_HOST_POSTGRES_WRITE` and `DB_HOST_POSTGRES_READ` are `db`)
- [ ] T005 [P] Add `infra/k8s/bizfinder/templates/redis.yaml`. Deployment and Service name `redis`, `replicaCount.redis` (1), image `redis:7-alpine`, port `6379`. No password. Database 1 remains the quota store and database 0 remains the optional cache; do not run a second Redis
- [ ] T006 [P] Add `infra/k8s/bizfinder/templates/keycloak.yaml`. Deployment and Service name `keycloak`, `replicaCount.keycloak` (1), image `quay.io/keycloak/keycloak:26.8.2`, command `start-dev --import-realm`, port `8080`. Env `KC_HOSTNAME=http://localhost:8080`, `KC_HTTP_ENABLED=true`, `KC_HOSTNAME_STRICT=false`, `KC_HEALTH_ENABLED=true`. Admin username and password only from the Secret in T007. Mount the copied realm at `/opt/keycloak/data/import/bizfinder-realm.json` and a PVC at `/opt/keycloak/data` so the dev H2 store survives a restart. Do not add a template that points Keycloak at `db`. Do not add an Ingress rule for this Service
- [ ] T007 [P] Add `infra/k8s/bizfinder/templates/secret.yaml` with keys `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `KC_BOOTSTRAP_ADMIN_USERNAME`, and `KC_BOOTSTRAP_ADMIN_PASSWORD`, each from a Helm value that `make k8s/up` sets from `.env`. The committed `values.yaml` leaves those values empty
- [ ] T008 Add `infra/k8s/bizfinder/templates/migrate-job.yaml`. Helm hook `pre-install,pre-upgrade`, `hook-weight: "-5"`, `backoffLimit: 1`, image `bizfinder-migrate:local`, command `migrate -path /migrations -database "$DATABASE_URL" up`. `DATABASE_URL` uses the Secret and host `db` port `5432` with `sslmode=disable`. Do not add a second migration path and do not implement story 10's failed-upgrade rollback

**Checkpoint**: A rendered chart contains Services named `db`, `redis`, and `keycloak`, one replica each, and a migrate Job that runs before the install. No business, review, or Kong workload yet. No password is in git

---

## Phase 3: User Story 1 — Share a visit across the ready copies of the right capability (Priority: P1) 🎯 MVP

**Goal**: A catalog call is answered by one business pod and a review call by one review pod. With two ready pods of each, a sample that is not held on one connection hits both pods. The visitor body does not name the pod

**Independent Test**: Through the Ingress, 40 `GET /api/businesses?page=1&size=1` return HTTP 200 and the `request` logs name both business pods. 40 `GET /api/businesses/{id}/reviews` return HTTP 200 and name both review pods. No review log contains the catalog path, and no response body contains a pod name (`specs/007-gateway-pod-balancing/quickstart.md` sections 1 and 2)

### Tests for User Story 1

- [ ] T009 [P] [US1] Add a test in `business-bizfinder/cmd/api_test.go` that sends `GET /health` through the Fiber app, or through a Fiber app that uses the same middleware the production app will register. Assert the status and body stay exactly what `HealthHandler` returns today, a log buffer contains the message `request` and the path `/health`, and the response body does not contain that log line or a pod name. The test must fail until T011 registers the middleware
- [ ] T010 [P] [US1] Add the same test in `review-bizfinder/cmd/api_test.go` for review `GET /health`. The test must fail until T012 registers the middleware

### Implementation for User Story 1

- [ ] T011 [US1] In `business-bizfinder/cmd/api.go`, register Fiber middleware at the start of `startHttp`, before routes, that logs `slog.Info("request", "method", ..., "path", ..., "status", ...)`. Include `"pod", os.Getenv("POD_NAME")` only when `POD_NAME` is non-empty. Do not write the pod name, or any new field, to the response. Leave `HealthHandlerPath` as `/health`
- [ ] T012 [US1] Register the same middleware in `review-bizfinder/cmd/api.go` under the same rules as T011
- [ ] T013 [P] [US1] Add `infra/k8s/bizfinder/templates/business.yaml`. Deployment name `business`, `replicaCount.business` (2), image `business-bizfinder:local`, container port `8080`. Env `DB_HOST_POSTGRES_WRITE=db`, `DB_HOST_POSTGRES_READ=db`, `HTTP_PORT=8080`, `REDIS_URL=redis://redis:6379/0`, and `ELASTICSEARCH_URL` empty so search uses the Postgres fallback. Downward API env `POD_NAME` from `metadata.name`. Service name `business`, port `8080`, `sessionAffinity: None`. No pod IP list
- [ ] T014 [P] [US1] Add `infra/k8s/bizfinder/templates/review.yaml` with the same rules as T013 for name `review`, `replicaCount.review` (2), `HTTP_PORT=8081`, container and Service port `8081`. Same `db` hosts, same empty `ELASTICSEARCH_URL`, same `REDIS_URL`, same `POD_NAME`, `sessionAffinity: None`
- [ ] T015 [US1] Add `infra/k8s/bizfinder/templates/kong.yaml`. Deployment name `kong`, `replicaCount.kong` (still 1 in this story), image `kong:3.9.0`. Env `KONG_DATABASE=off`, `KONG_DECLARATIVE_CONFIG=/etc/kong/kong.yml`, `KONG_PROXY_LISTEN=0.0.0.0:8000`, `KONG_UNTRUSTED_LUA_SANDBOX_REQUIRES=cjson.safe,resty.redis`, `KONG_NGINX_HTTP_UPSTREAM_KEEPALIVE_REQUESTS` from `kong.upstreamKeepaliveRequests` (1). Mount `files/kong.yml` read-only at `/etc/kong/kong.yml`. Service name `kong` exposes only port `8000`. The mounted file's hosts stay `business` port `8080` and `review` port `8081`
- [ ] T016 [US1] Add `infra/k8s/bizfinder/templates/ingress.yaml`. Ingress class `nginx`, backend Service `kong` port `8000` only. No rule for `keycloak`, `8001`, or `8100`

**Checkpoint**: US1 independent test passes with Kong at 1 replica. `go test ./cmd` passes in `business-bizfinder` and `review-bizfinder`. Quotas across two Kong pods are not required yet

---

## Phase 4: User Story 2 — Keep a copy that is not ready out of the visit (Priority: P1)

**Goal**: A pod that is not ready receives no new call. One remaining ready pod still answers. Zero ready pods for a capability return HTTP 503 within 5 seconds, and the other capability does not answer that call

**Independent Test**: Scale `deploy/business` to 1 and send 20 catalog reads: all HTTP 200 on the remaining pod. Scale `deploy/review` to 0 and `GET /api/businesses/{id}/reviews`: HTTP 503 within 5 seconds and no business `request` log for that path (`quickstart.md` section 3)

### Implementation for User Story 2

- [ ] T017 [P] [US2] In `infra/k8s/bizfinder/templates/business.yaml`, add a readiness probe `GET /health` on port `8080`. A pod that fails it, or is stopped, must leave the Service endpoints. Do not add a lab flag that forces `/health` to fail while the process stays up. Do not invent `/ready` (that path is story 12)
- [ ] T018 [P] [US2] In `infra/k8s/bizfinder/templates/review.yaml`, add a readiness probe `GET /health` on port `8081` with the same endpoint rule as T017
- [ ] T019 [P] [US2] In `infra/kong/kong.yml`, on both services `business` and `review`, set `connect_timeout: 1000`, `read_timeout: 3000`, `write_timeout: 3000`, and `retries: 0`. Do not change hosts, ports, routes, plugins, or the Redis `INCR` block. `retries: 0` means one visitor call is one upstream attempt

**Checkpoint**: US2 independent test passes. US1 samples still hit both pods when two are ready. Compose `make gateway/up` still uses this same `kong.yml`

---

## Phase 5: User Story 3 — Add and remove a copy without editing the entry (Priority: P1)

**Goal**: Raising or lowering the business replica count changes membership of Service `business` without an edit to Kong. A visitor header that names a pod does not choose the pod

**Independent Test**: Scale `deploy/business` to 3, send up to 50 catalog reads, and see the new pod in the `request` logs. Scale back to 2 (or delete that pod) and the next 20 reads have zero lines from the removed pod. `infra/kong/kong.yml` is byte-for-byte the same aside from the T019 timeout fields (`quickstart.md` section 4)

### Implementation for User Story 3

- [ ] T020 [US3] In `infra/k8s/bizfinder/values.yaml` and `infra/k8s/bizfinder/templates/business.yaml`, `infra/k8s/bizfinder/templates/review.yaml`, and `infra/k8s/bizfinder/templates/kong.yaml`, the copy count is only the integer `replicaCount` value. Delete any pod name, pod IP, or Kong `targets` list if one appeared. Do not add a `pre-function` in `infra/kong/kong.yml` that reads a caller-supplied pod header. Changing `replicaCount.business` must not require an edit to `infra/kong/kong.yml`

**Checkpoint**: US3 independent test passes with no commit to `infra/kong/kong.yml` beyond T019

---

## Phase 6: User Story 4 — Share the front door across entry copies (Priority: P2)

**Goal**: Two Kong pods both serve calls from the Ingress. They share one anonymous quota in Redis. A Kong pod that is not ready receives no new door call. Realm admin and Kong admin stay off the door

**Independent Test**: 20 catalog reads through the Ingress show both Kong pods in `kubectl logs --prefix`. The anonymous 31st call is HTTP 429 when both pods served some of the first 30 and neither served 30 alone. A curl from a pod inside the namespace still gets HTTP 200. One review create with Ada's token stores her `sub` (`quickstart.md` sections 5 and 6)

### Implementation for User Story 4

- [ ] T021 [US4] In `infra/k8s/bizfinder/values.yaml` set `replicaCount.kong` to 2. In `infra/k8s/bizfinder/templates/kong.yaml` set `KONG_ADMIN_LISTEN` to `127.0.0.1:8001` (not a Service port), `KONG_STATUS_LISTEN` to `0.0.0.0:8100`, and a readiness probe `GET /status/ready` on port `8100`. The Service still publishes only `8000`. Do not change the Redis calls in `infra/kong/kong.yml`: both pods keep `red:connect("redis", 6379)` and database 1. Do not set a `policy: local` counter
- [ ] T022 [P] [US4] In `infra/k8s/bizfinder/templates/ingress.yaml` set annotation `nginx.ingress.kubernetes.io/upstream-keepalive-requests: "1"` from `ingress.upstreamKeepaliveRequests`. The only backend remains Service `kong` port `8000`. Keycloak stays off this Ingress

**Checkpoint**: US4 independent test passes. US1 and US2 still pass with two Kong pods. `http://localhost:8080/realms/bizfinder` is reached only by `kubectl port-forward svc/keycloak 8080:8080`

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Prove the contract on minikube and leave Compose as the single-copy path

- [ ] T023 Run `specs/007-gateway-pod-balancing/quickstart.md` from section Install through section 7 on minikube (`minikube start --cpus=4 --memory=6g`, addon `ingress`). Record the pod names observed for sections 1 through 6. Do not start LocalStack, do not add a file under `.github/workflows/`, and do not change `make deps/up`

**Checkpoint**: Quickstart sections 1–6 match the expected status codes. `make gateway/down` is still the Compose path and is not required to run two copies

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on T001–T003. Blocks every user story
- **US1 (Phase 3)**: Depends on Phase 2. No dependency on US2–US4
- **US2 (Phase 4)**: Depends on US1 templates (`business.yaml`, `review.yaml`) and on `infra/kong/kong.yml`
- **US3 (Phase 5)**: Depends on US1. Does not depend on US2 or US4
- **US4 (Phase 6)**: Depends on US1 (`kong.yaml`, `ingress.yaml`) and on Phase 2 Redis. Does not depend on US2 or US3
- **Polish (Phase 7)**: Depends on US1–US4

### User Story Dependencies

- **US1 (P1)**: First visitor increment. One Kong pod is enough
- **US2 (P1)**: Adds probes and the 5-second timeout on top of US1. Independently testable by scaling
- **US3 (P1)**: Independently testable by scaling business from 2 to 3 and back. No new route
- **US4 (P2)**: Independently testable at the Ingress once two Kong pods and Redis are up. Quota numbers stay the ones already in `kong.yml` (30 anonymous, 120 signed-in, 60-second window)

### Parallel Opportunities

- T002 and T003 can run with T001 (different files)
- T004, T005, T006, and T007 can run together
- T009 and T010 can run together. Start T011 only after T009 fails for the missing middleware, and T012 only after T010 fails the same way
- T013 and T014 can run together after the middleware tasks
- T017, T018, and T019 can run together
- T021 and T022 can run together

---

## Parallel Example: User Story 1

```text
# Tests together, then middleware together, then the two Deployments:
T009 business-bizfinder/cmd/api_test.go
T010 review-bizfinder/cmd/api_test.go
T011 business-bizfinder/cmd/api.go
T012 review-bizfinder/cmd/api.go
T013 infra/k8s/bizfinder/templates/business.yaml
T014 infra/k8s/bizfinder/templates/review.yaml
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 and Phase 2
2. Complete Phase 3 (US1)
3. Stop and run quickstart sections 1 and 2 with `replicaCount.kong` still 1

### Incremental Delivery

1. Setup + Foundational → Postgres, Redis, Keycloak, and migrations exist in the namespace
2. US1 → catalog and review calls spread across two pods (MVP)
3. US2 → a stopped pod drops out, and an empty capability returns 503 within 5 seconds
4. US3 → a third business pod joins and leaves without an edit to Kong
5. US4 → two Kong pods share one Redis quota
6. T023 runs the full quickstart

### Parallel Team Strategy

1. One person finishes Phase 1 and Phase 2
2. Then US1 is the critical path (`kong.yml` hosts and the two Deployments)
3. After US1, US2 (probes and timeouts) and US4 (second Kong pod and Ingress annotation) can proceed together if they avoid editing the same file at the same time. US2 owns `business.yaml`, `review.yaml`, and `kong.yml`. US4 owns `kong.yaml`, `ingress.yaml`, and `values.yaml` `replicaCount.kong`

---

## Notes

- Story 10 still owns GHCR-only pulls, failed-migration rollback, and moving Keycloak onto the app Postgres. This list does not add those
- Elasticsearch, Kafka, and Debezium stay out of the chart. Empty `ELASTICSEARCH_URL` is the existing Postgres fallback
- `sessionAffinity` stays `None`. Samples use one curl per call with `Connection: close`
- Commit after each phase. Do not commit `.env` or `infra/k8s/bizfinder/files/kong.yml`
