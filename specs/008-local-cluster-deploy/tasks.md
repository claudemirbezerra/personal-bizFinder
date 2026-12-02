---
description: "Task list for the free local cluster deploy (story 10)"
---

# Tasks: Local Cluster Deploy

**Input**: Design documents from `/specs/008-local-cluster-deploy/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/cluster-deploy.md, quickstart.md

**Tests**: No new Go test package and no kind job. The unpaid proof is [quickstart.md](./quickstart.md) on the minikube already running. Do not run `minikube delete`. Do not start LocalStack. Do not log in to GHCR, ECR, or AWS.

**Organization**: Phases follow spec.md US1→US4. Paths are relative to the repo root. `Makefile` is edited in US1, then again in US2 and US3. Do not edit `infra/kong/kong.yml`, `infra/keycloak/bizfinder-realm.json`, `infra/docker-compose.yml`, the Go services, or `.github/workflows/`.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Create the chart skeleton and the non-secret defaults every template reads

- [X] T001 Create `infra/k8s/bizfinder/Chart.yaml` with `apiVersion: v2`, `name: bizfinder`, `type: application`, `version: 0.1.0`, `appVersion: "local"` (plan.md project structure)
- [X] T002 Create `infra/k8s/bizfinder/values.yaml` with empty secret fields and these defaults, and no password values: `workloads.apps: true`, `image.registry: ""`, `image.tag: local`, `image.pullPolicy: IfNotPresent`, `image.pullSecret: ""`, `storageClass: standard`, `ingress.className: nginx`, `search.enabled: false`, `localstack.enabled: false`, `jobs.failMigration: false`, `probe.readyPath: /health`, images `postgres:16.3`, `redis:7-alpine`, `kong:3.9.0`, `quay.io/keycloak/keycloak:26.8.2`, `docker.elastic.co/elasticsearch/elasticsearch:8.19.0` (data-model.md swappable settings; research R3, R6, R7)
- [X] T003 [P] Create `infra/k8s/bizfinder/templates/_helpers.tpl` defining the image reference: empty `image.registry` yields `<name>:<image.tag>`, otherwise `<image.registry>/<name>:<image.tag>`, for names `business`, `review`, and `migrate` (data-model.md revision identifier)

**Checkpoint**: Chart exists. `values.yaml` has empty passwords. Official image tags match Compose

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Secret and durable data workloads that the first Helm call installs before any hook or domain pod

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T004 [P] Create `infra/k8s/bizfinder/templates/secrets.yaml` rendering Secret `bizfinder-env` with keys `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `DATABASE_URL`, `KC_BOOTSTRAP_ADMIN_USERNAME`, `KC_BOOTSTRAP_ADMIN_PASSWORD`, and `KEYCLOAK_DB_PASSWORD`. `DATABASE_URL` must be `postgres://<user>:<pass>@db:5432/<POSTGRES_DB>?sslmode=disable`. Do not add `JWT_SECRET`. Leave the template empty of literal passwords (data-model.md Secret)
- [X] T005 [P] Create `infra/k8s/bizfinder/templates/postgres.yaml`: one-replica StatefulSet and Service, both named `db`, image `postgres:16.3`, port 5432, `volumeClaimTemplates` using `storageClass`, `pg_isready` probe. Env from Secret `bizfinder-env` (`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`). This template renders even when `workloads.apps` is false (research R1, R3)
- [X] T006 [P] Create `infra/k8s/bizfinder/templates/redis.yaml`: one-replica StatefulSet and Service, both named `redis`, image `redis:7-alpine`, port 6379, command `redis-server --appendonly yes`, PVC on `/data` using `storageClass`, `redis-cli ping` probe. Renders even when `workloads.apps` is false (research R3)

**Checkpoint**: `helm template` with `workloads.apps=false` shows Secret `bizfinder-env`, StatefulSet `db`, and StatefulSet `redis`, and no Deployment

---

## Phase 3: User Story 1 — Bring the lab up on an empty local cluster (Priority: P1) 🎯 MVP

**Goal**: One Make command installs data first, then bootstrap and migrations, then business, review, Kong, and Keycloak. A public read succeeds through the ingress. Identity stays at the existing issuer

