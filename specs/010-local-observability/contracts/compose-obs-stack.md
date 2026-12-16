# Contract: Compose observability stack

Caller-visible rules for the local `obs` profile. Shapes: [data-model.md](../data-model.md). Decisions: [research.md](../research.md).

## Profile start

Supported bring-up (from `infra/`). Always pass the repo-root env file — Compose does not load `../.env` automatically (the Makefile already uses `--env-file ../.env`):

```text
docker compose --env-file ../.env --profile obs up -d
```

The day-to-day dependency stack may already be running. Profile `obs` MUST NOT be required for deps/gateway happy path. Stopping or omitting `obs` leaves metrics UI, dashboards, and local traces unavailable until started.

## Components and ports

| Component | Role | Operator / exporter port |
|-----------|------|---------------------------|
| Prometheus | Metrics store + alert rule evaluation | UI `9090` |
| Grafana | Visualization | UI `3000` |
| OpenTelemetry Collector | Trace (and optional telemetry) ingest | OTLP gRPC `4317`, OTLP HTTP `4318` |
| Jaeger all-in-one | Trace UI | UI `16686` |

Collector ingest endpoints MUST appear in the runbook even when they are lab-internal (not browser-facing).

## Scrape targets (Compose network)

Prometheus config MUST scrape at least:

| Target | Path | Notes |
|--------|------|-------|
| business | `/metrics` | Compose service/port used by the gateway profile |
| review | `/metrics` | Same |
| Kong | status `/metrics` | After Prometheus plugin + status listen (see edge contract) |
| Keycloak | management `/metrics` on `9000` | After `KC_METRICS_ENABLED` |

Acceptance: Grafana or Prometheus targets UI shows domain services as up after traffic/scrape interval.

## Provisioned Grafana

On first start of the profile:

- Datasource Prometheus → local Prometheus
- Datasource Jaeger → local Jaeger
- Dashboard **API Overview**: RPS, errors, latency for business and review
- Dashboard **Search & Cache**: search latency and cache hit vs miss

No manual datasource click-path is required for SC-003/SC-005.

## Alert rules

Prometheus MUST load rule files with documented defaults:

| Alert theme | Expression intent | Window |
|-------------|-------------------|--------|
| High 5xx rate | 5xx error rate > 5% (not all non-2xx) | 5 minutes |
| High latency | HTTP p95 > 1s | 5 minutes |

Scoped to Kong and/or business as documented in the rule comments/runbook. Alertmanager and notification channels are **not** required; acceptance checks that rules are **loaded** (SC-008).

## Out of scope for this contract

- Deploying Prometheus Operator / Grafana into minikube
- Loki log aggregation
- Paid cloud observability backends
