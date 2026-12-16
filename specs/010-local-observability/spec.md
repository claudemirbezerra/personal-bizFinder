# Feature Specification: Local Observability

**Feature Branch**: `010-local-observability`

**Created**: 2026-12-16

**Status**: Draft

**Input**: User description: "STORY-12 — Observabilidade (logs, metrics, traces). As a developer/operator, I want structured logs, metrics, and traces from the services, so I can diagnose errors, latency, and bottlenecks (search, cache, reviews) without guessing. Clarifications: structured JSON logs with request_id for business + review (Go domain services); Keycloak scraped via /metrics only; Kong provides correlation-id (X-Request-Id) + Prometheus plugin; no Go auth service. Acceptance validation is Docker Compose profile `obs` only; full obs stack on minikube is documented evolution after story 10. Runbook MUST include guidance to follow/monitor observability for services already running in minikube (port-forward, health/ready/metrics, correlation) without deploying the full obs stack there."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Bring up the local observability lab (Priority: P1)

A developer or operator starts the documented local observability profile alongside the usual lab stack. The metrics collector, visualization UI, trace collector, and trace UI all become reachable on their documented ports. The operator can open the visualization UI and confirm the domain services are being scraped for metrics.

**Why this priority**: Without a reproducible local observability stack, logs, metrics, and traces cannot be validated together. This is the acceptance environment for the feature.

**Independent Test**: From a clean machine with the lab prerequisites, start the observability profile with the documented command. Confirm the four observability components are up and reachable at the documented ports, and that the visualization UI lists the domain services as scrape targets.

**Acceptance Scenarios**:

1. **Given** the day-to-day lab stack can start, **When** the operator starts the documented observability profile, **Then** the metrics store, visualization UI, telemetry collector, and trace UI are running and reachable at the documented local ports.
2. **Given** the observability profile is up and the domain services are running, **When** the operator opens the visualization UI, **Then** provisioned overview dashboards are available and show request rate and latency for the domain services.
3. **Given** the observability profile is up, **When** the operator checks scrape health, **Then** each Go domain service metrics endpoint is being scraped successfully.

---

### User Story 2 - Correlate a failing or slow request end to end (Priority: P1)

An operator reproduces a request through the public edge. From the edge access log’s correlation identifier, the operator finds the matching structured log lines on the destination domain service and opens the matching request trace in the local trace UI. The operator can see latency and status without guessing which hop was slow.

**Why this priority**: Correlation across edge, logs, and traces is the core diagnosis outcome of the story. Metrics alone do not explain a single request.

**Independent Test**: Send one request through the public edge. Copy the correlation identifier from the edge access log. Confirm the destination domain service emitted a structured JSON log with that identifier and the expected request fields, and that a trace for that request appears in the local trace UI with the same identifier.

**Acceptance Scenarios**:

1. **Given** both domain services and the edge are running with the observability profile, **When** a request is sent through the edge, **Then** the edge records a correlation identifier and the destination Go domain service emits a structured JSON log that includes that same identifier plus method, path, status, and latency.
2. **Given** an authenticated write through the edge, **When** the destination service logs the request, **Then** the structured log includes the authenticated user identifier when present.
3. **Given** a request the edge forwarded completed at a domain service, **When** the operator searches the local trace UI by the correlation identifier, **Then** a destination-service trace is findable because that identifier was recorded as searchable trace metadata (not only because it may equal an opaque trace id).
4. **Given** a domain-service request that touches persistence, **When** the operator inspects that request’s trace, **Then** the trace shows both the HTTP handling span and the persistence work for that request.
5. **Given** the edge rejects a request before proxying (for example unauthenticated write or rate limit), **When** the operator looks for a destination domain-service structured log for that request, **Then** none is required; diagnosis stays on the edge access log and edge metrics.

---

### User Story 3 - Diagnose search, cache, and error hotspots from dashboards (Priority: P2)

An operator opens the provisioned dashboards and can see overall API health (request rate, errors, latency) and search/cache behavior (search latency and cache hit versus miss) without writing ad-hoc queries from scratch. Minimal local alert rules flag elevated error rate or high latency so the operator knows which signals matter.

