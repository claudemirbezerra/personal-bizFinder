# Research: Balanced Calls Across Ready Copies

## 1. Where a call is shared

**Decision**: Kubernetes Service (ClusterIP, `sessionAffinity: None`) is the balancer. Kong keeps one hostname per capability: `business:8080` and `review:8081`, the same names already in `infra/kong/kong.yml`. kube-proxy sends each new connection to one ready pod. The workstation reaches Kong through the minikube nginx Ingress, which targets the Kong Service on port 8000.

**Rationale**: The spec asks the public entry to name a capability, not a copy, and to follow the ready set without an edited copy list. A Service and its Endpoints already do that. Story 10 already chose this shape. No AWS API is involved, so LocalStack stays out.

**Alternatives considered**:

- Kong ring-balancer with one target per pod. Rejected. It needs a watcher to edit Kong targets when pods change, which is the copy list FR-004 forbids, and it adds a second balancer beside the cluster.
- Service type LoadBalancer on a cloud elastic load balancer, or the same thing emulated by LocalStack. Rejected. Minikube has no cloud balancer, and a LocalStack ELB does not place packets on these pods.
- MetalLB. Rejected. The Ingress addon already publishes the entry on the workstation.

## 2. Why a reused connection would hide the share

**Decision**: In the study cluster only, Kong runs with `KONG_NGINX_HTTP_UPSTREAM_KEEPALIVE_REQUESTS=1`, and the Ingress sets `nginx.ingress.kubernetes.io/upstream-keepalive-requests: "1"`. Both Kong services set `retries: 0`. Compose is unchanged except `retries: 0` plus connect/read/write timeouts on the two services in `kong.yml` (see decision 4).

**Rationale**: Kong and nginx reuse a TCP connection. kube-proxy picks the pod when the connection opens, then every later request on that connection stays on that pod. One request per upstream connection lets the next call move. `retries: 0` keeps FR-002 honest: one visitor call is one attempt, so a review create is not sent to a second pod after a failure. The spec does not require an even split.

**Alternatives considered**:

- Leave the default keepalive (thousands of requests). The sample could pass only by luck.
- Kong active health checks against pod IPs. Rejected. Same second balancer as decision 1.

## 3. How the operator knows which copy answered

**Decision**: The visitor JSON does not gain a copy field. Each business and review process logs one `slog` line per request (`method`, `path`, `status`, and `pod` when `POD_NAME` is set). The chart injects `POD_NAME` from the downward API. Kong's access log already runs as the pod hostname. The operator reads `kubectl logs --prefix` and counts lines. A unit test on each service asserts the log line does not change the response body.

**Rationale**: FR-016 asks for an operator record and forbids putting the copy in the visitor answer. Review reads do not log today, so a search log alone cannot attribute every sampled call. `kubectl logs --prefix` is enough even without `POD_NAME`; the field makes a grep work after the logs leave the cluster.

**Alternatives considered**:

- A response header such as `X-Pod-Name`. Rejected. It is visible to the visitor.
- Kong access log as the only record of the capability pod. Rejected. Kong dials the Service address, so its log shows the Service, not the pod.

## 4. Unavailable within 5 seconds

**Decision**: Readiness removes a pod from Endpoints. `/health` on `8080` (business) and `8081` (review) is the ready check. Kong's ready check is `GET /status/ready` on `8100` (`KONG_STATUS_LISTEN`), and that port is not on the Ingress. Both Kong services get `connect_timeout: 1000`, `read_timeout: 3000`, `write_timeout: 3000`, `retries: 0`. A capability with zero ready pods has no Endpoints; Kong fails the dial and returns HTTP 503. The same 503 is the signal when the Ingress has no ready Kong pod.

**Rationale**: `/ready` belongs to story 12 and does not exist. Story 10 already allows `/health` until then. `/health` does not call Redis or Elasticsearch, so a ready pod can serve. Timeouts cap a hung dial under the spec's 5 seconds. An empty Endpoints set usually fails faster than that.

**Alternatives considered**:

- A lab flag that forces `/health` to fail while the process stays up. Rejected. Stopping the pod, or scaling the Deployment to zero, already covers "not ready" and "none ready".
- Rely on Kong's default 60s timeout. Rejected. It misses SC-004.

