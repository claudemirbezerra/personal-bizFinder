# Implementation Plan: Local Cluster Deploy

**Branch**: `008-local-cluster-deploy` | **Date**: 2026-11-26 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/008-local-cluster-deploy/spec.md`

## Summary

Install the lab on the developer’s existing minikube with one chart and one Make command. That command waits until Postgres is ready, then runs the identity-database task and the shared migrations as Helm hooks, and only then rolls business, review, Kong, and Keycloak. Business, review, and migrate share one tag, loaded into the cluster with `minikube image load` so the proof needs no registry login and no paid account. Kong and the Keycloak realm stay the files the lab already uses. The issuer stays `http://localhost:8080/realms/bizfinder`. Elasticsearch and LocalStack render only when their values are turned on; both default off. Kafka and Debezium stay on the Compose `cdc` profile.

## Technical Context

**Language/Version**: Helm 3 chart (YAML). No new Go module. Existing images: business and review from their Dockerfiles, migrate from `infra/migrate/Dockerfile` (`migrate/migrate:v4.20.1`). Official images pinned to what Compose already runs: `postgres:16.3`, `redis:7-alpine`, `kong:3.9.0`, `quay.io/keycloak/keycloak:26.8.2`, and `docker.elastic.co/elasticsearch/elasticsearch:8.19.0` only when search is enabled.

**Primary Dependencies**: Docker (the images the Makefile already builds), minikube, kubectl, Helm 3, the minikube ingress addon (nginx). Passwords come from the gitignored `.env` at deploy time. LocalStack Community is not installed unless a later proof step needs a cloud API.

**Storage**: One Postgres StatefulSet with a PVC holds the application database and the `keycloak` database. Redis keeps `/data` on a PVC. Search, when enabled, is a single-node Elasticsearch StatefulSet with a PVC. Storage class and ingress class are values (`standard` and `nginx` on this minikube).

**Testing**: No new Go test package and no kind job in CI. The proof is [quickstart.md](./quickstart.md) on the local cluster: public `GET /api/businesses` through the ingress, a second deploy that stays green, a migration drill that fails closed, and teardown that creates no cloud bill. Story 12 is not required; probes use `/health`.

**Target Platform**: The developer machine. minikube is already running. Fresh-start floor, when a new cluster is created: 4 CPU and 6–8 GB RAM. Compose remains the daily path.

**Project Type**: Local delivery / DevOps. Adds `infra/k8s/` and Make targets. Does not change domain handlers, Kong route behavior, the realm file’s keys, or the CI workflows.

**Performance Goals**: Lab scale. A first install finishes within the Helm wait (15 minutes) on a machine that meets the floor. No request-rate target.

**Constraints**: No AWS account, no ECR, no EKS, no Terraform, no committed secret, no `JWT_SECRET` on domain pods, no migration init container, no change to the trusted issuer. LocalStack stays off. The required image path is `minikube image load`. A GHCR pull is optional and only when it is free.

**Scale/Scope**: One namespace (`bizfinder`), one chart, two Helm steps inside one Make target, six default workloads (Postgres, Redis, business, review, Kong, Keycloak) plus two hook Jobs. Search and LocalStack are values, default false.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Proof is the running minikube. No paid cluster. LocalStack is off unless a cloud API is actually required, and then only the free Community build |
| II Architecture boundaries | PASS | No new Go service. Kong stays the only public door. Keycloak stays identity. Postgres stays the source of truth. Kafka/Debezium stay on Compose |
| III Trust edge / writes | PASS | The chart mounts the existing `infra/kong/kong.yml`. Domain pods get no signing secret. Issuer and realm public key stay the ones spec 005 already trusts |
| IV Match existing service patterns | PASS | No handler, repository, or migration SQL change. Probes hit the existing `/health` paths |
| V Tests and incremental delivery | PASS | CI from spec 006 is unchanged. This feature is the next deploy step (Compose → GHCR or local load → minikube). Observability stack stays out |
| Stories / Spec Kit | PASS | Spec 008 refines story 10. Research R1 records why one Make command wraps two Helm calls; the spec outcomes stay intact |

**Post–Phase 1 re-check**: PASS. The contract keeps one revision tag, hook order, the unchanged issuer, and LocalStack default off. The quickstart never calls AWS, never starts LocalStack, and never requires a registry login. Complexity Tracking is empty.

## Project Structure

### Documentation (this feature)

```text
specs/008-local-cluster-deploy/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── cluster-deploy.md    # command, tag, hooks, entry, stand-in
└── tasks.md                 # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/k8s/README.md                          # runbook: start, addons, deploy, tunnel, logs, dirty recovery, parity, teardown
infra/k8s/bizfinder/
├── Chart.yaml
├── values.yaml                              # non-secret defaults; passwords empty
├── templates/
│   ├── postgres.yaml                        # StatefulSet + Service + PVC
│   ├── redis.yaml
│   ├── elasticsearch.yaml                   # rendered only when search.enabled
│   ├── secrets.yaml                         # DATABASE_URL, Keycloak admin, Keycloak DB user
│   ├── bootstrap-job.yaml                   # hook weight -10
│   ├── migrate-job.yaml                     # hook weight -5
│   ├── business.yaml
│   ├── review.yaml
│   ├── keycloak.yaml
│   ├── kong.yaml
│   ├── ingress.yaml                         # Kong proxy only
│   └── localstack.yaml                      # rendered only when localstack.enabled
Makefile                                     # k8s/load, k8s/deploy, k8s/migrate-force
```

ConfigMaps for `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` are applied by the Makefile from those source files. They are not copied into the chart.

**Structure Decision**: One chart under `infra/k8s/bizfinder` (research R1, R2). Service DNS names match the Compose names Kong already calls (`db` is the exception: the Service is `db` so `DB_HOST_POSTGRES_WRITE=db`, and Kong’s hosts `business`, `review`, and `redis` stay literal). The daily Compose files are not rewritten.

## Complexity Tracking

None. The two Helm calls inside `make k8s/deploy` are a Helm hook-ordering constraint (research R1), not a break of a constitution gate.