**Why this priority**: Dashboards and minimal alerts turn raw metrics into a learning and diagnosis surface. They depend on the scrape path from Story 1 and complement per-request correlation from Story 2.

**Independent Test**: With traffic that includes search hits and misses, open the provisioned API overview and search/cache dashboards. Confirm request rate, latency, and cache hit/miss signals are visible. Confirm minimal local alert rules for error rate and high latency are loaded (notification delivery is out of scope).

**Acceptance Scenarios**:

1. **Given** the observability profile and domain services are running with traffic, **When** the operator opens the API overview dashboard, **Then** request rate, error rate, and latency percentiles are visible per domain service.
2. **Given** search traffic that exercises cache hits and misses on the business capability, **When** the operator opens the search and cache dashboard, **Then** search latency and cache hit versus miss counts are visible.
3. **Given** the metrics store is running with the documented local rules, **When** the operator inspects loaded alert rules, **Then** rules match the documented parameters (5xx error rate above 5% over 5 minutes; HTTP p95 above 1 second over 5 minutes for the edge and/or business service), and external notification routing is documented as future evolution only.

---

### User Story 4 - Follow the observability runbook (Compose and minikube) (Priority: P2)

A developer who was not part of the instrumentation work can follow a single runbook: bring up the Compose observability profile, open the visualization UI, and find a trace from a correlation identifier. The same runbook includes a section on how to follow or monitor observability for services already running on the local Kubernetes lab (for example port-forward to metrics, liveness, and readiness endpoints, and correlation via the edge identifier), and states clearly what Compose provides versus what is expected on the cluster without deploying the full observability stack there.

**Why this priority**: Repeatability and teaching value depend on documentation. Cluster follow-along guidance is required so operators are not blocked after the local cluster story, without expanding acceptance to a full in-cluster observability deploy.

**Independent Test**: Using only the observability runbook, start the Compose profile, open the visualization UI, and locate a trace from a correlation identifier. Confirm the runbook also documents how to monitor domain services already running on the local Kubernetes lab and what differs from Compose.

**Acceptance Scenarios**:

1. **Given** the observability runbook, **When** a developer follows the Compose bring-up steps, **Then** they can start the observability profile, open the visualization UI, and find a trace from a request correlation identifier without undocumented steps.
2. **Given** domain services already running on the local Kubernetes lab, **When** the developer reads the minikube follow-along section, **Then** the runbook explains how to reach metrics, liveness, and readiness endpoints (for example via port-forward), how to correlate with the edge request identifier, and what to expect versus the Compose observability profile.
3. **Given** the runbook’s evolution notes, **When** the developer reads them, **Then** a full observability stack on the local Kubernetes lab (operator-based metrics and in-cluster dashboards) is listed as documented evolution after the cluster deploy story, not as acceptance for this feature.

---

### Edge Cases