**Independent Test**: With the three images already loaded in minikube, `make k8s/deploy TAG=local` on an empty namespace finishes, database `keycloak` exists, migrations including `000004` are applied, and `curl -fsS http://127.0.0.1/api/businesses` returns HTTP 200 while `minikube tunnel` is running. `http://localhost:8080/realms/bizfinder` answers via port-forward. No AWS call

### Implementation for User Story 1

- [X] T007 [US1] Create `infra/k8s/bizfinder/templates/bootstrap-job.yaml`, rendered only when `workloads.apps` is true. Job `bootstrap` uses image `postgres:16.3`, `backoffLimit: 1`, annotations `helm.sh/hook: pre-install,pre-upgrade`, `helm.sh/hook-weight: "-10"`, `helm.sh/hook-delete-policy: before-hook-creation,hook-succeeded`. Idempotent `psql` against Service `db`: create role `keycloak` and database `keycloak` only when missing (`WHERE NOT EXISTS`). A second run is success (research R5, data-model.md startup task)
- [X] T008 [US1] Create `infra/k8s/bizfinder/templates/migrate-job.yaml`, rendered only when `workloads.apps` is true. Job `migrate` uses the migrate image from `_helpers.tpl`, `backoffLimit: 1`, annotations `helm.sh/hook: pre-install,pre-upgrade`, `helm.sh/hook-weight: "-5"`, `helm.sh/hook-delete-policy: before-hook-creation,hook-succeeded`. Command is `migrate -path /migrations -database "$DATABASE_URL" up` with `DATABASE_URL` from Secret `bizfinder-env`. When `jobs.failMigration` is false, do not exit 1 on purpose (research R5)
- [X] T009 [P] [US1] Create `infra/k8s/bizfinder/templates/business.yaml`, rendered only when `workloads.apps` is true. Deployment and Service named `business`, port 8080, image from `_helpers.tpl`, `imagePullPolicy: IfNotPresent`. Env: `HTTP_PORT=8080`, `DB_HOST_POSTGRES_WRITE=db`, `DB_HOST_POSTGRES_READ=db`, `REDIS_URL=redis://redis:6379/0`, `DATABASE_URL` from Secret `bizfinder-env`, `ELASTICSEARCH_URL` empty while `search.enabled` is false. Readiness and liveness `httpGet` `probe.readyPath` (default `/health`). No migration init container and no `JWT_SECRET` (research R2, R8)
- [X] T010 [P] [US1] Create `infra/k8s/bizfinder/templates/review.yaml` with the same rules as business, Service name `review`, port 8081, `HTTP_PORT=8081` (research R2)
- [X] T011 [P] [US1] Create `infra/k8s/bizfinder/templates/keycloak.yaml`, rendered only when `workloads.apps` is true. Deployment and Service named `keycloak`, port 8080, image `quay.io/keycloak/keycloak:26.8.2`, command `start-dev --import-realm`. Env: `KC_HOSTNAME=http://localhost:8080`, `KC_HOSTNAME_STRICT=false`, `KC_HTTP_ENABLED=true`, `KC_HEALTH_ENABLED=true`, `KC_DB=postgres`, JDBC URL `jdbc:postgresql://db:5432/keycloak`, admin user and `KEYCLOAK_DB_PASSWORD` from Secret `bizfinder-env`. Mount ConfigMap `keycloak-realm` at `/opt/keycloak/data/import/bizfinder-realm.json`. A second start must succeed when realm `bizfinder` is already imported (ignore-existing, not overwrite). Readiness TCP 9000. No Ingress for this Service (research R4)
- [X] T012 [P] [US1] Create `infra/k8s/bizfinder/templates/kong.yaml`, rendered only when `workloads.apps` is true. Deployment and Service named `kong`, Service port 8000 only, image `kong:3.9.0`. Env: `KONG_DATABASE=off`, `KONG_DECLARATIVE_CONFIG=/etc/kong/kong.yml`, `KONG_PROXY_LISTEN=0.0.0.0:8000`, `KONG_ADMIN_LISTEN=127.0.0.1:8001`, `KONG_UNTRUSTED_LUA_SANDBOX_REQUIRES=cjson.safe,resty.redis`. Mount ConfigMap `kong-declarative` at `/etc/kong/kong.yml`. Readiness TCP 8000. Do not publish port 8001 (research R2, R8)
- [X] T013 [P] [US1] Create `infra/k8s/bizfinder/templates/ingress.yaml`, rendered only when `workloads.apps` is true. One Ingress, `ingress.className` default `nginx`, path `/` to Service `kong` port 8000. No rule for Keycloak, business, or review (contracts/cluster-deploy.md public door)
- [X] T014 [US1] In `Makefile`, keep `SHELL := /bin/bash` and add `k8s/deploy`. It must refuse to run when `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `KC_BOOTSTRAP_ADMIN_USERNAME`, or `KC_BOOTSTRAP_ADMIN_PASSWORD` is empty after loading the gitignored root `.env` with the existing CRLF-safe `LOAD_ENV` pattern. Then: create namespace `bizfinder` if missing; apply ConfigMap `kong-declarative` from `infra/kong/kong.yml` and ConfigMap `keycloak-realm` from `infra/keycloak/bizfinder-realm.json` (do not copy those files into the chart); run the `workloads.apps=false` upgrade with `--set-string` for the secret fields, and wait until StatefulSet `db` is ready (`--wait --timeout 15m`), only when `helm status bizfinder -n bizfinder` fails. An existing release skips that call so Helm does not delete the serving Deployments. Before the apps upgrade, `kubectl rollout status statefulset/db -n bizfinder --timeout=15m` waits until Postgres is Ready without rendering `workloads.apps=false`. Then upgrade with `workloads.apps=true`, the same `--set-string` secret fields, `image.tag=$(TAG)` (`TAG` defaults to `local`), and `kong.configChecksum` set to the sha256 of `infra/kong/kong.yml`. Postgres rejects an empty `POSTGRES_PASSWORD` on first initialization, so the data call must receive the secrets too. Do not call `docker login`, `aws`, or GHCR (contracts/cluster-deploy.md command)
- [X] T015 [US1] Run `helm template bizfinder infra/k8s/bizfinder --set workloads.apps=false` and confirm the output has StatefulSets `db` and `redis` and no Deployment or Job. Run it again with `--set workloads.apps=true` and confirm Jobs `bootstrap` and `migrate`, Deployments `business`, `review`, `kong`, and `keycloak`, and an Ingress to `kong:8000`. Fix the templates until both renders match (research R1)
- [ ] T016 [US1] On the already running minikube, build and `minikube image load` `business:local`, `review:local`, and `migrate:local` (the Make target that does this arrives in US3). Run `make k8s/deploy TAG=local`, then `minikube tunnel` and `curl -fsS http://127.0.0.1/api/businesses` (HTTP 200). Port-forward `svc/keycloak` `8080:8080` only if host port 8080 is free and confirm `http://localhost:8080/realms/bizfinder` answers. Do not enable search or LocalStack. Do not delete the cluster (quickstart.md sections 1 and 2)

