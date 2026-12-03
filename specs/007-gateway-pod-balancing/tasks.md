---
description: "Task list for sharing each visit across ready copies on the existing local cluster"
---

# Tasks: Balanced Calls Across Ready Copies

**Input**: Design documents from `/specs/007-gateway-pod-balancing/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cluster-routing.md, quickstart.md

**Tests**: Extend the existing health tests in `business-bizfinder/cmd/api_test.go` and `review-bizfinder/cmd/api_test.go`, because plan.md names those files. Write the two assertions so they fail until the middleware tasks register the log. Do not add a minikube GitHub Actions job, a testcontainers cluster, or a LocalStack manifest. The cluster proof is `specs/007-gateway-pod-balancing/quickstart.md`.

**Organization**: Phases follow spec.md (US1→US4). Paths are relative to the repo root. The chart from spec 008 already exists. These tasks amend it. They do not create a second chart, a second `kong.yml`, or a second install command.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Path Conventions

- Chart: `infra/k8s/bizfinder/`
- Visitor routes: `infra/kong/kong.yml` (one file, also used by Compose)
- Go: `business-bizfinder/cmd/` and `review-bizfinder/cmd/`
- Install: existing `Makefile` targets `k8s/load`, `k8s/deploy`, `k8s/migrate-force`

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Replica and keepalive values on the chart that is already installed. No new workloads

- [ ] T001 Add to `infra/k8s/bizfinder/values.yaml` the keys `replicaCount.business: 2`, `replicaCount.review: 2`, `replicaCount.kong: 1`, and `share.upstreamKeepaliveRequests: "1"`. Leave `replicaCount.kong` at 1 until T014. Do not add replica keys for Postgres, Redis, or Keycloak. Do not put passwords in this file. Keep the existing keys (`workloads.apps`, `image`, `storageClass`, `ingress.className`, `search.enabled`, `localstack.enabled`, `jobs.failMigration`, `kong.configChecksum`, `probe.readyPath`, `images`, `secrets`)

**Checkpoint**: `values.yaml` still contains no password. `replicaCount.business` and `replicaCount.review` are 2. `replicaCount.kong` is 1

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Keep the spec 008 install path. No visitor routing and no second copy yet

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [ ] T002 In `Makefile`, leave `k8s/load`, `k8s/deploy`, and `k8s/migrate-force` as they are. Do not add `k8s/up` or `k8s/down`. Do not change the image tags `business:$(TAG)`, `review:$(TAG)`, and `migrate:$(TAG)`. Do not add a target that copies `infra/kong/kong.yml` into `infra/k8s/bizfinder/files/`

**Checkpoint**: `make -n k8s/deploy TAG=local` still loads `business:local`, `review:local`, and `migrate:local`. Compose targets are unchanged

---

## Phase 3: User Story 1 — Share a visit across the ready copies of the right capability (Priority: P1) 🎯 MVP

**Goal**: A catalog call is answered by one business pod and a review call by one review pod. With two ready pods of each, a sample that is not held on one connection hits both pods. The visitor body does not name the pod

**Independent Test**: Through the Ingress, 20 `GET /api/businesses?page=1&size=1` inside one anonymous quota window return HTTP 200, and the `request` logs for that path name both business pods. 20 `GET /api/businesses/{id}/reviews` inside the review bucket return HTTP 200 and name both review pods. No review log for that sample contains the catalog path. Probe lines on `/health` are not part of the sample. No response body contains a pod name (`specs/007-gateway-pod-balancing/quickstart.md` sections 1 and 2, with `replicaCount.kong` still 1)

### Tests for User Story 1

- [ ] T003 [P] [US1] Extend `business-bizfinder/cmd/api_test.go` so `GET /health` through `CreateApp` still returns the status and body that test already asserts (HTTP 200 and body `OK`). Also assert that a log buffer contains the message `request` and the path `/health`, that the response body does not contain that log line or a pod name, and that an empty `POD_NAME` omits the `pod` field. The new assertion must fail until T005 registers the middleware
- [ ] T004 [P] [US1] Extend `review-bizfinder/cmd/api_test.go` with the same `GET /health` rules as T003. The existing assertion is HTTP 200 and body `OK`. The new assertion must fail until T006 registers the middleware

### Implementation for User Story 1

- [ ] T005 [P] [US1] In `business-bizfinder/cmd/api.go`, register Fiber middleware as the first `app.Use` inside `CreateApp`, before CORS and routes. After `c.Next()`, log `slog.Info("request", "method", ..., "path", ..., "status", ...)`. Include `"pod", os.Getenv("POD_NAME")` only when `POD_NAME` is non-empty. Do not write the pod name, or any new field, to the response body or to a response header. Leave `HealthHandlerPath` as `/health`. Start this task only after T003 fails for the missing log
- [ ] T006 [P] [US1] Register the same middleware in `review-bizfinder/cmd/api.go` under the same rules as T005. Start only after T004 fails for the missing log
- [ ] T007 [P] [US1] In `infra/k8s/bizfinder/templates/business.yaml`, set `replicas` from `replicaCount.business` (2). Add env `POD_NAME` from the Downward API field `metadata.name`. Keep the image helper, `imagePullSecrets`, `HTTP_PORT=8080`, `DB_HOST_POSTGRES_WRITE=db`, `DB_HOST_POSTGRES_READ=db`, `REDIS_URL=redis://redis:6379/0`, `DATABASE_URL` from Secret `bizfinder-env`, the `search.enabled` branch of `ELASTICSEARCH_URL`, both probes on `probe.readyPath`, port 8080, Service name `business`, and the `workloads.apps` guard. Leave `sessionAffinity` unset. Do not add a pod IP list
- [ ] T008 [P] [US1] In `infra/k8s/bizfinder/templates/review.yaml`, apply the same rules as T007 for Service name `review`, `replicaCount.review` (2), `HTTP_PORT=8081`, and container and Service port `8081`
- [ ] T009 [P] [US1] In `infra/k8s/bizfinder/templates/kong.yaml`, set `replicas` from `replicaCount.kong` (still 1 in this story). Add env `KONG_NGINX_HTTP_UPSTREAM_KEEPALIVE_REQUESTS` from `share.upstreamKeepaliveRequests` (`"1"`). Keep `KONG_DATABASE=off`, `KONG_DECLARATIVE_CONFIG=/etc/kong/kong.yml`, `KONG_PROXY_LISTEN=0.0.0.0:8000`, `KONG_ADMIN_LISTEN=127.0.0.1:8001`, `KONG_UNTRUSTED_LUA_SANDBOX_REQUIRES=cjson.safe,resty.redis`, the checksum annotation, the ConfigMap `kong-declarative` mount, TCP readiness and liveness on port 8000, Service port 8000 only, and the `workloads.apps` guard. Do not set `KONG_STATUS_LISTEN`. Do not publish port 8100 or 8001

