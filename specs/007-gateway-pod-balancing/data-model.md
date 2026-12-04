# Data Model: Balanced Calls Across Ready Copies

No application table changes. The model is the set of running copies the entry is allowed to call, and the operator record of which copy answered. The workloads themselves are the ones spec 008 already installs.

## Workload

A Deployment or StatefulSet the chart already owns.

| Field | Rule |
|---|---|
| Name | `business`, `review`, `kong`, `redis`, `db`, or `keycloak` |
| Kind | `business`, `review`, `kong`, and `keycloak` are Deployments. `db` and `redis` are StatefulSets. This feature does not change the kind |
| Replicas | Catalog, reviews, and the entry: 2 for the proof, from `replicaCount` in `values.yaml`. Redis, Postgres, and Keycloak: 1, still literal in their templates. The operator may scale the first three by hand. CPU autoscaling is not a field |
| Service name | The short name the process already dials: `business`, `review`, `kong`, `redis`, `db`, `keycloak` |
| Ports | Business `8080`, review `8081`, Kong proxy `8000`, Redis `6379`, Postgres `5432`, Keycloak `8080`. Kong status `8100` is not opened |

Relationships: a workload has many copies. It has one stable address. Keycloak uses the `keycloak` database on `db`. It does not have its own H2 volume.

## Copy

One pod of a workload.

| Field | Rule |
|---|---|
| Identity | Pod name. Logged for the operator. Absent from the visitor JSON and from response headers |
| Phase | `Pending`, `Running`, `Succeeded`, `Failed`, or `Unknown` |
| Ready | The ready condition is true only after the ready check succeeds |
| Ready check | Business and review: `GET /health` on the app port (`probe.readyPath`). Kong: TCP on port `8000`. Redis, Postgres, and Keycloak keep the probes spec 008 gave them and are not part of the share |

### Ready-set transitions

```text
Pending --probe passes--> Ready --probe fails or pod stops--> Not ready
Ready --replacement pod passes probe--> Ready (old and new may both be Ready)
Not ready --removed from the workload--> gone
```

Validation:

- A new visitor call is delivered only to a Ready copy (FR-005, FR-012).
- Exactly one Ready copy of the matching capability handles that call (FR-002). `retries: 0` is what makes "exactly one" hold when the first dial fails.
- While two or more copies are Ready, a sample that does not reuse one upstream connection hits more than one of them (FR-006, FR-011).
- Scaling from 2 to 1 leaves one Ready copy, and that copy receives the calls (FR-007). The next `make k8s/deploy` restores the value in `values.yaml`.
- Scaling a capability to 0 leaves the ready set empty. The next call is HTTP 504 within 5 seconds and is not answered by the other capability (FR-008).

## Stable address

A ClusterIP Service. `sessionAffinity` is unset (`None`).

| Field | Rule |
|---|---|
| Name | The workload's short name |
| Membership | Endpoints that are currently Ready. The entry does not store pod IPs |
| Change | A pod becomes Ready or leaves without a change to `kong.yml` routes (FR-004) |

The entry's upstream host is this name, never a pod IP.

## Cluster door

The minikube nginx Ingress in front of Service `kong` port `8000`. `minikube tunnel` publishes it on the workstation as `http://127.0.0.1`.

| Field | Rule |
|---|---|
| Published | Kong proxy only. Kong admin (`8001`) is bound to localhost inside the pod and has no Service port. Keycloak, business, and review are not on the Ingress |
| Share | `upstream-keepalive-requests: "1"`, so a new call can reach a different Ready Kong pod |
| Empty entry | No Ready Kong pod: the door answers HTTP 503 |

## Quota bucket

The counter already implemented in `infra/kong/kong.yml`. This feature does not add a key shape.

| Field | Rule |
|---|---|
| Store | Redis database 1, host `redis`, one StatefulSet |
| Anonymous key | `ratelimit:{service_id}:{address}:{window}:minute`, 30 per 60-second window. `service_id` is the Kong service for that capability |
| Signed-in key | `ratelimit:{service_id}:{Authorization}:{window}:minute`, 120 per 60-second window |
| Scope | Every Kong pod increments that same key (FR-013). A pod-local counter is invalid. Catalog and review stay different keys |

## Operator record

One log line per visitor call, not a column and not a response field.

| Field | Where |
|---|---|
| `method`, `path`, `status` | business and review `slog` line `request` |
| `pod` | Same line, from `POD_NAME`, when the chart set it. Omitted when the variable is empty |
| Kong pod | Access log, read with `kubectl logs --prefix` and label `app.kubernetes.io/name=kong` |

Validation: the HTTP body and status for an existing route stay what they were before the log line (FR-016). The `/health` body the current `cmd/api_test.go` asserts is part of that check.

## Explicitly not modeled

Postgres rows, the search index, the cache entries on Redis database 0, realm users, and the change-data path. Their replica counts stay 1 or absent (FR-018). The bootstrap Job, the migrate Job, and the checksum that rolls Kong when `kong.yml` changes stay as spec 008 defined them.
