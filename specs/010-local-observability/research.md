# Research: Local Observability

## R1 — Compose profile `obs` stack

**Decision**: Add Docker Compose profile `obs` with four services: Prometheus, Grafana, OpenTelemetry Collector, and Jaeger all-in-one. Documented operator UI ports: Grafana `3000`, Prometheus `9090`, Jaeger UI `16686`. Collector ingest: OTLP gRPC `4317` and OTLP HTTP `4318` (lab-internal for exporters; still listed in the runbook). Day-to-day `deps` / `gateway` paths stay unchanged when the profile is off.

**Rationale**: Spec FR-001/FR-002 and constitution principle V name this exact Compose profile. Jaeger all-in-one keeps the local trace UI one container. Acceptance does not require a full obs stack on minikube.

**Alternatives considered**:

- Grafana Tempo instead of Jaeger — story allows it; Jaeger is the backlog preference for fast learning and a dedicated UI.
- Always-on obs containers without a profile — would tax the happy path the constitution keeps free of `obs`.
- Full Prometheus Operator on minikube in this feature — FR-002 and FR-016 put that after cluster deploy, as documented evolution only.

## R2 — Structured logs: `slog` JSON, not zap / not chi

**Decision**: Keep `log/slog` (constitution IV). Switch the default handler from text to JSON (`slog.NewJSONHandler`). Extend the existing Fiber `requestLog` middleware so every handled request emits one JSON line with exact keys: `request_id`, `method`, `path`, `status` (int), `latency_ms` (int ms), and `user_id` (from `X-User-Id` when present; omit or empty when absent). Keep optional `pod` when `POD_NAME` is set (spec 007). Do **not** introduce chi or zap.

**Rationale**: Constitution forbids reintroducing chi and already standardizes on slog. Story text that names chi/zap is superseded by the constitution and the live Fiber stack. The current middleware already logs `method`/`path`/`status`; this feature completes the FR-003 field set and JSON shape.

**Alternatives considered**:

- zap — story option; rejected by constitution IV (`logs: log/slog`).
- chi middleware — story wording; rejected by constitution IV (“Não reintroduzir chi”).
- Dual text+JSON handlers — extra noise for a lab that wants scrapeable JSON lines.

## R3 — Correlation: Kong `correlation-id` → `X-Request-Id`

**Decision**: Enable Kong plugin `correlation-id` (service or global) with header `X-Request-Id`, generate when missing, propagate to upstream, and echo to the client. Separately configure Kong **proxy access logs** (Compose env and Helm Kong Deployment) so the same `X-Request-Id` value is written to the access log operators read — the plugin alone does not add that header to the default access-log format. Domain middleware reads `X-Request-Id` for `request_id`; if absent (direct probe / port-forward), generate a UUID locally. Record the same value as searchable span attribute `request_id` (and/or `http.request.header.x-request-id`) on destination traces. Kong OpenTelemetry plugin stays evolution (FR-011).

**Rationale**: Current `infra/kong/kong.yml` has neither `correlation-id` nor Prometheus. Spec FR-004/FR-006 put both in this feature. MVP correlation is the shared identifier, not a Kong span in the distributed trace. SC-002 requires reading the id from the edge access log, so log format must record it explicitly.

**Alternatives considered**:

- Rely on Kong’s internal `ngx.var.request_id` only — not forwarded to upstream by default; operators cannot match destination logs without a header.
- Assume `correlation-id` alone appears in default access logs — plugin forwards/echoes the header but does not change access-log format; T026 / SC-002 would fail.
- Kong OTel plugin in MVP — FR-011 defers full edge tracing.
- Application-only UUID without edge participation — breaks SC-002 for edge-forwarded traffic.

## R4 — Prometheus metrics: Fiber + `client_golang`, not chi

**Decision**: Keep `GET /metrics` via `promhttp` (already on both services). Add Fiber middleware (not chi) that records RED histograms/counters for domain HTTP traffic (request count, error count or status labels, duration). Business adds Prometheus counters for cache hit and cache miss on the search/detail cache path (names documented in contracts; story’s `cache_hit_total` / `cache_miss_total` are the target unless an existing series name must stay for continuity — prefer explicit `business_cache_hit_total` / `business_cache_miss_total` with labels if needed for clarity). Keep existing `business_search_requests_total{backend=...}`. Scrape business, review, Kong (status `/metrics`), and Keycloak management `/metrics`.

**Rationale**: `/metrics` and `prometheus/client_golang` already exist. Story’s “chi middleware” is a legacy wording conflict; Fiber middleware matches the live stack. Cache hit/miss today exist only as structured log fields (`cache_result=hit|miss`); SC-005 needs scrapeable series.

**Alternatives considered**:

- chi adapter solely for metrics — contradicts constitution IV.
- OTel metrics instead of Prometheus scrape for RED — constitution and story prefer Prometheus scrape for the lab.
- Reusing only Go default process metrics — insufficient for RED and cache dashboards.

## R5 — Tracing: OTel → Collector → Jaeger; AlwaysOn local

**Decision**: Instrument business and review with OpenTelemetry Go SDK. Export traces over OTLP (gRPC preferred to Collector `:4317`). Sampler: unconditional `AlwaysOn` / `AlwaysSample` in the local lab — **not** `ParentBased(AlwaysOn)`, which drops spans when an incoming `traceparent` has the sampled flag cleared. Spans: one HTTP server span per request plus child span(s) for persistence work (`database/sql` via `otelsql`, or equivalent light pgx instrumentation). Set searchable attribute `request_id` from the correlation header. No Go OTel for Keycloak. No Kong span in MVP. Env-driven endpoint (e.g. `OTEL_EXPORTER_OTLP_ENDPOINT=otel-collector:4317`) so Compose wires exporters without code forks.

