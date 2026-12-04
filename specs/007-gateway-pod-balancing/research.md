# Research: Balanced Calls Across Ready Copies

## 1. Where a call is shared

**Decision**: The balancer is the Kubernetes Service that spec 008 already created. `business`, `review`, and `kong` are ClusterIP Services. `sessionAffinity` stays unset, which is `None`. Kong keeps the hostnames already in `infra/kong/kong.yml`: `business:8080` and `review:8081`. kube-proxy sends each new connection to one Ready pod of that Service. The workstation reaches Kong through the minikube nginx Ingress on Service `kong` port 8000, published with `minikube tunnel` as in `infra/k8s/README.md`.

**Rationale**: The spec asks the public entry to name a capability, not a copy, and to follow the ready set without an edited copy list. Endpoints already do that. Spec 008 shipped those Services at one replica. This feature raises the proof counts. No AWS API is involved, so LocalStack stays off.

**Alternatives considered**:

- Kong ring-balancer with one target per pod. Rejected. It needs a watcher to edit Kong targets when pods change, which is the copy list FR-004 forbids, and it adds a second balancer beside the cluster.
- Service type LoadBalancer on a cloud elastic load balancer, or the same thing emulated by LocalStack. Rejected. Minikube has no cloud balancer, and a LocalStack ELB does not place packets on these pods.
- A new chart, `k8s/up`, or image tags `business-bizfinder:local`. Rejected. Spec 008 already deploys `business:<tag>`, `review:<tag>`, and `migrate:<tag>` through `make k8s/deploy`. A second install path would fork that chart.

## 2. Why a reused connection would hide the share

**Decision**: Kong runs with `KONG_UPSTREAM_KEEPALIVE_MAX_REQUESTS=1`, and the Ingress sets `nginx.ingress.kubernetes.io/upstream-keepalive-requests: "1"`. Both values come from one chart value so they cannot drift. Both Kong services set `retries: 0`. The quickstart sends one `curl` per call with `--http1.1` and `Connection: close`.

**Rationale**: Kong and nginx reuse a TCP connection. kube-proxy picks the pod when the connection opens, then every later request on that connection stays on that pod. One request per upstream connection lets the next call move. `retries: 0` keeps FR-002 honest: one visitor call is one attempt, so a review create is not sent to a second pod after a failure. Kong's own defaults, confirmed for the Service object, are `connect_timeout` 60000, `read_timeout` 60000, `write_timeout` 60000, and `retries` 5. Those defaults can pin a sample and can also miss the 5-second refusal. The spec does not require an even split.

**Alternatives considered**:

- Leave the default keepalive. The sample could pass only by luck, or stay on one pod for the whole sample and fail SC-001.
- Inject `keepalive_requests` with `KONG_NGINX_HTTP_UPSTREAM_KEEPALIVE_REQUESTS`. Rejected. Kong 3.9 does not define that property. `nginx_http_*` injects a directive into the `http` block, and `upstream_keepalive_requests` is not an nginx directive there. The pool Kong uses for an upstream connection is `upstream_keepalive_max_requests`. The Ingress annotation keeps its own name.
- Kong active health checks against pod IPs. Rejected. Same second balancer as decision 1.

## 3. How the operator knows which copy answered

**Decision**: The visitor JSON does not gain a copy field or a copy header. Each business and review process logs one `slog` line per request from middleware at the start of `CreateApp`: message `request`, fields `method`, `path`, `status`, and `pod` only when `POD_NAME` is non-empty. The chart injects `POD_NAME` from `metadata.name`. Compose leaves `POD_NAME` unset, so the daily log omits `pod`. Kong's access log is read with `kubectl logs --prefix`. The existing tests in `cmd/api_test.go` keep the `/health` status and body they already assert, and gain a check that the log line is not in that body.

**Rationale**: FR-016 asks for an operator record and forbids putting the copy in the visitor answer. Review reads do not log today, so a search log alone cannot attribute every sampled call. The pod label on the chart is `app.kubernetes.io/name`, not `app`. `kubectl logs --prefix` is enough for Kong, which dials the Service address and therefore cannot name the upstream pod.

**Alternatives considered**:

- A response header such as `X-Pod-Name`. Rejected. It is visible to the visitor.
- Kong access log as the only record of the capability pod. Rejected. That log shows the Service, not the pod.
- A new metrics label or `/ready` payload. Rejected. Story 12 owns the stricter ready signal. This feature does not add it.

## 4. Unavailable within 5 seconds

**Decision**: Readiness already removes a pod from Endpoints. Business and review keep `GET /health` on their listen ports (`probe.readyPath`, default `/health`), including the liveness probe spec 008 added. Kong keeps its TCP probe on port 8000. This feature does not set `KONG_STATUS_LISTEN`, does not open port 8100, and does not switch Kong to `GET /status/ready`. Both Kong services get `connect_timeout: 1000`, `read_timeout: 3000`, `write_timeout: 3000`, and `retries: 0` in `infra/kong/kong.yml`. A capability with zero Ready pods has no Endpoints; Kong fails the dial after `connect_timeout` and returns HTTP 504 (`The upstream server is timing out`). That is the unavailable answer on this stack. The Ingress may still answer HTTP 503 when no Kong pod is Ready.

**Rationale**: `/ready` belongs to story 12 and does not exist. Spec 008 already chose `/health` for the domain pods and TCP 8000 for Kong. Scaling a Deployment to zero, or stopping a pod, is the proof that a copy is not Ready. The default 60-second timeout and 5 retries would miss SC-004. An empty Endpoints set usually fails faster than the new cap. The same `kong.yml` is what Compose mounts, so the daily gateway inherits one attempt and the shorter timeouts instead of a forked file.

**Alternatives considered**:

