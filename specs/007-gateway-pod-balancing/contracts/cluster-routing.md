# Contract: Cluster door and ready copies

Visitor paths, sign-in, quotas, and author stamping stay the contract in [the public-entry routes](../../005-api-gateway/contracts/gateway-routes.md). This contract adds how a call on that entry chooses a copy once the study cluster is up. It does not add a path.

## Door

| From | To | Published |
|---|---|---|
| Workstation | Ingress (minikube nginx addon) | Kong proxy port `8000` only |
| Ingress | Service `kong` | Every Ready Kong pod, one new upstream connection per request |
| Operator workstation | `kubectl port-forward svc/keycloak 8080:8080` | Token and realm UI at `http://localhost:8080` |

Not published on the Ingress: Kong admin `8001`, Kong status `8100`, Keycloak, Postgres, Redis, business, review.

## Stable addresses

Kong's declarative services stay:

| Capability | Kong service | Host | Port | Ready check |
|---|---|---|---|---|
| Catalog | `business` | `business` | `8080` | `GET /health` |
| Reviews | `review` | `review` | `8081` | `GET /health` |
| Entry | (the proxy itself) | Service `kong` | `8000` | `GET /status/ready` on `8100` |

`connect_timeout` 1000 ms, `read_timeout` 3000 ms, `write_timeout` 3000 ms, `retries` 0 on both Kong services. A failed dial is not repeated on another pod.

Hostnames resolve inside namespace `bizfinder`. The chart does not list pod IPs in `kong.yml`.

## Copy counts for the proof

| Service | Replicas |
|---|---|
| `business` | 2 |
| `review` | 2 |
| `kong` | 2 |
| `redis`, `db`, `keycloak` | 1 |

`sessionAffinity` is `None` on every Service. Kong env `KONG_NGINX_HTTP_UPSTREAM_KEEPALIVE_REQUESTS=1`. Ingress annotation `nginx.ingress.kubernetes.io/upstream-keepalive-requests: "1"`.

## Routing rules

1. `GET` and `POST` under `/api/businesses`, except a review list or review create, are answered by one Ready `business` pod.
2. `GET /api/businesses/{id}/reviews`, `GET /api/reviews/{id}`, and `POST /api/businesses/{id}/reviews` are answered by one Ready `review` pod.
3. The other capability's logs contain no `request` line for that call.
4. A visitor header that names a pod does not change which pod is chosen.
5. After a third `business` pod is Ready, a later sample can include that pod's name with no edit to `kong.yml`. After that pod is deleted, the next sample has zero lines from it.

## Unavailable

| Condition | Response | Deadline | Other capability |
|---|---|---|---|
| No Ready `business` pod | HTTP 503 from the entry | 5 seconds | No review `request` log |
| No Ready `review` pod | HTTP 503 from the entry | 5 seconds | No business `request` log |
| No Ready `kong` pod | HTTP 503 from the door | 5 seconds | Neither capability is called |
| A pod dies after the entry already dialed it | That call may fail | — | The next call, with another Ready pod, follows rules 1–2 |

HTTP 503 is the lab wording of "refused as unavailable". No new error body is required.

## Operator record

For each sampled call the operator can point at one pod:

- Business and review: log message `request` with `method`, `path`, `status`, and `pod`.
- Kong: the pod prefix on the proxy access log.

The response body is the body the route already returned. It does not include the pod name.

## Quota across entry copies

Anonymous: 30 calls per 60 seconds per source address, counted in Redis database 1. Signed-in: 120 per `Authorization` value, same store. Both Kong pods use host `redis`. The 31st anonymous call is HTTP 429 with `Retry-After` when both pods have served some of the first 30 and neither has served 30 by itself. A second source address under its own 30 is still handled. The quickstart produces that second address from a pod inside the cluster, not from a forged `X-Forwarded-For`.

## Author check while shared

`POST /api/businesses/{id}/reviews` with a current token still stores `user_id` equal to the token `sub`. The create's `request` log may be on either review pod. Ten such creates, each its own connection, are not all on the same review pod.

## Out of this contract

Compose profile `gateway` may keep a single container of each service. Elasticsearch, Kafka, and Debezium are absent on the study cluster for this proof. Search still returns the Postgres fallback. No LocalStack service and no cloud load balancer.