**Checkpoint**: US1 independent test passes with Kong at 1 replica. `go test ./cmd` passes in `business-bizfinder` and `review-bizfinder`. Quotas across two Kong pods are not required yet

---

## Phase 4: User Story 2 — Keep a copy that is not ready out of the visit (Priority: P1)

**Goal**: A pod that is not ready receives no new call. One remaining ready pod still answers. Zero ready pods for a capability return HTTP 503 within 5 seconds, and the other capability does not answer that call

**Independent Test**: Scale `deploy/business` to 1 and send 20 catalog reads: all HTTP 200 on the remaining pod. Scale `deploy/review` to 0, wait until `rollout status` finishes and `endpoints/review` has no addresses, then `GET /api/businesses/{id}/reviews`: HTTP 503 within 5 seconds and no business `request` log for that path (`quickstart.md` section 3)

### Implementation for User Story 2

- [ ] T010 [P] [US2] In `infra/kong/kong.yml`, on both services `business` and `review`, set `connect_timeout: 1000`, `read_timeout: 3000`, `write_timeout: 3000`, and `retries: 0`. Do not change hosts, ports, routes, plugins, or the Redis `INCR` block. `retries: 0` means one visitor call is one upstream attempt. Compose `make gateway/up` keeps using this same file
- [ ] T011 [P] [US2] In `infra/k8s/bizfinder/templates/business.yaml`, leave the readiness and liveness probes as `httpGet` on `probe.readyPath` (default `/health`) and port `http`. A pod that fails readiness, or is stopped, must leave the Service endpoints. Do not add a lab flag that forces `/health` to fail while the process stays up. Do not add `/ready`
- [ ] T012 [P] [US2] In `infra/k8s/bizfinder/templates/review.yaml`, leave the readiness and liveness probes as `httpGet` on `probe.readyPath` and the review port, with the same endpoint rule as T011