- `GET /status/ready` on port 8100. Rejected for this revision. TCP 8000 already drops a Kong pod that is not accepting proxy connections, and spec 008 kept status and admin off the door. Opening 8100 does not change which Ready pods receive a new call.
- A lab flag that forces `/health` to fail while the process stays up. Rejected. Scaling the Deployment is the ready-set change the spec describes.
- Rely on Kong's default 60s timeout and 5 retries. Rejected. It misses SC-004 and can hand one visitor call to more than one pod.

## 5. Two Kong pods, one quota

**Decision**: Keep the existing Redis `INCR` in `infra/kong/kong.yml` (database 1, host `redis`). The key stays `ratelimit:{service_id}:{identifier}:{window}:minute`, so catalog and review keep the separate buckets the public entry already uses. Both Kong pods increment that same key. Do not set a `policy: local` counter and do not add `KONG_TRUSTED_IPS`. The quickstart's second address is a pod that dials Service `kong` directly. It does not send `X-Forwarded-For`.

**Rationale**: SC-007 fails if each Kong pod counts alone. The declarative config already shares each capability bucket across pods. Dropping `service_id` would make a catalog call spend the review budget, which is a different quota contract. Forging a forwarded header depends on Kong trusting the proxy; a real second source address does not. The chart already runs one Redis.

**Alternatives considered**:

- Kong `rate-limiting` plugin with `policy: local`. Rejected. One bucket per pod.
- Remove `service_id` from the key so the whole entry shares one count. Rejected. Spec 005 already splits the buckets by Kong service, and this feature does not re-specify that entry.
- A second Redis just for the cluster. Rejected. Database 1 on the lab Redis is already the quota store. Business cache, when used, stays on database 0.

## 6. What this feature changes in the chart

**Decision**: Amend the spec 008 chart in place. Do not recreate it.

| Workload | Change |
|---|---|
| `business` Deployment | `replicaCount.business` default 2. Add `POD_NAME`. Keep the image helper, `DATABASE_URL`, `search.enabled`, probes, and `workloads.apps` |
| `review` Deployment | Same, with `replicaCount.review` default 2 and port 8081 |
| `kong` Deployment | `replicaCount.kong` default 2. Add the keepalive env. Keep admin on `127.0.0.1:8001`, the checksum annotation, the ConfigMap mount, and the TCP probe |
| Ingress | Annotation `upstream-keepalive-requests: "1"`. Backend stays Service `kong` port 8000 |
| `db`, `redis`, `keycloak` | Stay at 1. Keycloak stays on Postgres. No H2 volume is added |
| Elasticsearch, LocalStack | Templates stay. Both values stay false |
| Migrate and bootstrap hooks | Untouched |

`values.yaml` gains `replicaCount.business`, `replicaCount.review`, `replicaCount.kong`, and one keepalive value read by both Kong and the Ingress. It does not gain replica knobs for Postgres, Redis, or Keycloak. Passwords stay empty in the file. `make k8s/deploy TAG=local` remains the install. There is no `k8s/up`, no `k8s/down`, and no copy of `kong.yml` under `infra/k8s/bizfinder/files/`. A `kubectl scale` during the proof lasts until the next deploy, which restores the values.

**Rationale**: The first plan built a chart because the repo had none, and it kept Keycloak on a dev H2 volume so it would not absorb story 10. Spec 008 has since installed the chart, moved Keycloak onto Postgres, loaded `business:local` / `review:local` / `migrate:local`, and made `make k8s/deploy` the one command. Replaying the first plan would replace StatefulSets, drop the bootstrap and the fail-closed migrate hook, and publish different image names.

**Alternatives considered**:

- Implement the first `tasks.md` on top of `main`. Rejected. Phases that create the chart overwrite spec 008.
- Leave replicas at 1 and only document a manual scale. Rejected. The proof default has to be two copies or the guide starts from the wrong ready set. Hand scale remains how a third copy joins and leaves.
- Enable Elasticsearch so search never uses the Postgres fallback. Rejected. It is out of this spec's copy set, and spec 008 leaves it off.

## 7. Issuer stays `localhost:8080`

**Decision**: The visitor door is the Ingress. Keycloak is not on that Ingress. The operator port-forwards `svc/keycloak` `8080:8080`. The chart already sets `KC_HOSTNAME=http://localhost:8080`. Kong already trusts the realm public key inside `kong.yml`.

**Rationale**: Spec 005 fixed the issuer string. Spec 008 already published identity only through that port-forward. This feature does not add an Ingress host.

**Alternatives considered**:

- Put Keycloak on the same Ingress under another path. Rejected. It changes the issuer host and publishes admin on the door.

## 8. Proof client

**Decision**: Install with `make k8s/deploy TAG=local` on a cluster that meets the 8192 MB floor. The door is `http://127.0.0.1` while `minikube tunnel` is running. Samples use one `curl.exe` per call. Log selectors are `app.kubernetes.io/name`. Section 5 of the quickstart waits for a new 60-second quota window, because earlier samples already spend the anonymous count. Teardown is `kubectl delete namespace bizfinder`. It does not delete minikube and it does not call a cloud API.

**Rationale**: Those are the commands and labels spec 008 left in the repo. The old guide's `make k8s/up`, the tags `business-bizfinder:local`, the selector `app=business`, and `minikube start --memory=6g` do not match this tree. Two extra copies of three Deployments are why the proof uses the 8192 MB floor rather than a smaller one.

**Alternatives considered**:

- `hey` or a Go load generator. Rejected. `curl` is enough for a sample of 20, which stays under the anonymous quota of 30 per 60 seconds.
- `minikube delete` as the feature teardown. Rejected. The 008 runbook keeps the cluster and deletes the namespace. This proof does the same.
