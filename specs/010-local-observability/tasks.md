---
description: "Task list for local observability (logs, metrics, traces) on Compose profile obs"
---

# Tasks: Local Observability

**Input**: Design documents from `/specs/010-local-observability/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: Constitution V and plan.md require unit coverage for new probe/telemetry behavior. Extend `business-bizfinder/cmd/api_test.go` and `review-bizfinder/cmd/api_test.go` (and business cache tests where named). Write assertions so they fail before the matching implementation. Operator proof is [quickstart.md](./quickstart.md) on Compose `--profile obs`. Do not deploy Prometheus Operator / Grafana into minikube for acceptance. No Go auth service.

**Organization**: Phases follow spec.md US1→US4. Paths are relative to the repo root. Domain instrumentation targets are **business-bizfinder** and **review-bizfinder** only (Fiber + `log/slog`, not chi/zap). Kong stays edge; Keycloak stays identity (metrics scrape only).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md
- Include exact file paths in descriptions

## Path Conventions

- Compose + obs config: `infra/docker-compose.yml`, `infra/observability/`
- Edge / identity: `infra/kong/kong.yml`, `infra/k8s/bizfinder/templates/keycloak.yaml`
- Helm probes: `infra/k8s/bizfinder/values.yaml`, `templates/business.yaml`, `templates/review.yaml`
- Go domain: `business-bizfinder/cmd/`, `review-bizfinder/cmd/`, `business-bizfinder/internal/`

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Observability config tree the Compose `obs` profile will mount

- [X] T001 Create `infra/observability/` with empty/stub files: `prometheus.yml`, `alerts.yml`, `otel-collector-config.yaml`, `grafana/provisioning/datasources/datasources.yml`, `grafana/provisioning/dashboards/dashboards.yml`, and placeholder JSON under `infra/observability/grafana/dashboards/` for **API Overview** and **Search & Cache** (contracts/compose-obs-stack.md; plan.md structure)
- [X] T002 [P] Add a one-line pointer in `infra/observability/README.md` that the full runbook lands in US4 (T032–T033; T034 for the k8s cross-link); list planned operator ports Grafana `3000`, Prometheus `9090`, Jaeger `16686`, OTLP gRPC `4317`, OTLP HTTP `4318`

**Checkpoint**: `infra/observability/` exists and is ready for Compose mounts

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Optional Compose `obs` stack, edge/identity scrape enablement, and domain startup/probe semantics every story relies on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### Tests for foundational probes ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T003 [P] Extend `business-bizfinder/cmd/api_test.go` so `GET /health` still returns HTTP 200 / body `OK` without requiring Postgres, and add a failing assertion that `GET /ready` exists and returns non-ready when the DB pool is unavailable (FR-013, FR-013b, SC-006)
- [ ] T004 [P] Extend `review-bizfinder/cmd/api_test.go` with the same `/health` vs `/ready` rules as T003

### Implementation

- [ ] T005 In `infra/docker-compose.yml`, add four services under `profiles: ["obs"]`: `prometheus` (UI `9090`, mount `./observability/prometheus.yml` and `./observability/alerts.yml`), `grafana` (UI `3000`, mount Grafana provisioning + dashboards), `otel-collector` (OTLP gRPC `4317` / HTTP `4318`, mount `./observability/otel-collector-config.yaml`), and `jaeger` all-in-one (UI `16686`). Day-to-day `deps` / `gateway` paths must stay unchanged when `obs` is off (FR-001, FR-002, research R1)
- [ ] T006 [P] In `infra/docker-compose.yml` on the `keycloak` gateway service, set `KC_METRICS_ENABLED: "true"` (keep `KC_HEALTH_ENABLED`). In `infra/k8s/bizfinder/templates/keycloak.yaml`, add the same env. Document scrape as management `/metrics` on port `9000` in comments only if needed; full scrape config is T012 (FR-010, research R7)
- [ ] T007 In `infra/kong/kong.yml`, enable plugins `correlation-id` (header `X-Request-Id`, generate when missing, propagate/echo) and `prometheus`. In `infra/docker-compose.yml` on `kong`, set `KONG_STATUS_LISTEN` (e.g. `0.0.0.0:8100`) and publish host port `8100` for status `/metrics` scrape. Also configure Compose and Helm Kong **proxy access logs** so the same `X-Request-Id` sent upstream is recorded in the access log operators read (custom log format / `KONG_PROXY_ACCESS_LOG` — the correlation-id plugin alone does not add it to the default format). Do not add Kong OpenTelemetry plugin (FR-004, FR-006, FR-011, research R3/R7)
- [ ] T008 [P] In `business-bizfinder/cmd/api.go`, switch default `slog` to `slog.NewJSONHandler` (keep level options). Change `startHttp` so Fiber binds and serves `/health` without a successful `postgres.Setup()`/`Ping` first; evaluate Postgres on `GET /ready` and on handlers that need the pool (FR-013b). Start only after T003 fails for missing `/ready`
- [ ] T009 [P] Apply the same JSON `slog` + lazy-DB + `GET /ready` changes in `review-bizfinder/cmd/api.go` under the same rules as T008. Start only after T004 fails
- [ ] T010 In `infra/k8s/bizfinder/values.yaml`, replace the single `probe.readyPath` with `probe.livePath: /health` and `probe.readyPath: /ready`. Update `infra/k8s/bizfinder/templates/business.yaml` and `infra/k8s/bizfinder/templates/review.yaml` so liveness uses `livePath` and readiness uses `readyPath` (FR-013a). Do not leave one shared path for both probes

**Checkpoint**: `docker compose --env-file ../.env --profile obs config` shows four obs services; Kong has correlation + prometheus + access-log `X-Request-Id`; Keycloak metrics enabled; both Go modules answer `/health` without Postgres and expose `/ready`; Helm probes are split

---

## Phase 3: User Story 1 - Bring up the local observability lab (Priority: P1) 🎯 MVP

**Goal**: Operator starts Compose profile `obs`; Prometheus, Grafana, OTel Collector, and Jaeger are reachable; domain `/metrics` targets are scraped; provisioned API Overview shows rate/latency

**Independent Test**: From `infra/`, `docker compose --env-file ../.env --profile obs up -d` brings up the four components at Grafana `http://localhost:3000`, Prometheus `http://localhost:9090`, Jaeger `http://localhost:16686`, with Collector ingest documented as OTLP `4317`/`4318`. With gateway domain services up, Prometheus targets for business and review are **UP**, and Grafana shows provisioned **API Overview** with request rate and latency (spec US1; quickstart §1)