**Checkpoint**: US2 independent test passes. US1 samples still hit both pods when two are ready. Kong's probe stays TCP on port 8000

---

## Phase 5: User Story 3 — Add and remove a copy without editing the entry (Priority: P1)

**Goal**: Raising or lowering the business replica count changes membership of Service `business` without an edit to Kong routes. A visitor header that names a pod does not choose the pod

**Independent Test**: Scale `deploy/business` to 3, send 20 catalog reads inside one anonymous quota window, and see the new pod in the `request` logs for that path. Delete that pod and the next 20 reads have zero lines from its name. `infra/kong/kong.yml` has no new host and no pod IP (`quickstart.md` section 4)

### Implementation for User Story 3

- [ ] T013 [US3] In `infra/k8s/bizfinder/templates/business.yaml`, `infra/k8s/bizfinder/templates/review.yaml`, `infra/k8s/bizfinder/templates/kong.yaml`, and `infra/kong/kong.yml`, the copy count stays the integer `replicaCount` value and Service Endpoints. `sessionAffinity` stays unset (`None`). Delete any pod name list, pod IP, or Kong `targets` list if one appeared. Do not add a `pre-function` in `infra/kong/kong.yml` that reads a caller-supplied pod header. Changing `replicaCount.business` must not require an edit to the `kong.yml` routes. Do not change the replica numbers T001 and T014 own

**Checkpoint**: US3 independent test passes. The only `kong.yml` edits in this feature remain the T010 timeout fields

---

## Phase 6: User Story 4 — Share the front door across entry copies (Priority: P2)

**Goal**: Two Kong pods both serve calls from the Ingress. They share one anonymous quota in Redis. A Kong pod that is not ready receives no new door call. Realm admin and Kong admin stay off the door

**Independent Test**: After a fresh 60-second window, catalog reads through the Ingress, plus one review read, show both Kong pods in logs bounded with `--since-time`. The next anonymous catalog call is HTTP 429 when both pods served some of the first 30 catalog calls and neither served 30 alone. A curl from a pod inside the namespace, after that pod reaches Succeeded, with no `X-Forwarded-For`, still gets HTTP 200. One review create with Ada's token stores her `sub` (`quickstart.md` sections 5 and 6)

### Implementation for User Story 4

- [ ] T014 [P] [US4] In `infra/k8s/bizfinder/values.yaml` set `replicaCount.kong` to 2. Leave `replicaCount.business` and `replicaCount.review` at 2. Do not add replica keys for Postgres, Redis, or Keycloak
- [ ] T015 [P] [US4] In `infra/k8s/bizfinder/templates/ingress.yaml` set annotation `nginx.ingress.kubernetes.io/upstream-keepalive-requests` from `share.upstreamKeepaliveRequests` (`"1"`). The only backend remains Service `kong` port 8000. Keep `ingress.className` and the `workloads.apps` guard. Keycloak stays off this Ingress
- [ ] T016 [P] [US4] In `infra/k8s/bizfinder/templates/kong.yaml`, keep `replicas` bound to `replicaCount.kong`, `KONG_ADMIN_LISTEN` at `127.0.0.1:8001`, the Service publishing only port 8000, and TCP probes on port 8000. Do not set `KONG_STATUS_LISTEN`, `KONG_TRUSTED_IPS`, or a Service port for 8100. In `infra/kong/kong.yml`, leave both pods on `red:connect("redis", 6379)` and database 1. Do not set a `policy: local` counter

**Checkpoint**: US4 independent test passes. US1 and US2 still pass with two Kong pods. `http://localhost:8080/realms/bizfinder` is reached only by `kubectl port-forward -n bizfinder svc/keycloak 8080:8080`

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Prove the contract on minikube and leave Compose as the single-copy path

- [ ] T017 Run `specs/007-gateway-pod-balancing/quickstart.md` from Install through section 7. Use `make k8s/deploy TAG=local` and the floor `minikube start --cpus=4 --memory=8192` when the cluster is not already up. The door is `http://127.0.0.1` while `minikube tunnel` is running. Tear down with `kubectl delete namespace bizfinder`. Record the pod names observed for sections 1 through 6. Do not start LocalStack, do not add a file under `.github/workflows/`, and do not change `make deps/up`

