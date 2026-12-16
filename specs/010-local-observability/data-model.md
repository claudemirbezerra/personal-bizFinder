# Data Model: Local Observability

No new Postgres tables, schemas, or domain API fields. This file names the telemetry entities operators and scrapers rely on.

## Correlation identifier

Request-scoped id shared across edge and destination for forwarded traffic.

| Field / fact | Rule |
|--------------|------|
| Header name | `X-Request-Id` |
| Assigned by | Kong `correlation-id` when missing; otherwise propagated |
| Domain log key | `request_id` (exact snake_case) |
| Trace search | Same value stored as searchable span attribute `request_id` |
| Direct traffic | If header absent, domain service generates a UUID for that request |
| Edge reject before proxy | No destination log required; diagnosis stays on Kong access log + Kong metrics |

## Structured request log

One JSON object per handled HTTP request on business and review (stdout/stderr via slog JSON).

| Key | Type | Rule |
|-----|------|------|
| `request_id` | string | Edge id when forwarded; else incoming header or local UUID |
| `method` | string | HTTP method |
| `path` | string | Request path |
| `status` | number (int) | HTTP status code |
| `latency_ms` | number (int) | Duration in whole milliseconds |
| `user_id` | string (optional) | From `X-User-Id` when present; omit or `""` when unauthenticated |
| `pod` | string (optional) | Existing spec 007 behavior when `POD_NAME` is set — additive, not a substitute for the keys above |

Unauthenticated public reads still include all required keys except a populated `user_id`. Probes and `/metrics` scrapes also emit this line shape.

## Domain metrics scrape target

Internal `GET /metrics` (Prometheus text exposition) on each Go domain service listen port.

| Signal | Applies to | Notes |
|--------|------------|-------|
| RED — rate | business, review | Request counters suitable for RPS panels |
| RED — errors | business, review | 5xx (and labeled status as needed for dashboards/alerts) |
| RED — duration | business, review | Histogram for latency percentiles |
| Cache hit / miss | business | Counters for search/detail cache path; may stay at 0 if Redis unused |
| Search backend | business | Existing `business_search_requests_total{backend=...}` remains |

Kong and Keycloak expose their own scrape surfaces (see edge/identity contract); they are not domain structured-log producers.

## Request trace

Per-request timing tree on the destination domain service.

| Element | Rule |
|---------|------|
| Root/server span | HTTP handling for the request |
| Child span(s) | Persistence work for that request when DB is touched |
| Export | OTLP to local Collector; viewable in Jaeger UI |
| Sampling (local) | Unconditional AlwaysOn / AlwaysSample (not ParentBased) |
| Correlation | `request_id` attribute searchable in the trace UI |
| Non-participants (MVP) | Kong (no edge span required); Keycloak (no app OTel) |

## Observability profile

Optional Compose profile `obs`.

| Component | Role | Example port |
|-----------|------|--------------|
| Prometheus | Metrics store + rule eval | `9090` |
| Grafana | Visualization UI | `3000` |
| OTel Collector | Telemetry ingest | `4317` gRPC, `4318` HTTP |
| Jaeger all-in-one | Trace UI | `16686` |

When the profile is off, day-to-day lab runs; scrape/dashboards/local traces are unavailable until started.

## Readiness signal

Distinct from liveness.

| Endpoint | Meaning |
|----------|---------|
| `GET /health` | Process alive; does not check Redis/ES/Postgres |
| `GET /ready` | Shared Postgres usable for business and review |

Optional dependency degradation (Redis fail-open; ES catalog fallback) is visible via metrics/logs, not by failing `/ready` while Postgres is healthy. HTTP server must listen and answer `/health` even if Postgres was down at process start.

## Provisioned dashboard

Versioned Grafana layouts loaded at profile start.

| Dashboard | Shows |
|-----------|--------|
| API Overview | Request rate, errors, latency per domain service |
| Search & Cache | Search latency and cache hit vs miss |

Datasources: Prometheus and Jaeger, also provisioned (no manual UI datasource setup for acceptance).

## Local alert rule

Prometheus rule definitions loaded with the metrics store.

| Rule theme | Default local parameters |
|------------|--------------------------|
| Elevated 5xx | Error rate > 5% over 5 minutes (5xx only, not all non-2xx) |
| High latency | HTTP p95 > 1 second over 5 minutes |

Evaluation targets: public edge and/or business. External notification (Alertmanager/Slack) is out of scope; rules must be inspectable as loaded.
