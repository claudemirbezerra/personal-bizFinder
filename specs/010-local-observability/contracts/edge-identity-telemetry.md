# Contract: Edge and identity telemetry

Rules for Kong and Keycloak in this feature. Decisions: [research.md](../research.md) R3, R7, R10.

## Kong — correlation

| Item | Rule |
|------|------|
| Plugin | `correlation-id` |
| Header | `X-Request-Id` |
| Behavior | Generate when missing; propagate to upstream; echo to clients |
| Access log | Compose + Helm MUST configure proxy access-log format so the same `X-Request-Id` appears in the edge access log (plugin alone does not add it to the default format) |
| MVP tracing | Kong is **not** required as a span in the distributed trace |
| Evolution | Kong OpenTelemetry plugin documented as future |

For requests Kong rejects before proxy (unauthenticated write, rate limit, etc.): destination domain structured logs are not required. Operators use Kong access log + Kong metrics.

Verification: a forwarded request’s Kong access-log correlation id MUST equal the destination service log `request_id` and the searchable trace attribute (SC-002 / SC-004).

## Kong — metrics

| Item | Rule |
|------|------|
| Plugin | `prometheus` |
| Scrape | Status listen metrics path `/metrics` (Compose publishes the status port for Prometheus on the `obs` network/host as documented) |
| Use | Edge RED signals for API Overview / alert rules |

Admin API may remain available on Compose for debugging; scrape contract prefers the status metrics endpoint used by the Prometheus plugin.

## Keycloak — metrics only

| Item | Rule |
|------|------|
| Enable | `KC_METRICS_ENABLED=true` in Compose gateway profile **and** Helm Keycloak template |
| Scrape | Management `/metrics` on port `9000` (same management port family already used for health TCP checks) |
| Logs / traces | No domain-style JSON request logs; no Go OTel instrumentation of Keycloak |
| Auth model | Unchanged: realm issues tokens; Kong validates; no Go auth service |

## Auth boundary

This feature MUST NOT add a Go authentication service for logging, metrics, or tracing. Story wording that mentions “auth” emitting JSON logs is superseded: targets are business and review only.
