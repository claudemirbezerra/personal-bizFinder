# Implementation Plan: Balanced Calls Across Ready Copies

**Branch**: `007-gateway-pod-balancing` | **Date**: 2026-11-19 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/007-gateway-pod-balancing/spec.md`

## Summary

Visitors on the minikube study cluster reach the catalog and the reviews through the existing Kong declarative config. Each capability is a Kubernetes Service, so a new connection lands on one Ready pod and a pod that is not Ready is simply not in Endpoints. The proof runs two business pods, two review pods, and two Kong pods behind the minikube nginx Ingress. Quota stays one Redis counter shared by both Kong pods. No cloud load balancer and no LocalStack. Application routes, sign-in, and author stamping do not change.

## Technical Context

**Language/Version**: Go services stay on the version already in `business-bizfinder/go.mod` and `review-bizfinder/go.mod`. The only Go change is a request log middleware. Cluster packaging is Helm 3 YAML, not a new Go module.

**Primary Dependencies**: Existing images: `kong:3.9.0`, `quay.io/keycloak/keycloak:26.8.2`, `postgres:16.3`, `redis:7-alpine`, `migrate/migrate:v4.20.1` via `infra/migrate/Dockerfile`. Minikube Ingress addon (nginx). Local images `business-bizfinder:local`, `review-bizfinder:local`, `bizfinder-migrate:local`.

**Storage**: One Postgres pod (`db`) with the existing migrations and seed. One Redis pod: quota on database 1, optional cache on database 0. Keycloak keeps its dev H2 on a PVC, same as Compose. No Elasticsearch in this chart. No new tables.

**Testing**: One unit test per service that the request log does not change the response body. The share, the empty ready set, and the shared quota are the minikube steps in [quickstart.md](./quickstart.md). No new GitHub Actions job and no cloud cluster in CI.

**Target Platform**: minikube on the developer machine (`minikube start --cpus=4 --memory=6g`), namespace `bizfinder`. Compose profile `gateway` stays the single-copy fast path.

**Project Type**: Helm chart plus a log line in the two existing Fiber processes. Kong config gains timeouts and `retries: 0`. No new service.

**Performance Goals**: Lab samples, not a throughput target. A capability with no Ready pod returns HTTP 503 within 5 seconds. The 31st anonymous call in a 60-second window is HTTP 429. Samples of 20, 40, and 50 calls are enough to see more than one Ready pod.

**Constraints**: Public GETs stay public. Review create still requires the realm token and still stores `sub`. Kong admin and Keycloak are not on the Ingress. Issuer remains `http://localhost:8080/realms/bizfinder` via port-forward. `kong.yml` is not given a list of pod IPs. No paid account, no LocalStack, no autoscaler. Elasticsearch, Kafka, and Debezium stay off this cluster.

**Scale/Scope**: Three Deployments at 2 replicas (business, review, kong) and three at 1 (db, redis, keycloak). One Ingress. One migrate Job. Make targets `k8s/load`, `k8s/up`, and `k8s/down`.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Minikube, public images, `minikube image load`. No EKS, no Terraform, no LocalStack. Story 10's cloud note stays a note |
| II Architecture boundaries | PASS | Edge remains Kong OSS. No Go gateway and no second balancer that tracks pod IPs. Business and review stay the only Go services. Keycloak remains the only issuer |
| III Trust edge / writes | PASS | Routes, JWT, `X-User-Id`, and quotas are untouched. `retries: 0` avoids a second upstream attempt on a review create. Direct calls that skip Kong stay story 13 |
| IV Match existing service patterns | PASS | The log is Fiber middleware in the existing `cmd/api.go` of each service, `log/slog`, no new layout. Health stays `GET /health`. SQL and migrations are the ones already in `infra/migrate` |
| V Tests and incremental delivery | PASS | Middleware behavior is a unit test. Cluster behavior is the local quickstart, the same split used for the gateway proof. CI does not gain a minikube job |
| Read paths stay public | PASS | The Ingress does not add auth. A catalog read with no token still returns 200 |
| One review per author | PASS | The 409 on a second review for the same subject and business is unchanged. The check only proves the subject still lands while two review pods are Ready |
| Stories 10 and 14 | PASS with a bounded overlap | There is no chart in the repo, so this feature installs the smallest stack the spec can be run on. GHCR-only deploys, migration-failure rollback, and moving Keycloak onto the app Postgres stay story 10. See Complexity Tracking |

**Post–Phase 1 re-check**: PASS. [contracts/cluster-routing.md](./contracts/cluster-routing.md) keeps the visitor paths from spec 005 and adds only Service membership, HTTP 503, and the operator log. [data-model.md](./data-model.md) adds no table. The chart overlap is the one justified exception below.

## Project Structure

### Documentation (this feature)

```text
specs/007-gateway-pod-balancing/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── cluster-routing.md
└── tasks.md                 # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/k8s/bizfinder/
├── Chart.yaml
├── values.yaml                        # replica counts, image names, probe paths
├── templates/
│   ├── db.yaml                        # 1 replica, Service name db
│   ├── redis.yaml                     # 1 replica, Service name redis
│   ├── keycloak.yaml                  # 1 replica, PVC, realm mount, not on Ingress
│   ├── migrate-job.yaml               # helm hook, existing migrate image
│   ├── business.yaml                  # 2 replicas, /health, POD_NAME
│   ├── review.yaml                    # 2 replicas, /health, POD_NAME
│   ├── kong.yaml                      # 2 replicas, status on 8100, proxy Service :8000
│   └── ingress.yaml                   # nginx, keepalive-requests 1, proxy only
└── files/                             # gitignored; make k8s/up copies infra/kong and infra/keycloak here

infra/kong/kong.yml                    # connect/read/write timeouts and retries: 0 on both services

Makefile                               # k8s/load, k8s/up, k8s/down

business-bizfinder/cmd/api.go          # request log middleware
business-bizfinder/cmd/api_test.go
review-bizfinder/cmd/api.go
review-bizfinder/cmd/api_test.go
```

**Structure Decision**: The chart lives under `infra/k8s/` next to Compose, which stays the fast path. Service names match the hostnames `kong.yml` and the Go processes already use (`business`, `review`, `redis`, `db`), so the declarative file is copied into the chart at install time instead of forked. Go changes are limited to the log the operator uses to see the pod name. Story 13 and story 12 (`/ready`, metrics) are not pulled into this chart.

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Story 10 owns "bring the cluster up", including database bootstrap and image delivery. This chart still installs Postgres, Redis, Keycloak, and a migrate Job. | The repo has no chart, and the spec cannot be shown without those processes. The acceptance of this feature is the ready-copy contract only. | Waiting for story 10 leaves the spec with no artifact to set replica counts on. Folding story 10's GHCR pipeline, failed-migration rollback, and Keycloak-on-Postgres into this feature would implement a different story. |
