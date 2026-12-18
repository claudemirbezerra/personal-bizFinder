# 12 — Observabilidade (logs, metrics, traces)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-12` |
| Prioridade | P1 |
| Dependências | [01](01-local-docker.md); idealmente [03](03-business-service.md) e [08](08-api-gateway.md) já com HTTP |
| Agente sugerido | `devops` / `platform` |
| Repos/artefatos | Compose profile `obs`, instrumentação Go nos services, dashboards Grafana |

## User story

Como **desenvolvedor/operador**, quero **logs estruturados, métricas e traces dos serviços**, para **diagnosticar erros, latência e gargalos (busca, cache, reviews) sem adivinhar**.

## Contexto técnico

Stack de mercado: **OpenTelemetry** para traces (e métricas onde couber), **Prometheus** para scrape de métricas HTTP/RED, **Grafana** para dashboards, logs JSON stdout (agregação futura com Loki). No local, tudo sobe no Docker Compose (profile `obs`). No minikube (story 10), o mesmo padrão se repete com Prometheus Operator / Grafana no cluster depois.

Instrumentar cedo o **business service** (busca/cache); review service na sequência. Keycloak expõe `/metrics` para o Prometheus, sem serviço Go de auth. No edge, Kong entra com o plugin Prometheus e o plugin `correlation-id` (`X-Request-Id`), sem serviço Go de gateway.

## Tasks

1. **Compose profile `obs`**  
   - Serviços: **Prometheus**, **Grafana**, **OpenTelemetry Collector**, **Jaeger** (ou Grafana Tempo).  
   - Preferência deste backlog: Prometheus + Grafana + OTel Collector + Jaeger all-in-one para aprendizado rápido.  
   - Portas documentadas (ex.: Grafana `3000`, Prometheus `9090`, Jaeger UI `16686`).

2. **Logs estruturados em todos os services Go**  
   - Tecnologia: **slog** (stdlib) ou **zap** em JSON.  
   - Campos mínimos: `request_id`, `method`, `path`, `status`, `latency_ms`, `user_id` (se autenticado).  
   - Correlation: Kong (`correlation-id`) propaga `X-Request-Id` aos services.

3. **Métricas Prometheus**  
   - Tecnologia: **prometheus/client_golang** + middleware HTTP (chi).  
   - Expor `GET /metrics` em cada service (rede interna).  
   - Séries RED: request rate, error rate, duration (histogram) por path; no business: `cache_hit_total` / `cache_miss_total` (story 07).

4. **Tracing OpenTelemetry**  
   - Tecnologia: `go.opentelemetry.io/otel` + OTLP exporter para o Collector.  
   - Spans: business/review (HTTP + DB com otelsql/pgx instrumentation leve). Kong no trace fica como evolução (plugin OpenTelemetry); no MVP o elo é o `X-Request-Id`. Keycloak não entra no trace OTel dos serviços Go.  
   - Sampler: `AlwaysOn` em local; `ParentBased` + ratio em prod.

5. **Dashboards Grafana provisionados**  
   - Dashboard “API Overview” (latency p95, 5xx, RPS por serviço).  
   - Dashboard “Search & Cache” (latência search, hit ratio Redis).  
   - Datasources Prometheus + Jaeger provisionados via arquivo no Compose.

6. **Health vs readiness**  
   - Manter `/health` (liveness) e adicionar `/ready` (Postgres/Redis/ES conforme o service) — útil para K8s na story 10.

7. **Alertas mínimos (local + doc para prod)**  
   - Regras Prometheus: error rate > limiar, p95 do Kong ou do business service alto.  
   - Em local: só regras carregadas; notificação (Alertmanager/Slack) documentada como evolução.

8. **Documentar runbook**  
   - Runbook: [`infra/observability/README.md`](../infra/observability/README.md) — `docker compose --env-file ../.env --profile obs up -d` from `infra/`, abrir Grafana, achar um trace a partir de `request_id` (e follow-along minikube).

## Critérios de aceite

- [ ] Profile `obs` sobe Prometheus, Grafana, Collector e Jaeger.
- [ ] Business e review emitem logs JSON com `request_id` (sem serviço Go de auth).
- [ ] `/metrics` scrapeado; dashboard mostra RPS e latência.
- [ ] Request pelo Kong gera trace visível no Jaeger no service de destino, com o mesmo `X-Request-Id` do access log do Kong.
- [ ] Runbook de observabilidade em [`infra/observability/README.md`](../infra/observability/README.md).

## Definition of Done

Observabilidade local reproduzível; instrumentação padronizada nos serviços Go; dashboards versionados; caminho claro para repetir no minikube após story 10.

## Nota de timing

Pode começar assim que **03** (ou **08**) estiver no ar — não esperar o frontend. Ampliar instrumentação conforme **04**, **06** e **07** entrarem.