### Implementation for User Story 1

- [ ] T011 [P] [US1] Fill `infra/observability/prometheus.yml` to scrape Compose network targets: business `/metrics`, review `/metrics`, Kong status `/metrics` (port from T007), and Keycloak management `/metrics` on `9000`. Load rule files from `alerts.yml` (rules body can stay minimal until US3). Keep scrape intervals suitable for a lab (contracts/compose-obs-stack.md)
- [ ] T012 [P] [US1] Fill `infra/observability/otel-collector-config.yaml` to receive OTLP (gRPC/HTTP) and export traces to the Jaeger all-in-one service on the Compose network (research R5). Services do not need to export yet (US2)
- [ ] T013 [P] [US1] In `business-bizfinder/cmd/api.go`, add Fiber middleware (not chi) that records RED Prometheus signals for domain HTTP traffic (request counters with status labels suitable for error ratio, duration histogram for percentiles). Keep existing `GET /metrics` via `promhttp`. Do not add cache hit/miss series here (US3) (FR-005, FR-006, research R4)
- [ ] T014 [P] [US1] Add the same RED Fiber middleware pattern in `review-bizfinder/cmd/api.go` (FR-005, FR-006)
- [ ] T015 [US1] Provision Grafana in `infra/observability/grafana/provisioning/datasources/datasources.yml` with Prometheus → local Prometheus and Jaeger → local Jaeger. Provision dashboard provider pointing at mounted dashboards. Ship **API Overview** JSON under `infra/observability/grafana/dashboards/` showing request rate, errors, and latency for business and review (FR-012, SC-003). Search & Cache dashboard content can remain a stub until US3
- [ ] T016 [US1] On Compose `business` and `review` services in `infra/docker-compose.yml`, add env placeholders for later tracing (`OTEL_EXPORTER_OTLP_ENDPOINT=otel-collector:4317` or equivalent) so US2 exporters work without Compose rework; do not require traces for this story’s checkpoint
- [ ] T017 [US1] Run `docker compose --env-file ../.env --profile obs up -d` from `infra/` with gateway services available and confirm the US1 independent test (four UIs reachable within five minutes; domain scrape **UP**; API Overview visible). Fix ports/mounts/scrape jobs until it passes (SC-001)

**Checkpoint**: Obs lab is reproducible; domain RED metrics scrape; API Overview is provisioned