- Observability profile is off: the day-to-day lab still runs; metrics scrape, dashboards, and local traces are unavailable until the profile is started.
- Identity: exposes a metrics endpoint for scrape only; it does not emit domain-style structured request logs or participate in domain request traces.
- Edge: must assign or propagate a correlation identifier and expose its own metrics surface as part of this feature when not already configured; including the edge as a full participant in distributed traces is evolution. MVP correlation is the shared request identifier between edge access logs and destination service logs/traces (with the identifier also recorded as searchable trace metadata).
- Edge rejects before proxy (unauthenticated write, rate limit, and similar): there is no destination domain-service structured log for that request; correlation and diagnosis stay on the edge access log and edge metrics only. Success criteria that require destination logs apply only to requests the edge forwards.
- A dependency required for supported traffic is down (for business and review: the shared database): the readiness signal for that service fails while the liveness signal can still report the process as alive.
- An optional dependency used only for degraded-but-supported paths is down (cache fail-open; search index with catalog fallback): readiness MUST remain ready when the shared database is healthy, so the edge keeps routing. Degradation of those optional dependencies is reported via metrics and/or structured logs, not by failing readiness.
- Unauthenticated public read: structured logs omit or leave empty the user identifier field; correlation identifier, method, path, status, and latency still appear.
- Direct probes and metrics scrapes: `/health`, `/ready`, and `/metrics` still emit structured logs with all required keys; `request_id` is taken from `X-Request-Id` when sent, otherwise generated locally (no edge correlation required).
- Trace UI has no matching span: the runbook states how to verify the collector endpoint is reachable and that the destination service is exporting traces with the correlation identifier as searchable metadata; absence of a span is a failed diagnosis path, not silent success.
- Local Kubernetes lab without the Compose observability profile: operators use the runbook’s follow-along section only; this feature does not require deploying the full observability stack into the cluster for acceptance.
- Alert rules fire locally with no notification channel configured: rules are visible in the metrics store; external notification delivery remains documented evolution.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Operators MUST be able to start a local observability lab profile that brings up a metrics store, a visualization UI, a telemetry collector, and a trace UI together. Operator-facing UI ports (metrics UI, visualization UI, trace UI) MUST be documented. The telemetry collector’s ingest endpoint(s) MUST also be documented for service exporters, even when those endpoints are intended for lab-internal traffic rather than browser use.
- **FR-002**: Acceptance of this feature MUST be demonstrable on the Compose observability profile alone. Deploying the full observability stack onto the local Kubernetes lab MUST NOT be required for acceptance.
- **FR-003**: Both Go domain services (business and review) MUST emit one structured JSON log line per handled HTTP request using these exact field names (snake_case): `request_id`, `method`, `path`, `status` (HTTP status code as an integer), `latency_ms` (request duration as an integer number of milliseconds), and `user_id` (authenticated user identifier from `X-User-Id` when present). For unauthenticated requests, `user_id` MUST be omitted or set to an empty string; the other fields MUST still be present. For requests forwarded from the public edge, `request_id` MUST equal the edge correlation identifier (`X-Request-Id`). For all other handled HTTP requests (including `/health`, `/ready`, `/metrics`, and direct or port-forward calls that do not pass through the edge), `request_id` MUST be the incoming `X-Request-Id` when present, otherwise a locally generated identifier (for example a UUID) for that request.
- **FR-004**: This feature MUST ensure the public edge assigns or propagates a correlation request identifier to domain services (including any edge configuration needed if that behavior is not already present) so that edge access logs and domain service logs for the same forwarded request share that identifier.
- **FR-005**: Each Go domain service MUST expose an internal metrics endpoint that can be scraped by the local metrics store.
- **FR-006**: Scraped metrics MUST include RED-style signals (request rate, error rate, and duration distribution) for domain HTTP traffic. The public edge MUST also expose a scrapeable metrics surface as part of this feature when not already configured.
- **FR-007**: The business domain service MUST expose cache hit and cache miss counters so operators can diagnose search-path cache behavior.
- **FR-008**: Both Go domain services MUST export request traces to the local telemetry collector so that HTTP handling and persistence work for a request are visible in the local trace UI. The destination service MUST record the propagated correlation identifier as searchable trace metadata (for example a span attribute) so an operator can find that trace from the edge correlation identifier alone.
- **FR-009**: Local tracing MUST sample all requests so lab diagnosis does not depend on probabilistic sampling.
- **FR-010**: Identity MUST be scrapeable for metrics only. This feature MUST enable identity metrics in the local lab (Compose gateway profile and the Kubernetes Keycloak deployment when used) and MUST document the scrape target (for example Keycloak management endpoint `/metrics` on port 9000 after metrics are enabled). Identity MUST NOT be required to emit domain-style request traces from application instrumentation.
- **FR-011**: Including the edge as a full span in distributed traces MUST be documented as evolution. MVP MUST rely on the shared correlation identifier between edge and destination service, plus searchable correlation metadata on destination traces.
- **FR-012**: The visualization UI MUST ship with provisioned datasources for metrics and traces, plus at least two provisioned dashboards: an API overview (rate, errors, latency) and a search-and-cache view (search latency and cache hit versus miss).
- **FR-013**: Each Go domain service MUST keep a liveness endpoint at **`/health`** (process alive; MUST NOT check optional dependencies) and a readiness endpoint at **`/ready`** that reflects only dependencies required for supported traffic. For business and review, the shared database is required for readiness. Optional dependencies that already have degraded-but-supported behavior (cache fail-open; search index with catalog fallback) MUST NOT fail readiness when the shared database is healthy; their degradation MUST be reported separately via metrics and/or structured logs so Kong does not stop routing while those supported degraded paths remain available.
- **FR-013a**: The local Kubernetes lab chart for domain services MUST wire **liveness** to `/health` and **readiness** to `/ready` as separate probe paths. A single shared probe path for both (as in the current Helm templates) MUST NOT remain after this feature; otherwise readiness semantics cannot be enforced without breaking liveness (SC-006).
- **FR-013b**: Domain service HTTP servers MUST start listening and MUST answer `/health` without a successful Postgres ping at process startup. Today both services call `postgres.Setup()` (with `Ping`) before `Listen`, which prevents SC-006 when Postgres is down. This feature MUST change startup so Postgres connectivity is evaluated by `/ready` and request handlers, not as a hard gate that prevents the process from serving liveness.
- **FR-014**: The local metrics store MUST load minimal alert rules with documented parameters for acceptance. Default local values: 5xx error rate above 5% over a 5-minute window, and HTTP latency p95 above 1 second over a 5-minute window, evaluated for the public edge and/or the business domain service. Error classification for these rules is 5xx (server errors), not all non-2xx. External notification routing MUST be documented as evolution only.
- **FR-015**: An observability runbook MUST document how to start the Compose observability profile, open the visualization UI, and find a trace from a correlation identifier (including how that identifier is searched in the trace UI).
- **FR-016**: The same runbook MUST include a section on monitoring domain services already running on the local Kubernetes lab (reaching metrics, liveness, and readiness endpoints, and correlating via the edge request identifier), and MUST state what Compose provides versus what is expected on the cluster without deploying the full observability stack there.
- **FR-017**: There MUST be no Go authentication service introduced for logging, metrics, or tracing. Domain instrumentation applies only to the business and review Go services.