## 5. Two Kong pods, one quota

**Decision**: Keep the existing Redis `INCR` in `infra/kong/kong.yml` (database 1, key per address or per `Authorization` value). The chart runs one Redis Service named `redis`. Both Kong pods use that host. No in-memory counter.

**Rationale**: SC-007 fails if each Kong pod counts alone. The declarative config already shares the counter this way in Compose. The chart only has to keep the hostname `redis` working inside the namespace.

**Alternatives considered**:

- Kong `rate-limiting` plugin with `policy: local`. Rejected. One bucket per pod.
- A second Redis just for the cluster. Rejected. Database 1 on the lab Redis is already the quota store. Business cache, if enabled, stays on database 0.

## 6. What the chart actually installs

**Decision**: Add Helm chart `infra/k8s/bizfinder`, release `bizfinder`, namespace `bizfinder`. It installs the proof stack because this repo has no chart yet:

| Workload | Replicas | Role in this feature |
|---|---|---|
| business | 2 | Catalog copies |
| review | 2 | Review copies |
| kong | 2 | Entry copies |
| Ingress nginx (minikube addon) | addon | Cluster door |
| redis | 1 | Shared quota counter |
| postgres (`db`) | 1 | Catalog and reviews |
| keycloak | 1 | Tokens for the author check |
| migrate Job | one shot | Applies `infra/migrate` before the apps listen |

Elasticsearch, Kafka, and Debezium are not installed. Business search already falls open to Postgres when `ELASTICSEARCH_URL` is empty. Keycloak keeps the Compose dev store (H2 on a PVC) and the realm file already in `infra/keycloak/bizfinder-realm.json`. It is not moved onto the app Postgres. That move, the GHCR-only pull, and the "broken migration keeps the old version" rule stay story 10.

Images: `business-bizfinder:local`, `review-bizfinder:local`, and `bizfinder-migrate:local` are built and loaded with `minikube image load`. Kong `3.9.0`, Keycloak `26.8.2`, Postgres `16.3`, and Redis `7-alpine` match Compose. `imagePullPolicy: IfNotPresent`.

`kong.yml` and the realm JSON stay the source files under `infra/`. The `k8s/up` target copies them into the chart's `files/` directory before `helm upgrade`. The chart does not carry a second edited copy.

**Rationale**: The spec refuses to re-specify story 10's delivery pipeline, and it also cannot be demonstrated with zero workloads. This chart is the smallest set that makes FR-001–FR-018 runnable. Service names `business`, `review`, `redis`, and `db` match the hostnames the process and `kong.yml` already use, so the declarative file does not grow a cluster-only upstream.

**Alternatives considered**:

- Wait for story 10 and only document replica counts. Rejected. There is nothing to set those counts on.
- Install Elasticsearch so search never uses the Postgres fallback. Rejected. It is heavy, out of the spec's copy set, and the fallback is already the product behavior when the URL is empty.

## 7. Issuer stays `localhost:8080`

**Decision**: The visitor door is the Ingress (Kong proxy). Keycloak is not on that Ingress. The operator port-forwards `svc/keycloak` `8080:8080` with `KC_HOSTNAME=http://localhost:8080`, the same value Compose uses. Kong already trusts the realm public key inside `kong.yml`; it does not fetch JWKS from Keycloak.

**Rationale**: Spec 005 fixed the issuer string. Publishing Keycloak on another host would mint tokens the entry rejects. Keeping Keycloak off the Ingress also keeps realm admin off the visitor door.

**Alternatives considered**:

- Put Keycloak on the same Ingress under another path. Rejected. It changes the issuer host and publishes admin on the door.

## 8. Proof client

**Decision**: The quickstart uses one `curl` per call with `--http1.1` and a `Connection: close` header, against the Ingress URL. The second network address in the quota check is a one-off pod in the cluster, which has a different source address than the workstation. The guide does not tell the operator to send `X-Forwarded-For`.

**Rationale**: A single long-lived client would undo decision 2. Spoofed forwarded headers depend on Kong trusting proxies; a real second source address does not.

**Alternatives considered**:

- `hey` or a Go load generator. Rejected. `curl` is enough for samples of 20–50 and keeps the guide free of a new tool.