**Checkpoint**: Quickstart sections 1–6 match the expected status codes. `make gateway/down` is still the Compose path and is not required to run two copies

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on T001. Blocks every user story
- **US1 (Phase 3)**: Depends on Phase 2. No dependency on US2–US4
- **US2 (Phase 4)**: Depends on US1 templates (`business.yaml`, `review.yaml`) and on `infra/kong/kong.yml`
- **US3 (Phase 5)**: Depends on US1. Does not depend on US2 or US4. Does not edit `replicaCount` numbers
- **US4 (Phase 6)**: Depends on US1 (`kong.yaml`) and on the existing Redis Service. Does not depend on US2 or US3. The author sample in the full quickstart expects T010 (`retries: 0`) to be present
- **Polish (Phase 7)**: Depends on US1–US4

### User Story Dependencies

- **US1 (P1)**: First visitor increment. One Kong pod is enough
- **US2 (P1)**: Adds the 5-second timeout on top of the probes spec 008 already installed. Independently testable by scaling
- **US3 (P1)**: Independently testable by scaling business from 2 to 3 and back. No new route
- **US4 (P2)**: Independently testable at the Ingress once two Kong pods and Redis are up. Quota numbers stay the ones already in `kong.yml` (30 anonymous, 120 signed-in, 60-second window)

### Parallel Opportunities

- T003 and T004 can run together. Start T005 only after T003 fails for the missing middleware, and T006 only after T004 fails the same way
- T005 and T006 can run together. T007 and T008 can run together. T009 can run with T007 and T008
- T010, T011, and T012 can run together
- T014, T015, and T016 can run together
- After US1, US2 (timeouts and probes) and US4 (second Kong pod and Ingress annotation) can proceed together. US2 owns `business.yaml`, `review.yaml`, and `kong.yml`. US4 owns `values.yaml` `replicaCount.kong`, `ingress.yaml`, and `kong.yaml`. US3 must not edit those replica numbers at the same time

---

## Parallel Example: User Story 1

```text
T003 business-bizfinder/cmd/api_test.go
T004 review-bizfinder/cmd/api_test.go
T005 business-bizfinder/cmd/api.go
T006 review-bizfinder/cmd/api.go
T007 infra/k8s/bizfinder/templates/business.yaml
T008 infra/k8s/bizfinder/templates/review.yaml
T009 infra/k8s/bizfinder/templates/kong.yaml
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 and Phase 2
2. Complete Phase 3 (US1)
3. Stop and run quickstart sections 1 and 2 with `replicaCount.kong` still 1

### Incremental Delivery

1. Setup + Foundational → the existing `make k8s/deploy` path stays, with replica values ready
2. US1 → catalog and review calls spread across two pods (MVP)
3. US2 → a stopped pod drops out, and an empty capability returns 503 within 5 seconds
4. US3 → a third business pod joins and leaves without an edit to Kong routes
5. US4 → two Kong pods share one Redis quota
6. T017 runs the full quickstart

### Parallel Team Strategy

1. One person finishes Phase 1 and Phase 2
2. Then US1 is the critical path (the two Deployments, the Kong keepalive env, and the request log)
3. After US1, US2 and US4 can proceed together on the file split above. US3 is the guard that no pod list was introduced

---

## Notes

- Spec 008 owns the chart, the hooks, Keycloak on Postgres, image tags, and `make k8s/deploy`. This list does not replace `postgres.yaml`, `redis.yaml`, `keycloak.yaml`, `secrets.yaml`, `bootstrap-job.yaml`, `migrate-job.yaml`, `elasticsearch.yaml`, `localstack.yaml`, `_helpers.tpl`, or `Chart.yaml`
- Elasticsearch and LocalStack stay at their current defaults (off). Empty `ELASTICSEARCH_URL` while `search.enabled` is false is the existing Postgres fallback
- `sessionAffinity` stays unset. Samples use one curl per call with `Connection: close`
- A `kubectl scale` during the proof lasts until the next `make k8s/deploy`, which restores `values.yaml`
- Commit after each phase. Do not commit `.env`
