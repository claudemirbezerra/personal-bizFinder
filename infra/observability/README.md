# Observability runbook (local lab)

Operator guide for the Compose profile `obs` and for following domain services already running on minikube **without** deploying Prometheus/Grafana/Jaeger into the cluster.

Acceptance for this feature is Compose only. The minikube section is documentation (FR-015, FR-016). Spec acceptance path: [specs/010-local-observability/quickstart.md](../../specs/010-local-observability/quickstart.md).

## Prerequisites

- Day-to-day Compose deps already usable (Postgres, Redis, Elasticsearch as needed).
- Gateway profile available when you need Kong + Keycloak + business/review (`docker compose --env-file ../.env --profile gateway up -d` from `infra/`).
- Repo-root `.env` present (Compose does **not** auto-load `../.env`).

## 1. Bring up the obs profile

From `infra/`:

```powershell
docker compose --env-file ../.env --profile obs up -d
```

Day-to-day `deps` / `gateway` keep working when `obs` is off. Stopping or omitting `obs` only removes local metrics UI, dashboards, and traces.

### Operator UIs

| UI | URL |
|----|-----|
| Grafana | http://localhost:3000 (default `admin` / `admin`) |
| Prometheus | http://localhost:9090 |
| Jaeger | http://localhost:16686 |

Provisioned Grafana datasources: Prometheus + Jaeger. Dashboards under folder **BizFinder**: **API Overview**, **Search & Cache**.

### Collector ingest (lab-internal)

Domain services export OTLP to the Collector. Documented ingest endpoints (required even when not browser-facing):

| Protocol | Host port (Compose) |
|----------|---------------------|
| OTLP gRPC | `4317` |
| OTLP HTTP | `4318` |

Compose sets `OTEL_EXPORTER_OTLP_ENDPOINT=otel-collector:4317` on business and review.

## 2. Confirm scrape health

1. Open http://localhost:9090/targets
2. With gateway domain services up, expect jobs **business** and **review** **UP** (also Kong status `:8100` and Keycloak management `:9000` when those containers are running).

If a domain target stays **DOWN**, check the service is on the Compose network and answering `GET /metrics`.

## 3. Find a trace from a correlation id

### Send a request through Kong

```powershell
curl.exe -sS -D - "http://localhost:8000/api/businesses?page=1&size=1" -o NUL
```

The response may include `X-Request-Id`. Prefer the edge access log as the source of truth.

### Copy `X-Request-Id` from Kong access logs

Proxy access logs use a custom format so the correlation header appears as `x_request_id="..."` (the correlation-id plugin alone does not add it to Kong’s default format).

```powershell
docker logs personal-bizfinder-kong --tail 50
```

Look for a line like:

```text
... "GET /api/businesses?page=1&size=1 HTTP/1.1" 200 ... x_request_id="<uuid>"
```

Copy the UUID (or value) inside `x_request_id="..."`.

On minikube the same format is configured; use `kubectl logs -n bizfinder deploy/kong` (or the Kong pod name) instead of `docker logs`.

### Match the domain log

```powershell
docker logs personal-bizfinder-business --tail 100
```

Expect one JSON line with `"msg":"request"` and the same `"request_id"`, plus `method`, `path`, `status`, `latency_ms`. Review uses the same shape on its container.

### Search Jaeger by `request_id`

1. Open http://localhost:16686
2. Find traces / search by tag (attribute) **`request_id`** = the value from Kong.
3. Open the trace: HTTP server span present; if the handler touched Postgres, a persistence child span is present.

**Absence of a matching span is a failed diagnosis path, not silent success.** Check:

1. Profile `obs` is up (`otel-collector`, `jaeger`).
2. Collector is reachable from the domain container (`OTEL_EXPORTER_OTLP_ENDPOINT=otel-collector:4317`).
3. The request was forwarded to business/review (edge rejects before proxy need no destination span; use Kong logs/metrics instead).
4. You are searching the attribute name **`request_id`** (snake_case), not a different tag.

## 4. Dashboards and alert rules

Generate a little traffic (list + search). Open Grafana:

