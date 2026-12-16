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
3. **Given** a request through the edge completed, **When** the operator searches the local trace UI by the correlation identifier, **Then** a trace for the destination domain service is visible and includes that same identifier.
4. **Given** a domain-service request that touches persistence, **When** the operator inspects that request’s trace, **Then** the trace shows both the HTTP handling span and the persistence work for that request.

---

### User Story 3 - Diagnose search, cache, and error hotspots from dashboards (Priority: P2)

An operator opens the provisioned dashboards and can see overall API health (request rate, errors, latency) and search/cache behavior (search latency and cache hit versus miss) without writing ad-hoc queries from scratch. Minimal local alert rules flag elevated error rate or high latency so the operator knows which signals matter.

**Why this priority**: Dashboards and minimal alerts turn raw metrics into a learning and diagnosis surface. They depend on the scrape path from Story 1 and complement per-request correlation from Story 2.

**Independent Test**: With traffic that includes search hits and misses, open the provisioned API overview and search/cache dashboards. Confirm request rate, latency, and cache hit/miss signals are visible. Confirm minimal local alert rules for error rate and high latency are loaded (notification delivery is out of scope).

**Acceptance Scenarios**:

1. **Given** the observability profile and domain services are running with traffic, **When** the operator opens the API overview dashboard, **Then** request rate, error rate, and latency percentiles are visible per domain service.
2. **Given** search traffic that exercises cache hits and misses on the business capability, **When** the operator opens the search and cache dashboard, **Then** search latency and cache hit versus miss counts are visible.
3. **Given** the metrics store is running with the documented local rules, **When** the operator inspects loaded alert rules, **Then** rules exist for elevated error rate and high latency (p95), and external notification routing is documented as future evolution only.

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
- Edge: provides the correlation identifier and its own metrics surface; including the edge as a full participant in distributed traces is evolution. MVP correlation is the shared request identifier between edge access logs and destination service logs/traces.
- A domain dependency (database, cache, or search store) is down: the readiness signal for that service fails while the liveness signal can still report the process as alive.
- Unauthenticated public read: structured logs omit or leave empty the user identifier field; correlation identifier, method, path, status, and latency still appear.
- Trace UI has no matching span: the runbook states how to verify the collector is reachable and that the destination service is exporting traces; absence of a span is a failed diagnosis path, not silent success.
- Local Kubernetes lab without the Compose observability profile: operators use the runbook’s follow-along section only; this feature does not require deploying the full observability stack into the cluster for acceptance.
- Alert rules fire locally with no notification channel configured: rules are visible in the metrics store; external notification delivery remains documented evolution.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Operators MUST be able to start a local observability lab profile that brings up a metrics store, a visualization UI, a telemetry collector, and a trace UI together, with documented ports.
- **FR-002**: Acceptance of this feature MUST be demonstrable on the Compose observability profile alone. Deploying the full observability stack onto the local Kubernetes lab MUST NOT be required for acceptance.
- **FR-003**: Both Go domain services (business and review) MUST emit structured JSON logs for handled HTTP requests, including correlation identifier, method, path, status, latency, and authenticated user identifier when present.
- **FR-004**: The public edge MUST assign or propagate a correlation request identifier to domain services so that edge access logs and domain service logs for the same request share that identifier.
- **FR-005**: Each Go domain service MUST expose an internal metrics endpoint that can be scraped by the local metrics store.
- **FR-006**: Scraped metrics MUST include RED-style signals (request rate, error rate, and duration distribution) for domain HTTP traffic.
- **FR-007**: The business domain service MUST expose cache hit and cache miss counters so operators can diagnose search-path cache behavior.
- **FR-008**: Both Go domain services MUST export request traces to the local telemetry collector so that HTTP handling and persistence work for a request are visible in the local trace UI.
- **FR-009**: Local tracing MUST sample all requests so lab diagnosis does not depend on probabilistic sampling.
- **FR-010**: Identity MUST be scrapeable for metrics only. Identity MUST NOT be required to emit domain-style request traces from application instrumentation.
- **FR-011**: Including the edge as a full span in distributed traces MUST be documented as evolution. MVP MUST rely on the shared correlation identifier between edge and destination service.
- **FR-012**: The visualization UI MUST ship with provisioned datasources for metrics and traces, plus at least two provisioned dashboards: an API overview (rate, errors, latency) and a search-and-cache view (search latency and cache hit versus miss).
- **FR-013**: Each Go domain service MUST keep a liveness health endpoint and MUST add a readiness endpoint that reflects critical dependencies applicable to that service (shared database, and cache or search store when that service uses them).
- **FR-014**: The local metrics store MUST load minimal alert rules for elevated error rate and high latency (p95). External notification routing MUST be documented as evolution only.
- **FR-015**: An observability runbook MUST document how to start the Compose observability profile, open the visualization UI, and find a trace from a correlation identifier.
- **FR-016**: The same runbook MUST include a section on monitoring domain services already running on the local Kubernetes lab (reaching metrics, liveness, and readiness endpoints, and correlating via the edge request identifier), and MUST state what Compose provides versus what is expected on the cluster without deploying the full observability stack there.
- **FR-017**: There MUST be no Go authentication service introduced for logging, metrics, or tracing. Domain instrumentation applies only to the business and review Go services.