**Checkpoint**: Namespace `bizfinder` serves `GET /api/businesses` through the ingress. Hooks ran before the Deployments. Issuer unchanged

---

## Phase 4: User Story 2 — Keep the previous revision when startup fails (Priority: P1)

**Goal**: A migrate hook that exits 1 fails the upgrade and leaves the serving tag in place. A dirty marker can be cleared with the migrate image without deleting the cluster

**Independent Test**: After US1 is serving `local`, `make k8s/deploy TAG=local JOBS_FAIL_MIGRATION=true` exits non-zero and business/review still run `local`. `GET /api/businesses` still returns HTTP 200. A following deploy without the flag succeeds

### Implementation for User Story 2

- [ ] T017 [US2] In `infra/k8s/bizfinder/templates/migrate-job.yaml`, when `jobs.failMigration` is true, run `exit 1` instead of `migrate up`. Default remains false. Keep `backoffLimit: 1` and the hook annotations from T008 (research R5, contracts/cluster-deploy.md order)
- [ ] T018 [US2] In `Makefile`, pass `--set jobs.failMigration=true` on the apps Helm call only when `JOBS_FAIL_MIGRATION=true`. Add `k8s/migrate-force`, requiring `VERSION` and using `TAG` (default `local`): one `kubectl run` in namespace `bizfinder` with the migrate image, `restart=Never`, env from Secret `bizfinder-env`, command `migrate -path /migrations -database "$DATABASE_URL" force $(VERSION)`. The target only updates `schema_migrations`. It must not drop a database and must not delete the namespace (data-model.md dirty marker, root README force rule)
- [ ] T019 [US2] With US1 still serving, run `make k8s/deploy TAG=local JOBS_FAIL_MIGRATION=true` and confirm a non-zero exit, a failed Job `migrate`, and Deployments `business` and `review` still on `local`. `curl -fsS http://127.0.0.1/api/businesses` still returns HTTP 200. Then `make k8s/deploy TAG=local` without the flag and confirm it succeeds (quickstart.md section 4). Do not run `minikube delete`

