# Data Model: Balanced Calls Across Ready Copies

No application table changes. The model is the set of running copies the entry is allowed to call, and the operator record of which copy answered.

## Workload

A Deployment the chart owns.

| Field | Rule |
|---|---|
| Name | `business`, `review`, `kong`, `redis`, `db`, or `keycloak` |
| Replicas | Catalog, reviews, and the entry: 2 for the proof. Redis, Postgres, and Keycloak: 1. The operator may change the first three by hand. CPU autoscaling is not a field |
| Service name | Same short name the process already dials: `business`, `review`, `redis`, `db`, `keycloak` |
| Ports | Business `8080`, review `8081`, Kong proxy `8000`, Kong status `8100` (not on the Ingress), Redis `6379`, Postgres `5432`, Keycloak `8080` |

Relationships: a workload has many copies. It has one stable address.

## Copy

One pod of a workload.

| Field | Rule |
|---|---|
| Identity | Pod name. Logged for the operator. Absent from the visitor JSON |
| Phase | `Pending`, `Running`, `Succeeded`, `Failed`, or `Unknown` |
| Ready | The ready condition is true only after the ready check succeeds |
| Ready check | Business and review: `GET /health` on the app port. Kong: `GET /status/ready` on `8100`. Redis, Postgres, and Keycloak have their own checks and are not part of the share |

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
- Scaling from 2 to 1 leaves one Ready copy, and that copy receives the calls (FR-007).
- Scaling a capability to 0 leaves the ready set empty. The next call is HTTP 503 within 5 seconds and is not answered by the other capability (FR-008).

## Stable address

A ClusterIP Service. `sessionAffinity` is `None`.

| Field | Rule |
|---|---|
| Name | The workload's short name |
| Membership | Endpoints that are currently Ready. The entry does not store pod IPs |
| Change | A pod becomes Ready or leaves without a change to `kong.yml` routes (FR-004) |

The entry's upstream host is this name, never a pod IP.

## Cluster door

The minikube nginx Ingress in front of Service `kong` port `8000`.

| Field | Rule |
|---|---|
| Published | Kong proxy only. Kong admin (`8001`) and Kong status (`8100`) are not on the Ingress. Keycloak is not on the Ingress |
| Share | `upstream-keepalive-requests: "1"`, so a new call can reach a different Ready Kong pod |
| Empty entry | No Ready Kong pod: the door answers HTTP 503 |

## Quota bucket

The counter already implemented in `infra/kong/kong.yml`.

| Field | Rule |
|---|---|
| Store | Redis database 1, host `redis`, one Deployment |
| Anonymous key | Caller network address, 30 per 60-second window |
| Signed-in key | The `Authorization` value, 120 per 60-second window |
| Scope | Every Kong pod increments the same key (FR-013). A pod-local counter is invalid |

This feature does not add a new key shape.

## Operator record

One log line per visitor call, not a column and not a response field.

| Field | Where |
|---|---|
| `method`, `path`, `status` | business and review `slog` line `request` |
| `pod` | Same line, from `POD_NAME`, when the chart set it |
| Kong pod | Access log, read with `kubectl logs --prefix` |

Validation: the HTTP body and status for an existing route stay what they were before the log line (FR-016).

## Explicitly not modeled

Postgres rows, the search index, the cache entries on Redis database 0, realm users, and the change-data path. Their replica counts stay 1 or absent (FR-018).
