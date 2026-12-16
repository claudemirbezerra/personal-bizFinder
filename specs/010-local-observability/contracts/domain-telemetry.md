# Contract: Domain service telemetry

Rules for `business-bizfinder` and `review-bizfinder`. Shapes: [data-model.md](../data-model.md). Decisions: [research.md](../research.md) R2–R6.

## HTTP stack

Fiber remains the HTTP server. Telemetry middleware is Fiber middleware. Do not add chi. Logging stays `log/slog` with a JSON handler.

## Structured request log

After each handled request (including `/health`, `/ready`, `/metrics`), emit one JSON log line:

```json
{
  "msg": "request",
  "request_id": "<string>",
  "method": "<string>",
  "path": "<string>",
  "status": 200,
  "latency_ms": 12,
  "user_id": "<string optional>"
}
```

| Key | Required | Rule |
|-----|----------|------|
| `request_id` | yes | Equals Kong `X-Request-Id` when the edge forwarded the request; else header if present; else locally generated UUID |
| `method` | yes | |
| `path` | yes | |
| `status` | yes | Integer HTTP status |
| `latency_ms` | yes | Integer milliseconds |
| `user_id` | conditional | From `X-User-Id` when present; omit or empty when absent |

Optional additive field `pod` when `POD_NAME` is set (existing behavior) is allowed.

## Metrics endpoint

| Method / path | Behavior |
|---------------|----------|
| `GET /metrics` | Prometheus exposition via `promhttp` (already present; keep internal-lab facing) |

MUST expose RED-style signals for domain HTTP traffic (counters + duration histogram suitable for rate, error ratio, and latency percentiles).

**Business only — cache:**

| Series (canonical names) | Meaning |
|--------------------------|---------|
| `business_cache_hit_total` | Cache served the response (search/detail path) |
| `business_cache_miss_total` | Cache miss leading to index/catalog path |

If Redis is disabled in an environment, series MAY remain at zero without failing the rest of observability acceptance. Existing `business_search_requests_total{backend=elasticsearch\|catalog}` stays.

## Tracing

| Rule | Detail |
|------|--------|
| Export | OTLP to Collector (`OTEL_EXPORTER_OTLP_ENDPOINT` or equivalent documented env) |
| Sampler (local) | Unconditional AlwaysOn / AlwaysSample (not ParentBased) |
| Spans | HTTP server span + persistence child span(s) when DB work runs |
| Searchable metadata | Span attribute `request_id` = correlation id used in logs |
| Services | business and review only |

Absence of a span for a forwarded completed request is a failed diagnosis path; the runbook states how to verify Collector reachability and exporter config.

## Liveness and readiness

| Path | Success means | Failure means |
|------|---------------|---------------|
| `GET /health` | Process is serving HTTP | Process down / not listening |
| `GET /ready` | Shared Postgres is usable | Postgres unreachable or pool not ready |

`/health` MUST NOT check Redis or Elasticsearch. `/ready` MUST NOT fail solely because Redis or Elasticsearch is down while Postgres is healthy.

**Startup:** the process MUST bind the listen port and answer `/health` without a successful Postgres `Ping` at startup. Postgres readiness is evaluated on `/ready` and on handlers that need the DB (FR-013b / SC-006).

## Kubernetes probes (lab chart)

| Probe | Path |
|-------|------|
| liveness | `/health` |
| readiness | `/ready` |

A single shared path for both MUST NOT remain after this feature (FR-013a).

## Non-goals

- Go auth service instrumentation
- Requiring Datadog for local acceptance
- Failing readiness on optional dependency loss