- **API Overview** — request rate, 5xx rate, latency p95 for business and review.
- **Search & Cache** — search latency and `business_cache_hit_total` / `business_cache_miss_total`.

For search **hit** after **miss**, the Elasticsearch index must exist (catalog fallback does not populate the search cache). From the repo root: `make reindex/search`, then restart business if the search breaker was open, and repeat the same search query twice through Kong (`/api/businesses/search?...`).

In Prometheus → **Alerts** (or `http://localhost:9090/api/v1/rules`), confirm FR-014 rules are **loaded** (firing is optional for acceptance):

- 5xx error rate > 5% over 5 minutes (business + Kong)
- HTTP p95 > 1s over 5 minutes (business seconds; Kong `kong_request_latency_ms`)

Alertmanager / Slack / notification routing is **evolution only** — not required here.

## 5. Health vs ready (and cold start with Postgres down)

Host ports for Compose domain services: business `18080`, review `18081`.

```powershell
curl.exe -sS -o NUL -w "%{http_code}" http://localhost:18080/health
curl.exe -sS -o NUL -w "%{http_code}" http://localhost:18080/ready
```

| Probe | Meaning |
|-------|---------|
| `GET /health` | Process is serving HTTP (no Redis/ES check) |
| `GET /ready` | Shared Postgres is usable |

With only Redis or Elasticsearch down and Postgres healthy, `/ready` stays ready. With Postgres unavailable, `/health` can still be `200` while `/ready` fails.

**Cold start with Postgres down (FR-013b):** Compose still gates `business`/`review` on `db` `service_healthy`, so a normal `up` with Postgres stopped never starts those containers. For this drill only, from `infra/`:

```powershell
docker compose --env-file ../.env stop db
docker compose --env-file ../.env --profile gateway up -d --no-deps --force-recreate business review
```

Expected: process listens; `/health` succeeds; `/ready` fails. Restore with `docker compose --env-file ../.env start db` and recreate the domain services normally when finished.

## 6. Minikube follow-along (no in-cluster obs stack)

Deploy and public entry stay in [../k8s/README.md](../k8s/README.md). This section only covers how to **watch** services already in the `bizfinder` namespace.

### What Compose provides vs the cluster

| Capability | Compose `obs` | Minikube without obs stack |
|------------|---------------|----------------------------|
| Prometheus / Grafana / Jaeger | Yes (this profile) | Not deployed — use port-forward + logs only |
| Domain `/metrics`, `/health`, `/ready` | Host ports or container network | `kubectl port-forward` to the Service |
| Correlation | Kong access log `x_request_id` → JSON `request_id` → Jaeger tag | Same Kong log field → domain pod logs; **no** local Jaeger unless you also run Compose `obs` and point exporters at it (not acceptance) |

### Port-forward probes and metrics

```powershell
kubectl -n bizfinder port-forward svc/business 18080:8080
```

In another terminal:

```powershell
curl.exe -sS -o NUL -w "%{http_code}" http://127.0.0.1:18080/health
curl.exe -sS -o NUL -w "%{http_code}" http://127.0.0.1:18080/ready
curl.exe -sS "http://127.0.0.1:18080/metrics" | Select-String -Pattern "http_requests_total|business_cache_"
```

Review (Service port `8081`):

```powershell
kubectl -n bizfinder port-forward svc/review 18081:8081
```

### Correlate via Kong on the cluster

Send traffic through the ingress path documented in the k8s README (`minikube tunnel` + `http://127.0.0.1/api/...`). Then:

```powershell
kubectl -n bizfinder logs -l app.kubernetes.io/name=kong --all-containers --prefix --tail 50
```

Copy `x_request_id="..."`. Match it in domain logs:

```powershell
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --all-containers --prefix --tail 100
```

Look for JSON `"request_id":"<same value>"`.

## 7. Evolution (not acceptance)

Full in-cluster observability (Prometheus Operator, ServiceMonitors, in-cluster Grafana dashboards, Kong OpenTelemetry plugin as a span source) is documented evolution **after** the local cluster deploy story. This feature does **not** require deploying that stack into minikube for acceptance.