---

## Phase 4: User Story 2 - Correlate a failing or slow request end to end (Priority: P1)

**Goal**: From Kong’s `X-Request-Id`, find matching structured JSON logs on the destination domain service and the matching AlwaysOn trace in Jaeger (with searchable `request_id` and HTTP + DB spans)

**Independent Test**: Send one request through Kong (`http://localhost:8000/...`). Copy correlation id from Kong access log. Destination service JSON log includes the same `request_id` plus `method`, `path`, `status`, `latency_ms`. Jaeger search by attribute `request_id` finds the trace; HTTP span present; persistence child span when DB was touched. Edge reject before proxy needs no destination log (spec US2; quickstart §2)

### Tests for User Story 2 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T018 [P] [US2] Extend `business-bizfinder/cmd/api_test.go` so a handled request’s JSON log includes exact keys `request_id`, `method`, `path`, `status` (int), `latency_ms` (int); `user_id` present when `X-User-Id` is set and omitted/empty when absent; `request_id` equals incoming `X-Request-Id` when provided (FR-003). Assertions must fail until T020 completes the field set
- [ ] T019 [P] [US2] Extend `review-bizfinder/cmd/api_test.go` with the same structured-log field assertions as T018

### Implementation for User Story 2

- [ ] T020 [P] [US2] In `business-bizfinder/cmd/api.go`, extend Fiber `requestLog` so every handled request (including `/health`, `/ready`, `/metrics`) emits one JSON line with FR-003 keys. Read `request_id` from `X-Request-Id` or generate a UUID; read optional `user_id` from `X-User-Id`; keep optional `pod` when `POD_NAME` is set. Start after T018 fails (research R2)
- [ ] T021 [P] [US2] Apply the same structured request-log rules in `review-bizfinder/cmd/api.go`. Start after T019 fails
- [ ] T022 [P] [US2] Add OpenTelemetry Go SDK + OTLP exporter dependencies to `business-bizfinder/go.mod`. Instrument HTTP with Fiber OTel middleware (custom or `gofiber/contrib/otelfiber`) using unconditional AlwaysOn / AlwaysSample — do **not** use ParentBased(AlwaysOn), which drops spans when an incoming `traceparent` is unsampled. Set searchable span attribute `request_id` from the correlation id. Export to `OTEL_EXPORTER_OTLP_ENDPOINT` (FR-008, FR-009, research R5). No Datadog requirement for local acceptance
- [ ] T023 [P] [US2] Mirror OTel HTTP instrumentation in `review-bizfinder` (`go.mod` + `cmd/api.go`) under the same unconditional AlwaysOn + `request_id` attribute rules as T022
- [ ] T024 [US2] Wire persistence child spans for DB work in `business-bizfinder` (prefer `otelsql` or equivalent light instrumentation on the shared `database/sql` pool) so a request that touches Postgres shows HTTP + persistence spans in Jaeger (FR-008)
- [ ] T025 [US2] Wire the same persistence child-span approach in `review-bizfinder` for DB work on the request path
- [ ] T026 [US2] With gateway + domain + `obs` running, execute quickstart §2: one public read through Kong; match Kong correlation id → destination JSON `request_id` → Jaeger search by `request_id`. Confirm edge-reject paths need no destination log. Fix exporter endpoint, sampling, or attribute naming until SC-002 and SC-004 hold

**Checkpoint**: Edge ↔ log ↔ trace correlation works on Compose; both domain services emit FR-003 JSON logs and AlwaysOn OTLP traces

---

## Phase 5: User Story 3 - Diagnose search, cache, and error hotspots from dashboards (Priority: P2)

**Goal**: Provisioned dashboards show API health and search/cache hit vs miss; Prometheus loads FR-014 alert rules (no Alertmanager)

**Independent Test**: With search traffic that produces cache hit and miss, open **API Overview** and **Search & Cache**; see RPS/latency and hit/miss. In Prometheus Alerts/rules API, loaded rules match 5xx error rate > 5% over 5m and HTTP p95 > 1s over 5m for Kong and/or business (spec US3; quickstart §3–§4; SC-005, SC-008)

### Tests for User Story 3 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [ ] T027 [US3] Extend business cache/search tests (prefer existing patterns under `business-bizfinder/internal/business/` or `cmd/api_test.go`) so a cache hit increments `business_cache_hit_total` and a miss increments `business_cache_miss_total`. Assertions must fail until T028 registers and increments the counters (FR-007, contracts/domain-telemetry.md)