**Checkpoint**: A bad migration does not roll the serving tag. The force target exists for a dirty database

---

## Phase 5: User Story 3 — Deploy one revision with no registry login (Priority: P1)

**Goal**: `make k8s/deploy TAG=<revision>` builds and loads business, review, and migrate for that one tag when `image.registry` is empty, and does not contact a registry

**Independent Test**: `make k8s/deploy TAG=local` with empty `image.registry` runs `minikube image load` for the three tags and finishes the US1 proof without `docker login` or a pull secret. Setting `image.registry` skips the load

### Implementation for User Story 3

- [ ] T020 [US3] In `Makefile`, add `k8s/load` depending on `docker/build-business`, `docker/build-review`, and `docker/build-migrate` for `TAG` (default `local`, same value as `IMAGE_TAG` for those builds). It runs `minikube image load` for `business:$(TAG)`, `review:$(TAG)`, and `migrate:$(TAG)`. `k8s/deploy` depends on `k8s/load` only when `image.registry` is empty. Never run `docker login`, `aws`, or a push to `ghcr.io` (research R6, contracts/cluster-deploy.md revision)
- [ ] T021 [P] [US3] In `infra/k8s/bizfinder/templates/business.yaml`, `infra/k8s/bizfinder/templates/review.yaml`, and `infra/k8s/bizfinder/templates/migrate-job.yaml`, render `imagePullSecrets` only when `image.pullSecret` is non-empty. `image.pullPolicy` stays `IfNotPresent`. Empty `image.pullSecret` in `values.yaml` must not create a pull secret (data-model.md pull rule)
- [ ] T022 [US3] Run `make k8s/deploy TAG=local` and confirm the log shows `minikube image load` for all three tags and no registry login. `curl -fsS http://127.0.0.1/api/businesses` still returns HTTP 200 (quickstart.md section 1)

**Checkpoint**: One tag is loaded locally. The deploy command does not need a registry

---

## Phase 6: User Story 4 — Operate the cluster from the runbook (Priority: P2)

**Goal**: The runbook covers start, an already running cluster, upgrade, the entry address, hook logs, dirty recovery, fast-path boundaries, and teardown. Search and LocalStack exist as values and stay off

**Independent Test**: Each runbook topic is present. `helm template` with defaults has no Elasticsearch and no LocalStack. Turning each flag on renders that workload only. Namespace delete is documented; `minikube delete` is documented as optional and is not required

### Implementation for User Story 4

- [ ] T023 [P] [US4] Create `infra/k8s/bizfinder/templates/elasticsearch.yaml`, rendered only when `search.enabled` is true (including during the data Helm call). One-replica StatefulSet and Service named `elasticsearch`, image `docker.elastic.co/elasticsearch/elasticsearch:8.19.0`, `discovery.type=single-node`, `xpack.security.enabled=false`, `ES_JAVA_OPTS=-Xms512m -Xmx512m`, PVC using `storageClass`. When the flag is true, business `ELASTICSEARCH_URL` is `http://elasticsearch:9200`; when false the URL stays empty (research R3)
- [ ] T024 [P] [US4] Create `infra/k8s/bizfinder/templates/localstack.yaml`, rendered only when `localstack.enabled` is true. Image `localstack/localstack` with no license key and no `LOCALSTACK_AUTH_TOKEN`. One Service in namespace `bizfinder`. Default `localstack.enabled: false` omits the template (research R7, spec FR-021)
- [ ] T025 [US4] Write `infra/k8s/README.md` with: keep an already running minikube; fresh start only via `minikube start --cpus=4 --memory=8192`; `minikube addons enable ingress`; `make k8s/deploy TAG=<revision>`; `minikube tunnel` and `GET /api/businesses`; port-forward for `http://localhost:8080/realms/bizfinder` and the warning that host port 8080 must be free; `kubectl logs -n bizfinder job/bootstrap` and `job/migrate`; `make k8s/migrate-force VERSION=<n> TAG=<revision>` then deploy again; Compose stays the daily path; Kafka and Debezium stay on the Compose `cdc` profile; search and LocalStack default off; a later cloud only changes `image.registry`, `image.tag`, `ingress.className`, and `storageClass` and is not delivered here; teardown is `kubectl delete namespace bizfinder` or, separately, `minikube delete`. State that metrics-server and a remote kind dry-run are not required (spec FR-017, FR-018, FR-020)
- [ ] T026 [US4] Run `helm template` with the default values and confirm no `elasticsearch` and no `localstack` objects. Repeat with `--set search.enabled=true` and with `--set localstack.enabled=true` and confirm each flag renders only its own workload. Leave both flags false afterward (contracts/cluster-deploy.md flags)

