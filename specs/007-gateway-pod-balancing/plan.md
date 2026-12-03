# Implementation Plan: Balanced Calls Across Ready Copies

**Branch**: `007-gateway-pod-balancing` | **Date**: 2026-12-03 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/007-gateway-pod-balancing/spec.md`

## Summary

Visitors on the minikube lab already reach the catalog and the reviews through Kong, the Ingress, and one Service per capability. This feature turns the proof counts up: two business pods, two review pods, and two Kong pods. kube-proxy keeps sending each new connection to one Ready pod of that Service. Kong stays aimed at the hostnames `business` and `review`. A pod that is not Ready is already left out of Endpoints. The new work is the share itself: replica values, one request per upstream connection, `retries: 0` and short timeouts on the two Kong services, and an operator log that names the pod without putting that name in the visitor response. Quota stays the Redis counter both Kong pods already share. No new chart, no second gateway, no cloud balancer, and no LocalStack.

## Technical Context

**Language/Version**: Go 1.26.3, the version already in `business-bizfinder/go.mod` and `review-bizfinder/go.mod`. The only Go change is Fiber middleware in the existing `CreateApp` of each service. Cluster packaging stays Helm 3 YAML.

**Primary Dependencies**: The chart and Make targets from spec 008. Images already pinned there: `kong:3.9.0`, `quay.io/keycloak/keycloak:26.8.2`, `postgres:16.3`, `redis:7-alpine`, and the local tags `business:<tag>`, `review:<tag>`, `migrate:<tag>`. Minikube Ingress addon (nginx).

**Storage**: Unchanged. One Postgres StatefulSet (`db`) holds the application database and the `keycloak` database. One Redis StatefulSet: quota on database 1, optional cache on database 0. No new table. Elasticsearch and LocalStack stay off unless their existing values are turned on, which this feature does not do.

**Testing**: Extend `business-bizfinder/cmd/api_test.go` and `review-bizfinder/cmd/api_test.go` so the request log does not change the response those tests already expect. The share, the empty ready set, and the shared quota are the minikube steps in [quickstart.md](./quickstart.md). No new GitHub Actions job and no cloud cluster in CI.

**Target Platform**: The developer machine. minikube may already be running. A fresh cluster uses the floor in `infra/k8s/README.md`: `minikube start --cpus=4 --memory=8192`. Namespace `bizfinder`. Compose profile `gateway` stays the single-copy fast path.

**Project Type**: A small amendment to the existing chart, plus a log line in the two Fiber apps. `infra/kong/kong.yml` gains timeouts and `retries: 0` on the `business` and `review` services. No new service and no new Make target.

**Performance Goals**: Lab samples, not a throughput target. A capability with no Ready pod returns HTTP 503 within 5 seconds. The 31st anonymous call in a 60-second window, on that capability's existing bucket, is HTTP 429. A sample of 20 calls stays inside the anonymous quota of 30 and is enough to see more than one Ready pod.

**Constraints**: Public GETs stay public. Review create still requires the realm token and still stores `sub`. Kong admin and Keycloak stay off the Ingress. Issuer remains `http://localhost:8080/realms/bizfinder` via port-forward. `kong.yml` is not given a list of pod IPs. Kong's ready check stays the chart's TCP probe on port 8000; this feature does not open port 8100. No paid account, no LocalStack, no autoscaler. Postgres, Redis, and Keycloak stay at one copy. Search and the change-data path stay as spec 008 left them.

**Scale/Scope**: Three existing Deployments move from 1 replica to 2 for the proof (`business`, `review`, `kong`). `db`, `redis`, and `keycloak` stay at 1. Install and teardown stay `make k8s/deploy` and `kubectl delete namespace bizfinder`.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Proof stays on the running minikube. No EKS, no Terraform, no cloud load balancer, no LocalStack. The 008 runbook is the install path |
| II Architecture boundaries | PASS | Edge remains Kong OSS. No Go gateway and no second balancer that tracks pod IPs. Business and review stay the only Go services. Keycloak remains the only issuer |
| III Trust edge / writes | PASS | Routes, JWT, `X-User-Id`, and the Redis quota block are untouched. `retries: 0` keeps a review create to one upstream attempt. Public GETs stay public |
| IV Match existing service patterns | PASS | The log is Fiber middleware in the existing `CreateApp`, `log/slog`, no new layout. Health stays `GET /health`. The chart's probes, hooks, and image helper stay |
| V Tests and incremental delivery | PASS | Middleware behavior extends the unit tests already in `cmd/api_test.go`. Cluster behavior is the local quickstart. CI does not gain a minikube job. Deploy stays Compose, then the image pipeline, then this minikube chart |

**Post–Phase 1 re-check**: PASS. [contracts/cluster-routing.md](./contracts/cluster-routing.md) keeps the visitor paths from spec 005 and adds only Service membership, HTTP 503, and the operator log. [data-model.md](./data-model.md) adds no table. The chart from spec 008 is amended in place. Complexity Tracking is empty: the earlier exception that this feature had to install Postgres, Redis, and Keycloak no longer applies.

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
infra/k8s/bizfinder/values.yaml                 # replicaCount.business/review/kong = 2; ingress keepalive
infra/k8s/bizfinder/templates/business.yaml     # replicas from values; POD_NAME downward API
infra/k8s/bizfinder/templates/review.yaml       # same for review
infra/k8s/bizfinder/templates/kong.yaml         # replicas from values; upstream keepalive env
infra/k8s/bizfinder/templates/ingress.yaml      # upstream-keepalive-requests: "1"
infra/kong/kong.yml                             # connect/read/write timeouts and retries: 0

business-bizfinder/cmd/api.go                   # request log middleware in CreateApp
business-bizfinder/cmd/api_test.go              # body unchanged; log line present
review-bizfinder/cmd/api.go
review-bizfinder/cmd/api_test.go
```

Files this feature does not replace: `postgres.yaml`, `redis.yaml`, `keycloak.yaml`, `secrets.yaml`, `bootstrap-job.yaml`, `migrate-job.yaml`, `elasticsearch.yaml`, `localstack.yaml`, `_helpers.tpl`, `Chart.yaml`, and the `k8s/load`, `k8s/deploy`, and `k8s/migrate-force` targets. ConfigMaps `kong-declarative` and `keycloak-realm` stay applied by `make k8s/deploy` from `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json`.

**Structure Decision**: Spec 008 already installed the study cluster. This feature only changes how many Ready copies of business, review, and Kong receive a new connection, and how an operator sees which copy answered. Service names stay `business`, `review`, `kong`, `redis`, and `db`, so the declarative file is not forked and is not given pod IPs. `tasks.md` from the first plan still describes creating that chart; `/speckit-tasks` has to replace that list before implementation.

## Complexity Tracking

None. Sharing a Service across Ready pods is the cluster behavior spec 008 already runs at one replica. Raising three replica counts and logging the pod does not add a component or a second install path.