### Key Entities

- **Correlation identifier**: The request-scoped identifier assigned or propagated at the edge and carried into domain service logs and traces so one request can be found across components.
- **Structured request log**: A machine-readable log record for one handled HTTP request, including correlation identifier, method, path, status, latency, and optional user identifier.
- **Domain metrics scrape target**: A per-service metrics surface exposing RED signals and, for business, cache hit/miss counts, intended for internal scrape only.
- **Request trace**: A per-request timing tree covering HTTP handling and persistence work on a domain service, exportable to the local collector and viewable in the local trace UI.
- **Observability profile**: The optional local lab profile that runs the metrics store, visualization UI, telemetry collector, and trace UI without changing the default day-to-day path.
- **Readiness signal**: A per-service signal that reports whether critical dependencies are usable, distinct from process liveness.
- **Provisioned dashboard**: A versioned visualization layout (API overview; search and cache) available when the observability profile starts, without manual UI setup.
- **Local alert rule**: A metrics-store rule that flags elevated error rate or high latency in the lab; delivery to external channels is out of scope.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator can bring up the local observability lab with one documented profile start and reach the metrics UI, visualization UI, and trace UI within five minutes on a machine that already runs the day-to-day lab.
- **SC-002**: For 100% of requests sent through the public edge during acceptance, the destination domain service’s structured log includes the same correlation identifier recorded in the edge access log.
- **SC-003**: After generating representative traffic, an operator can open the provisioned overview dashboard and read current request rate and latency for both domain services without writing a custom query.
- **SC-004**: For a request completed through the public edge, an operator can locate a destination-service trace in the local trace UI using the edge correlation identifier within two minutes, following only the runbook.
- **SC-005**: With search traffic that produces both cache hits and misses, the search-and-cache dashboard shows both hit and miss activity so an operator can tell whether the cache path is working without inspecting code.
- **SC-006**: When a critical dependency for a domain service is unavailable, the readiness check for that service fails while the liveness check can still succeed, so operators can distinguish “process up” from “ready for traffic.”
- **SC-007**: A developer new to the lab can complete the Compose bring-up and “find a trace from correlation id” path using only the observability runbook, and can find documented steps for following metrics and health on services already running in the local Kubernetes lab without deploying a full in-cluster observability stack.

## Assumptions

- Source story: `stories/12-observability.md` (STORY-12). Story acceptance text that mentions an “auth” Go service emitting JSON logs is superseded by the constitution and by user clarification: instrumentation targets are **business** and **review** only. There is no Go auth service.
- Story mentions of a legacy HTTP router are treated as outdated relative to the live codebase; this specification stays capability-focused. Implementation planning may record the existing structured-logging and HTTP stack standards from the constitution.
- Local lab choices for this feature (recorded for planning, not as stakeholder success wording): Docker Compose profile `obs`; Prometheus as metrics store; Grafana as visualization UI; OpenTelemetry Collector as telemetry collector; Jaeger all-in-one as local trace UI; AlwaysOn sampling in local; documented example ports Grafana `3000`, Prometheus `9090`, Jaeger UI `16686`.
- Edge behavior assumed available from prior gateway work: correlation-id (for example `X-Request-Id`) and a Prometheus metrics plugin on Kong OSS.
- Identity (Keycloak) already exposes `/metrics` for scrape; this feature scrapes it where useful and does not add Go OTel tracing for Keycloak.
- Full observability on minikube / Prometheus Operator remains documented evolution after the local cluster deploy story; this feature only adds Compose acceptance plus runbook guidance for monitoring services already on minikube.
- Alertmanager, Slack, Loki, and paid cloud observability are out of scope for acceptance.
- Redis cache hit/miss metrics assume the search cache path from prior cache work is present or land together with that path; if cache is absent in a given environment, those series may stay at zero without failing the rest of observability acceptance.
- `/health` already exists on domain services; this feature adds `/ready` semantics appropriate to each service’s dependencies.
- Paid cloud observability products are not an MVP gate (constitution: free/local lab preference).