### Implementation for User Story 3

- [ ] T028 [US3] In `business-bizfinder`, register Prometheus counters `business_cache_hit_total` and `business_cache_miss_total` and increment them on the search/detail cache path (where `cache_result=hit|miss` is logged today). Keep `business_search_requests_total{backend=...}`. Series may stay at zero when Redis is disabled without failing other obs acceptance (FR-007, research R4)
- [ ] T029 [P] [US3] Complete **Search & Cache** dashboard JSON under `infra/observability/grafana/dashboards/` for search latency and cache hit vs miss panels; ensure Grafana provisioning loads it beside API Overview (FR-012, SC-005)
- [ ] T030 [P] [US3] Fill `infra/observability/alerts.yml` with local rules: 5xx error rate > 5% over 5 minutes (5xx only, not all non-2xx), and HTTP p95 > 1s over 5 minutes, evaluated for Kong and/or business. Comment that Alertmanager/Slack/notification routing is evolution only (FR-014, SC-008)
- [ ] T031 [US3] Generate search traffic with hit and miss; confirm Search & Cache panels and that Prometheus has loaded the FR-014 rules. Adjust metric names in dashboards/rules to match the RED and cache series from T013/T028 until the independent test passes

**Checkpoint**: Dashboards and alert rule definitions are acceptance-checkable without notification channels

---

## Phase 6: User Story 4 - Follow the observability runbook (Compose and minikube) (Priority: P2)

**Goal**: One runbook covers Compose bring-up, finding a trace by correlation id, and minikube follow-along without deploying the full obs stack into the cluster

**Independent Test**: Using only the runbook, start `obs`, open Grafana, and find a trace from a correlation id. Minikube section documents port-forward to `/metrics`, `/health`, `/ready`, correlation via Kong `X-Request-Id`, Compose vs cluster expectations, and evolution (Prometheus Operator after local cluster deploy) — not acceptance (spec US4; quickstart §6; SC-007)

### Implementation for User Story 4

- [ ] T032 [US4] Expand `infra/observability/README.md` into the observability runbook: `docker compose --env-file ../.env --profile obs up -d` from `infra/`; UI URLs (Grafana `3000`, Prometheus `9090`, Jaeger `16686`); Collector ingest `4317`/`4318`; scrape health check; how to copy `X-Request-Id` from Kong **access logs** (format from T007) and search Jaeger by attribute `request_id`; FR-013b cold-start drill with Postgres down using `--no-deps` (Compose still gates on `db` health — see quickstart §5); note that absence of a span means failed diagnosis (verify collector reachability / exporter), not silent success (FR-015)
- [ ] T033 [P] [US4] In the same runbook, add a **minikube follow-along** section: port-forward domain Services and curl `/metrics`, `/health`, `/ready`; correlate via Kong logs/`X-Request-Id`; state that Compose provides Prometheus/Grafana/Jaeger while cluster-without-obs-stack is probe/metrics port-forward + correlation only; evolution note that full in-cluster obs (operator-based metrics, in-cluster dashboards) comes after the local cluster deploy story — not this feature’s acceptance (FR-016, FR-002)
- [ ] T034 [P] [US4] Cross-link the runbook from `infra/k8s/README.md` (short pointer to `infra/observability/README.md` minikube section). Do not add Prometheus Operator manifests

**Checkpoint**: A new developer can complete Compose bring-up + find-trace and read minikube follow-along from the runbook alone

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Align docs with contracts and prove the full quickstart path

- [ ] T035 [P] Ensure root or infra docs that mention observability point at `infra/observability/README.md` and Compose `--profile obs` (update `README.md` only if it already discusses metrics/logs/traces; do not invent a large new top-level section)
- [ ] T036 Run `go test` for the touched packages in `business-bizfinder` and `review-bizfinder` (at least `./cmd`, plus business cache/search packages touched by T027/T028). Confirm FR-003 log keys, `/health` vs `/ready`, and cache counter assertions pass
- [ ] T037 Execute `specs/010-local-observability/quickstart.md` end-to-end on Compose (bring-up, correlate, dashboards, alert rules loaded, health vs ready drill). If a documented command or port is wrong, fix the runbook and/or quickstart. Do not require minikube obs stack; minikube section is documentation-only