### Key Entities

- **Correlation identifier**: The request-scoped identifier assigned or propagated at the edge and carried into domain service logs and searchable trace metadata so one forwarded request can be found across components.
- **Structured request log**: A machine-readable JSON log record for one handled HTTP request with fields `request_id`, `method`, `path`, `status`, `latency_ms`, and optional `user_id`.
- **Domain metrics scrape target**: A per-service metrics surface exposing RED signals and, for business, cache hit/miss counts, intended for internal scrape only.
- **Request trace**: A per-request timing tree covering HTTP handling and persistence work on a domain service, exportable to the local collector and viewable in the local trace UI.
- **Observability profile**: The optional local lab profile that runs the metrics store, visualization UI, telemetry collector, and trace UI without changing the default day-to-day path.
- **Readiness signal**: A per-service signal that reports whether dependencies required for supported traffic are usable, distinct from process liveness and from optional-dependency degradation signals.
- **Provisioned dashboard**: A versioned visualization layout (API overview; search and cache) available when the observability profile starts, without manual UI setup.
- **Local alert rule**: A metrics-store rule with documented threshold, window, and 5xx classification that flags elevated error rate or high p95 latency in the lab; delivery to external channels is out of scope.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can bring up the local observability lab with one documented profile start and reach the metrics UI, visualization UI, and trace UI within five minutes on a machine that already runs the day-to-day lab. The collector ingest endpoint used by services is documented in the same bring-up material.
- **SC-002**: For 100% of requests the public edge successfully forwards to a domain service during acceptance, the destination domain service’s structured log includes the same correlation identifier recorded in the edge access log. Requests rejected by the edge before proxy are out of scope for this destination-log criterion.
- **SC-003**: After generating representative traffic, an operator can open the provisioned overview dashboard and read current request rate and latency for both domain services without writing a custom query.
- **SC-004**: For a request the edge successfully forwards and completes at a domain service, an operator can locate that destination-service trace in the local trace UI using the edge correlation identifier within two minutes, following only the runbook.
- **SC-005**: With search traffic that produces both cache hits and misses, the search-and-cache dashboard shows both hit and miss activity so an operator can tell whether the cache path is working without inspecting code.
- **SC-006**: While a domain service process is running, when the shared database becomes unavailable, the readiness check fails while the liveness check (`/health`) still succeeds. When only an optional dependency (cache or search index) is unavailable and the shared database is healthy, readiness stays ready and degradation remains visible via metrics and/or logs. A Postgres outage at pod start MUST leave the process listening with failing `/ready` (not exiting before HTTP bind), per FR-013b.
- **SC-007**: A developer new to the lab can complete the Compose bring-up and “find a trace from correlation id” path using only the observability runbook, and can find documented steps for following metrics and health on services already running in the local Kubernetes lab without deploying a full in-cluster observability stack.
- **SC-008**: Loaded local alert rules match the documented parameters (5xx error-rate threshold, p95 latency threshold, and 5-minute evaluation window) so acceptance can verify the rule definitions, not only that “some” alerts exist.

