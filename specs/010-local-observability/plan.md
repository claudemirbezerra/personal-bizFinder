# Implementation Plan: Local Observability

**Branch**: `010-local-observability` | **Date**: 2026-12-16 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/010-local-observability/spec.md` (STORY-12)

## Summary

Make diagnosis reproducible on the local lab: Compose profile `obs` runs Prometheus, Grafana, OpenTelemetry Collector, and Jaeger; business and review emit JSON request logs with `request_id`, expose RED (and business cache hit/miss) on `/metrics`, and export AlwaysOn OTLP traces with searchable `request_id`. Kong gains `correlation-id` (`X-Request-Id`) and the Prometheus plugin; Keycloak exposes management `/metrics` only. `/health` stays liveness; `/ready` gates on Postgres; Helm probes split; process listens even if Postgres is down at start. Acceptance is Compose `obs` plus a runbook that also covers minikube follow-along without an in-cluster obs stack.

## Technical Context

**Language/Version**: Go (modules `business-bizfinder`, `review-bizfinder`, current toolchain). Infra YAML for Compose, Kong declarative config, Helm, Prometheus, Grafana provisioning, OTel Collector, Jaeger.

**Primary Dependencies**: Fiber (existing); `log/slog` JSON; `prometheus/client_golang` + `promhttp` (existing `/metrics`); OpenTelemetry Go SDK + OTLP exporter; Fiber OTel middleware (custom or `gofiber/contrib/otelfiber`); `otelsql` (or equivalent) for DB spans; Kong 3.9 plugins `correlation-id` + `prometheus`; Keycloak `KC_METRICS_ENABLED`; Compose images for Prometheus, Grafana, otel/opentelemetry-collector, Jaeger all-in-one.

**Storage**: No new application tables. Telemetry is ephemeral in local containers (Prometheus TSDB, Jaeger in-memory/all-in-one defaults). Postgres remains the readiness dependency for domain services.

**Testing**: Unit tests for request-log field shape, `/ready` vs `/health`, cache counters, and middleware behavior (extend existing `cmd/api_test.go` patterns). Integration/e2e where HTTP + Postgres already use testcontainers. Operator proof is [quickstart.md](./quickstart.md) on Compose `--profile obs` (bring-up, scrape, correlate log+trace, dashboards, alert rules loaded). No requirement for in-cluster Prometheus Operator in CI.

**Target Platform**: Developer machine. Daily path remains Compose deps + optional gateway. Acceptance: Compose with profile `obs`. Minikube: documentation/port-forward only for this feature.

**Project Type**: Cross-cutting observability + local DevOps. Touches both Go domain services, Kong, Keycloak env, Compose, Helm probes, and infra docs. No new Go domain service, no Go auth service, no frontend change.

**Performance Goals**: Lab scale. AlwaysOn sampling locally. No new latency SLO beyond FR-014 alert thresholds used for learning (p95 > 1s / 5xx rate > 5% over 5m).

**Constraints**: Constitution boundaries (Fiber not chi; slog not zap; Keycloak + Kong; no Go auth). Obs profile optional. Redis/ES must not fail readiness. Kong OTel plugin and Alertmanager are evolution. Paid cloud APM is not an MVP gate. Story “chi middleware” wording is superseded by live Fiber + constitution IV.

**Scale/Scope**: Two Go services instrumented; one Compose profile (4 containers); Kong + Keycloak scrape enablement; two Grafana dashboards; minimal Prometheus rules; one runbook; Helm probe/path and lazy DB startup fixes.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Compose `obs` is free/local. No paid APM, EKS, or cloud observability as acceptance. Alertmanager/Slack/Loki documented as evolution |
| II Architecture boundaries | PASS | No new Go service. Instrumentation only on `business-bizfinder` and `review-bizfinder`. Kong stays edge; Keycloak stays identity (metrics scrape only). No Go auth service (FR-017 / R10) |
| III Trust edge / writes | PASS | No change to JWT/`X-User-Id` rules. Correlation header is additive. Services still trust `X-User-Id` for mutations; logs may record it when present |
| IV Match existing service patterns | PASS | Fiber + Cobra + slog remain. Metrics stay on Fiber middleware + `client_golang`, not chi. `/health` kept; `/ready` added. Datadog TODOs give way to OTel for local traces without reintroducing a second HTTP stack |
| V Tests and incremental delivery | PASS | Unit/integration tests for new telemetry and probe behavior; Compose profile matches constitution V; cluster full obs stack deferred |
| Stories / Spec Kit | PASS | Spec 010 refines STORY-12; research records chi/zap/auth-Go supersessions so story legacy text does not drive implementation |

**Post–Phase 1 re-check**: PASS. Contracts keep Compose-only acceptance, Fiber+slog, Kong correlation + Prometheus plugin, Keycloak metrics-only, AlwaysOn OTLP, separate `/health`/`/ready`, and minikube follow-along as docs. Complexity Tracking is empty — obs containers are the constitution’s named profile, not a boundary violation.

## Project Structure

### Documentation (this feature)

```text
specs/010-local-observability/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── compose-obs-stack.md       # profile, ports, scrape, alerts, dashboards
│   ├── domain-telemetry.md        # logs, /metrics series, traces, /health|/ready
│   └── edge-identity-telemetry.md # Kong correlation/prometheus; Keycloak /metrics
└── tasks.md                       # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/docker-compose.yml                 # profiles: ["obs"] for prometheus, grafana, otel-collector, jaeger
infra/observability/                     # prometheus.yml, alert rules, otel-collector config
infra/observability/grafana/             # provisioning datasources + dashboards
infra/observability/README.md            # runbook (Compose + minikube follow-along)
infra/kong/kong.yml                      # correlation-id + prometheus plugins
infra/k8s/bizfinder/values.yaml          # probe.livePath / probe.readyPath (or equivalent split)
infra/k8s/bizfinder/templates/business.yaml
infra/k8s/bizfinder/templates/review.yaml
infra/k8s/bizfinder/templates/keycloak.yaml  # KC_METRICS_ENABLED
infra/k8s/README.md                      # cross-link to observability runbook (minikube section)

business-bizfinder/
├── cmd/api.go                           # JSON slog; request fields; /ready; lazy DB; OTel + RED middleware
├── cmd/api_test.go
├── internal/…                           # cache hit/miss counters; DB span wiring
└── go.mod                               # otel + otelsql (as needed)

review-bizfinder/
├── cmd/api.go                           # same telemetry pattern as business
├── cmd/api_test.go
└── go.mod
```

**Structure Decision**: Observability config lives under `infra/observability/` and is mounted only by the `obs` profile (research R1, R8, R9). Domain instrumentation stays inside each service’s `cmd` + small internal helpers, mirroring existing Fiber middleware and `promhttp` (research R2–R6). Kong and Keycloak changes stay in the existing declarative/Helm sources (research R3, R7). No `services/<name>/` layout and no chi.

## Complexity Tracking

None. The four `obs` containers and OTel dependencies are the constitution’s prescribed local observability path, not a new domain boundary.