**Checkpoint**: Quickstart path is green; unit smoke green; acceptance remains Compose `obs` only

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Setup — **BLOCKS** all user stories
- **User Story 1 (Phase 3)**: Depends on Foundational — MVP
- **User Story 2 (Phase 4)**: Depends on Foundational; needs Kong correlation (T007) and `obs` Collector/Jaeger (T005/T012). Benefits from US1 scrape/env wiring (T016) but is independently testable via log+trace once stack is up
- **User Story 3 (Phase 5)**: Depends on Foundational + US1 RED scrape path (T013/T014) and Grafana provisioning (T015); cache counters are business-only
- **User Story 4 (Phase 6)**: Depends on US1–US2 paths existing so the runbook’s find-trace steps are real; can draft prose earlier but validate after US2
- **Polish (Phase 7)**: Depends on the stories you intend to prove (full acceptance → US1–US4)

### User Story Dependencies

- **User Story 1 (P1)**: After Foundational — no other story. MVP = obs stack + scrape + API Overview
- **User Story 2 (P1)**: After Foundational (+ Kong/Keycloak enablement from Phase 2). Independent of Search & Cache dashboard and alert rules
- **User Story 3 (P2)**: After US1 metrics/dashboards foundation; cache counters only on business
- **User Story 4 (P2)**: Documentation; validate find-trace after US2; minikube section does not wait on in-cluster obs

### Within Each User Story

- Tests (where present) are written and failing before implementation
- Middleware/config before operator proof tasks
- Story checkpoint before raising priority to the next story when staffing is sequential

### Parallel Opportunities

- T001 then T002; T003 ∥ T004; T006 ∥ T007 once Compose skeleton exists; T008 ∥ T009 after their tests fail
- After Foundational: US1 RED middleware T013 ∥ T014; Prometheus/OTel/Grafana config T011 ∥ T012 ∥ T015
- US2: T018 ∥ T019; T020 ∥ T021; T022 ∥ T023; then DB spans T024 ∥ T025
- US3: T029 ∥ T030 after T028 (or in parallel with dashboard JSON that references agreed series names)
- US4: T033 ∥ T034 after T032 outline exists
- Polish: T035 ∥ T036 before full T037 operator pass

---

## Parallel Example: User Story 1

```text
Task: "T011 Fill infra/observability/prometheus.yml scrape jobs"
Task: "T012 Fill infra/observability/otel-collector-config.yaml"
Task: "T013 RED Fiber middleware in business-bizfinder/cmd/api.go"
Task: "T014 RED Fiber middleware in review-bizfinder/cmd/api.go"
```

## Parallel Example: User Story 2

```text
Task: "T018 Structured-log assertions in business-bizfinder/cmd/api_test.go"
Task: "T019 Structured-log assertions in review-bizfinder/cmd/api_test.go"
Task: "T022 OTel HTTP AlwaysOn in business-bizfinder"
Task: "T023 OTel HTTP AlwaysOn in review-bizfinder"
```

## Parallel Example: User Story 3

```text
Task: "T029 Search & Cache Grafana dashboard JSON"
Task: "T030 Prometheus alerts.yml FR-014 rules"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (Compose `obs`, Kong/Keycloak enablement, `/ready` + probe split)
3. Complete Phase 3: User Story 1 (scrape + API Overview)
4. **STOP and VALIDATE**: four UIs up; domain targets **UP**; overview shows rate/latency

### Incremental Delivery

1. Setup + Foundational → obs containers and probe semantics ready
2. User Story 1 → local obs lab MVP
3. User Story 2 → correlate request across Kong log, domain JSON log, and Jaeger
4. User Story 3 → Search & Cache + alert rules loaded
5. User Story 4 → runbook (Compose + minikube follow-along)
6. Polish → unit smoke + full quickstart

### Parallel Team Strategy

1. Finish Setup + Foundational together
2. Then: Developer A on US1 (Compose/Prometheus/Grafana), Developer B on US2 Go instrumentation (logs/traces) once T007/T008/T009 landed
3. US3 after RED series names are stable
4. US4 can draft the runbook in parallel with US3 validation

---

## Notes

- [P] tasks = different files, no incomplete dependencies
- [Story] label maps task to US1–US4 for traceability
- Fiber + `log/slog` only; do not introduce chi, zap, or a Go auth service
- Redis/ES must not fail `/ready` while Postgres is healthy
- Kong OTel plugin, Alertmanager, Loki, and paid APM are evolution — not acceptance
- Full obs stack on minikube is documentation/evolution only
- Commit after each task or logical group
- Stop at any checkpoint to validate the story independently