**Rationale**: Spec FR-008/FR-009. Contrib has no first-party Fiber package in the official table; use Fiber middleware (custom or `github.com/gofiber/contrib/otelfiber`) that starts/ends spans around `c.Next()`, not a chi/`otelhttp` rewrite. Replace the dormant Datadog TODO path for DB with OTel, gated so local lab does not require Datadog. Local acceptance needs every forwarded request visible in Jaeger regardless of upstream sampling hints.

**Alternatives considered**:

- Datadog APM as the local trace path — TODOs exist, but constitution/story standardize on OTel + Jaeger for the free lab.
- `ParentBased(AlwaysOn)` — respects unsampled parents and can omit traces despite FR-009; rejected for local.
- Probabilistic sampling in local — fails FR-009 / lab diagnosis.
- Tracing only HTTP, no DB child spans — fails FR-008 persistence visibility.

## R6 — Startup: listen before Postgres ping; `/ready` vs `/health`

**Decision**: Change `startHttp` so the Fiber app binds and serves `/health` without a successful `postgres.Setup()`/`Ping` first (FR-013b). Postgres connectivity is checked by `GET /ready` (and by handlers that need the pool). `/health` remains process-alive only. `/ready` returns ready only when the shared database is usable; Redis and Elasticsearch failures must not fail readiness (fail-open / catalog fallback). Helm templates gain separate liveness (`/health`) and readiness (`/ready`) paths (FR-013a); stop using a single `probe.readyPath` for both.

**Rationale**: Today both services call `postgres.Setup()` (with `Ping`) before `Listen`, which blocks SC-006 at cold start. Spec 008 already anticipated a value change for `/ready`; this feature owns the handler and the probe split.

**Alternatives considered**:

- Keep Ping-before-Listen and only add `/ready` — violates FR-013b / SC-006 at pod start.
- Fail readiness when Redis or ES is down — conflicts with fail-open specs 003/004 and FR-013.
- Single probe path with a “deep” health — would kill liveness when DB is down.

## R7 — Edge metrics and Keycloak scrape

**Decision**: Enable Kong `prometheus` plugin and expose a scrapeable status metrics endpoint (Compose: publish status listen, e.g. `8100`, scrape `/metrics`). Enable Keycloak metrics with `KC_METRICS_ENABLED=true` in Compose gateway profile and in the Helm Keycloak template; scrape management `/metrics` on port `9000`. Document both targets in Prometheus config and the runbook. No domain-style request logs or OTel traces from Keycloak.

**Rationale**: FR-006/FR-010. Current lab has `KC_HEALTH_ENABLED` only. Identity scrape is metrics-only by design.

**Alternatives considered**:

- Scrape Kong admin `:8001` only — admin is fine for Compose but the status listen is the usual Prometheus plugin surface and keeps admin optional.
- Skip Keycloak metrics — fails FR-010.
- Instrument Keycloak with a sidecar tracer — out of scope and not didactic for this story.

## R8 — Grafana provisioning and alert rules

**Decision**: Ship Grafana provisioning files (datasources: Prometheus + Jaeger; dashboards: “API Overview”, “Search & Cache”) mounted into the Grafana `obs` service. Prometheus loads a rules file with the FR-014 defaults: 5xx error rate > 5% over 5 minutes, and HTTP p95 > 1s over 5 minutes, evaluated for Kong and/or business. Alertmanager, Slack, Loki, and paid SaaS stay documented evolution only.

**Rationale**: FR-012/FR-014. Provisioned files avoid manual UI setup for SC-003/SC-005/SC-008.

**Alternatives considered**:

- Empty Grafana with copy-paste JSON in the README — fails “provisioned” and slows SC-007.
- Alertmanager in MVP — FR-014 explicitly defers notification routing.

## R9 — Runbook: Compose acceptance + minikube follow-along

**Decision**: Add an observability runbook under `infra/` (path finalized in tasks; candidate `infra/observability/README.md` or section in `infra/k8s/README.md` plus Compose-focused doc). Cover: `docker compose --env-file ../.env --profile obs up -d` from `infra/`, UI URLs, scrape health, finding a trace by `request_id` in Jaeger (from Kong access log that records `X-Request-Id`), the FR-013b cold-start drill with `--no-deps` when Postgres is down, and a minikube section for port-forward to `/metrics`, `/health`, `/ready`, and correlation via Kong `X-Request-Id` **without** deploying the obs stack into the cluster. Evolution note: Prometheus Operator / in-cluster Grafana after story 10.

**Rationale**: FR-015/FR-016/SC-007. Acceptance remains Compose-only.

**Alternatives considered**:

- Require in-cluster Grafana for acceptance — rejected by FR-002.
- README-only one-liners without a find-trace path — fails SC-004/SC-007.

## R10 — Auth boundary unchanged

**Decision**: No Go authentication service. Instrumentation targets are **business** and **review** only. Keycloak remains identity; Kong remains the only public edge. Story acceptance bullets that say “auth” emits JSON logs are superseded (spec Assumptions + constitution II).

**Rationale**: Constitution II/III and FR-017. Planning must not invent an auth Go module for telemetry parity.

**Alternatives considered**:

- Minimal Go auth sidecar “just for logs” — forbidden.
- Skip review instrumentation until later — story allows sequencing, but this feature’s FR requires both domain services.