## Assumptions

- Source story: `stories/12-observability.md` (STORY-12). Story acceptance text that mentions an “auth” Go service emitting JSON logs is superseded by the constitution and by user clarification: instrumentation targets are **business** and **review** only. There is no Go auth service.
- Story mentions of a legacy HTTP router are treated as outdated relative to the live codebase; this specification stays capability-focused. Implementation planning may record the existing structured-logging and HTTP stack standards from the constitution.
- Local lab choices for this feature (recorded for planning, not as stakeholder success wording): Docker Compose profile `obs`; Prometheus as metrics store; Grafana as visualization UI; OpenTelemetry Collector as telemetry collector; Jaeger all-in-one as local trace UI; AlwaysOn sampling in local; documented example operator UI ports Grafana `3000`, Prometheus `9090`, Jaeger UI `16686`; documented collector ingest examples OTLP gRPC `4317` and OTLP HTTP `4318` (lab-internal for exporters; still required in the runbook).
- Edge correlation and edge metrics are **in scope for this feature**, not assumed already configured. Current gateway config does not ship `correlation-id` or Prometheus plugins; planning MUST include the gateway changes needed for FR-004 and FR-006, and MUST verify the correlation header actually reaches upstream services.
- Identity (Keycloak) does **not** ship with metrics enabled in the current lab (`KC_HEALTH_ENABLED` only). This feature MUST enable Keycloak metrics (for example `KC_METRICS_ENABLED`) in Compose and Kubernetes lab manifests and scrape the documented management `/metrics` target (port 9000 in current layouts). No Go OTel tracing for Keycloak.
- Full observability on minikube / Prometheus Operator remains documented evolution after the local cluster deploy story; this feature only adds Compose acceptance plus runbook guidance for monitoring services already on minikube.
- Alertmanager, Slack, Loki, and paid cloud observability are out of scope for acceptance. Default local alert parameters are recorded in FR-014 so planning does not invent conflicting thresholds.
- Redis cache hit/miss metrics assume the search cache path from prior cache work is present or land together with that path; if cache is absent in a given environment, those series may stay at zero without failing the rest of observability acceptance. Cache unavailability MUST NOT fail readiness (aligns with fail-open in `specs/004-redis-search-cache`). Search-index unavailability MUST NOT fail readiness when catalog fallback remains available (aligns with `specs/003-cdc-business-search`).
- `/health` already exists on domain services; this feature adds `/ready` semantics gated on required dependencies only (shared database for domain services).
- Paid cloud observability products are not an MVP gate (constitution: free/local lab preference).
- Named lab stack terms in Input and Assumptions are intentional planning anchors; stakeholder Functional Requirements and Success Criteria stay capability-oriented.
