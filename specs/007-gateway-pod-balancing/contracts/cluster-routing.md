# Contract: Cluster door and ready copies

Visitor paths, sign-in, quotas, and author stamping stay the contract in [the public-entry routes](../../005-api-gateway/contracts/gateway-routes.md). This contract adds how a call on that entry chooses a copy once the study cluster from spec 008 is up. It does not add a path, a chart, or a Make target.

## Door

| From | To | Published |
|---|---|---|
| Workstation, via `minikube tunnel` | Ingress (minikube nginx addon) at `http://127.0.0.1` | Kong proxy port `8000` only |
| Ingress | Service `kong` | Every Ready Kong pod, one new upstream connection per request |
| Operator workstation | `kubectl port-forward -n bizfinder svc/keycloak 8080:8080` | Token and realm UI at `http://localhost:8080` |

Not published on the Ingress: Kong admin `8001`, Keycloak, Postgres, Redis, business, review. Port `8100` is not opened.

Install and teardown stay the spec 008 commands: `make k8s/deploy TAG=local` and `kubectl delete namespace bizfinder`. Image tags are `business:local`, `review:local`, and `migrate:local`.

## Stable addresses

Kong's declarative services stay:

| Capability | Kong service | Host | Port | Ready check |
|---|---|---|---|---|
| Catalog | `business` | `business` | `8080` | `GET /health` |
| Reviews | `review` | `review` | `8081` | `GET /health` |
| Entry | (the proxy itself) | Service `kong` | `8000` | TCP `8000` |

`connect_timeout` 1000 ms, `read_timeout` 3000 ms, `write_timeout` 3000 ms, `retries` 0 on both Kong services. A failed dial is not repeated on another pod. Those four fields are the only edits this feature makes in `infra/kong/kong.yml`. Hosts, ports, routes, plugins, and the Redis `INCR` block stay.

Hostnames resolve inside namespace `bizfinder`. The chart does not list pod IPs in `kong.yml`. `make k8s/deploy` keeps applying that file as ConfigMap `kong-declarative` and rolls Kong when the checksum changes.

## Copy counts for the proof

| Service | Replicas | Where set |
|---|---|---|
| `business` | 2 | `replicaCount.business` |
| `review` | 2 | `replicaCount.review` |
| `kong` | 2 | `replicaCount.kong` |
| `redis`, `db`, `keycloak` | 1 | Unchanged templates |

`sessionAffinity` stays unset (`None`) on every Service. Kong env `KONG_UPSTREAM_KEEPALIVE_MAX_REQUESTS=1`. Ingress annotation `nginx.ingress.kubernetes.io/upstream-keepalive-requests: "1"`. Both read the same chart value.

## Routing rules

1. `GET` and `POST` under `/api/businesses`, except a review list or review create, are answered by one Ready `business` pod.
2. `GET /api/businesses/{id}/reviews`, `GET /api/reviews/{id}`, and `POST /api/businesses/{id}/reviews` are answered by one Ready `review` pod.
3. The other capability's logs contain no `request` line for that call.
4. A visitor header that names a pod does not change which pod is chosen. The chart does not add a Kong plugin that reads such a header.
5. After a third `business` pod is Ready, a later sample can include that pod's name with no edit to `kong.yml`. After that pod is deleted, the next sample has zero lines from it.

## Unavailable

| Condition | Response | Deadline | Other capability |
|---|---|---|---|
| No Ready `business` pod | HTTP 504 from the entry | 5 seconds | No review `request` log |
| No Ready `review` pod | HTTP 504 from the entry | 5 seconds | No business `request` log |
| No Ready `kong` pod | HTTP 503 from the door | 5 seconds | Neither capability is called |
| A pod dies after the entry already dialed it | That call may fail | — | The next call, with another Ready pod, follows rules 1–2 |

Kong 3.9 answers an empty Service with HTTP 504 after `connect_timeout` (`The upstream server is timing out`). That is the unavailable refusal for a capability with no Ready pod. No new error body is required. The Ingress may still answer HTTP 503 when no Kong pod is Ready.

## Operator record

For each sampled call the operator can point at one pod:

- Business and review: log message `request` with `method`, `path`, `status`, and `pod` when `POD_NAME` is set. Read with `kubectl logs -n bizfinder -l app.kubernetes.io/name=<name> --prefix --since-time=<sample start>`, then keep only the sampled path. A `/health` line is a probe, not a visitor call.
- Kong: the pod prefix on the proxy access log, same label `app.kubernetes.io/name=kong`, bounded to the same `--since-time`.

The response body is the body the route already returned. It does not include the pod name.

## Quota across entry copies

Anonymous: 30 calls per 60 seconds per source address per capability bucket, counted in Redis database 1. The key keeps `service_id`, so a catalog call and a review call do not share a count. Signed-in: 120 per `Authorization` value, same split. Both Kong pods use host `redis` and increment the same key for a given bucket. The 31st anonymous catalog call is HTTP 429 with `Retry-After` when both pods have served some of the first 30 catalog calls and neither has served 30 by itself. A review call in that window does not spend the catalog bucket. A second source address under its own 30 for that bucket is still handled. The quickstart produces that second address from a pod that dials Service `kong`, not from a forged `X-Forwarded-For`. Distribution samples are 20 calls and start in a window that still has room for all 20.

## Author check while shared

`POST /api/businesses/{id}/reviews` with a current token still stores `user_id` equal to the token `sub`. The token is the one the public-entry quickstart already requests from `http://localhost:8080/realms/bizfinder`. The create's `request` log may be on either review pod. Ten such creates, each its own connection, are not all on the same review pod. A later create for the same visitor and business is the existing HTTP 409 and still counts as a review call.

## Out of this contract

Compose profile `gateway` may keep a single container of each service. It uses this same `kong.yml`, including `retries: 0` and the shorter timeouts. Elasticsearch, Kafka, and Debezium are absent on the default study cluster. Search still returns the Postgres fallback while `search.enabled` is false. No LocalStack service and no cloud load balancer. Spec 008's hooks, image helper, and Keycloak-on-Postgres database stay as they are.