**Checkpoint**: Runbook matches the contract. Optional workloads stay off in the default render

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Check the chart against the contract and finish the unpaid proof without deleting minikube

- [ ] T027 [P] Re-read `infra/k8s/bizfinder/templates/*.yaml`, `infra/k8s/bizfinder/values.yaml`, and the `k8s/*` targets in `Makefile` against [contracts/cluster-deploy.md](./contracts/cluster-deploy.md): two Helm calls, hook weights `-10` then `-5`, one tag, ingress only to Kong, issuer unchanged, LocalStack default off, no `JWT_SECRET`
- [ ] T028 Run the remaining [quickstart.md](./quickstart.md) checks still outstanding: section 3 (second `make k8s/deploy TAG=local` succeeds with database `keycloak` already present) and section 7 using only `kubectl delete namespace bizfinder`. Do not run `minikube delete`. Do not set `localstack.enabled` or `search.enabled`
- [ ] T029 [P] Confirm `infra/k8s/bizfinder/values.yaml` and `git status` contain no value from `.env` and no AWS credential. Do not edit `.github/workflows/`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies
- **Foundational (Phase 2)**: Depends on Setup. Blocks all user stories
- **US1 (Phase 3)**: Depends on Foundational. MVP
- **US2 (Phase 4)**: Depends on US1 (the drill needs a serving tag)
- **US3 (Phase 5)**: Depends on US1 Makefile target. Can follow US2 or start after US1
- **US4 (Phase 6)**: Depends on Foundational values. README should be written after the Make targets exist (after US3)
- **Polish (Phase 7)**: Depends on US1–US4

### User Story Dependencies

- **US1 (P1)**: After Foundational. No dependency on US2–US4
- **US2 (P1)**: After US1 is serving. Does not require US3’s `k8s/load` if the images were loaded by hand in T016
- **US3 (P1)**: After the US1 `k8s/deploy` target exists. Independently testable by watching the load step and the public read
- **US4 (P2)**: Templates are independent of the live cluster. The runbook describes the commands from US1–US3

### Parallel Opportunities

- T003 alongside T001–T002 after the chart directory exists
- T004, T005, and T006 touch different files
- T009, T010, T011, T012, and T013 touch different files and can follow T007–T008
- T023 and T024 touch different files
- T027 and T029 touch reviews, not the same edit

---

## Parallel Example: User Story 1

```text
# After bootstrap and migrate Jobs exist:
T009 business.yaml
T010 review.yaml
T011 keycloak.yaml
T012 kong.yaml
T013 ingress.yaml
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 and Phase 2
2. Phase 3 through T016
3. Stop. Public read through the ingress is the MVP

### Incremental Delivery

1. Setup + Foundational → data renders with apps off
2. US1 → first install and `GET /api/businesses`
3. US2 → failed migration keeps `local`
4. US3 → one command loads the three images
5. US4 → runbook and the two default-off flags
6. Polish → second deploy and namespace teardown only

### Parallel Team Strategy

After Foundational: one person can write the US1 Deployments (T009–T013) while another writes the US4 optional templates (T023–T024). US2 and the live proofs stay sequential on the one minikube.

---

## Notes

- [P] tasks are different files with no ordering dependency
- Do not commit `.env` or put its values in `values.yaml`
- The supported first install is `make k8s/deploy`, not a single Helm call that enables apps before Postgres exists
- Stop after T016 to validate the MVP before the failure drill
