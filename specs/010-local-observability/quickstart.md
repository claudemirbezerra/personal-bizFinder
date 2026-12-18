# Quickstart: Local Observability

Proves [compose-obs-stack.md](./contracts/compose-obs-stack.md), [domain-telemetry.md](./contracts/domain-telemetry.md), and [edge-identity-telemetry.md](./contracts/edge-identity-telemetry.md). Operator runbook: [`infra/observability/README.md`](../../infra/observability/README.md) (`docker compose --env-file ../.env --profile obs` from `infra/`). This quickstart is the acceptance path the runbook must cover.

Prerequisites: Docker Compose lab already used for day-to-day deps; gateway profile available for Kong + Keycloak + domain services (as in prior gateway stories). Do not require minikube obs stack for acceptance.

## 1. Bring up the obs profile

From `infra/` (Compose does not auto-load the repo-root `.env` that `Makefile` passes via `--env-file ../.env`):

```powershell
docker compose --env-file ../.env --profile obs up -d
```

Within five minutes on a machine that already runs the day-to-day lab, open:

| UI | URL |
|----|-----|
| Grafana | http://localhost:3000 |
| Prometheus | http://localhost:9090 |
| Jaeger | http://localhost:16686 |

Confirm Collector ingest is documented as OTLP gRPC `4317` / HTTP `4318`.

Expected: all four components running; Prometheus targets for business and review are **UP** after the gateway profile services are up; Grafana shows provisioned **API Overview** and **Search & Cache** dashboards with Prometheus + Jaeger datasources.

## 2. Correlate one request (edge → log → trace)

With gateway + domain services + `obs` running, send a public read through Kong (example):

```powershell
curl.exe -sS -D - "http://localhost:8000/api/businesses?page=1&size=1" -o NUL
```

1. Read Kong’s access log (`docker logs personal-bizfinder-kong --tail 50`) and copy the value in `x_request_id="..."` (same as header `X-Request-Id`).
2. Inspect business (or review) container logs: one JSON line with that `request_id`, plus `method`, `path`, `status`, `latency_ms`.
3. In Jaeger, search by tag/attribute `request_id` = that value.
4. Open the trace: HTTP span present; if the handler touched Postgres, a persistence child span is present.

Authenticated write check (optional but in spec): after a JWT-backed write through Kong, the destination log includes `user_id` matching stamped `X-User-Id`.

Edge reject check: unauthenticated protected write — no destination domain structured log required; Kong log/metrics suffice.

## 3. Dashboards and cache signals

Generate search traffic that produces both cache miss and hit (repeat the same search). Open:

- **API Overview** — RPS and latency for business and review visible without writing a PromQL query from scratch.
- **Search & Cache** — hit and miss activity visible (SC-005).

## 4. Alert rules loaded

In Prometheus → **Alerts** (or rules API), confirm rules matching:

- 5xx error rate > 5% over 5 minutes
- HTTP p95 > 1s over 5 minutes

for Kong and/or business. No Alertmanager notification is required.

## 5. Health vs ready

With a domain service process running:

```powershell
curl.exe -sS -o NUL -w "%{http_code}" http://localhost:18080/health
curl.exe -sS -o NUL -w "%{http_code}" http://localhost:18080/ready
```

Simulate Postgres unavailability (stop/pause `db` or break credentials in a controlled drill). Expected: `/health` still `200`, `/ready` not ready. With only Redis or Elasticsearch down and Postgres healthy: `/ready` stays ready.

Cold start with Postgres down (FR-013b): Compose still gates `business`/`review` on `db` `service_healthy`, so a normal `up` with Postgres stopped never starts those containers. Bypass the gate for this drill only — stop `db`, then recreate the domain containers with `--no-deps` and the gateway profile (still from `infra/` with `--env-file ../.env`), e.g. `docker compose --env-file ../.env --profile gateway up -d --no-deps --force-recreate business review`. Expected: process still listens; `/health` succeeds; `/ready` fails.

## 6. Minikube follow-along (documentation only)

Using only the runbook’s minikube section (no full in-cluster obs deploy):

1. Port-forward a domain Service and curl `/metrics`, `/health`, `/ready`.
2. Correlate via Kong’s `X-Request-Id` from edge logs (`kubectl logs`).
3. Confirm the runbook states Compose provides Prometheus/Grafana/Jaeger, while the cluster path without the obs stack is probe/metrics port-forward + correlation only.
4. Confirm evolution note: Prometheus Operator / in-cluster dashboards after local cluster deploy story — not acceptance for this feature.

## 7. Unit smoke (implementation branch)

```powershell
cd business-bizfinder
go test ./cmd/ ./internal/business/ ./internal/cache/ -count=1

cd ../review-bizfinder
go test ./cmd/ -count=1
```

Expected: FR-003 request-log keys, `/health` vs `/ready`, and business cache counter assertions pass.
