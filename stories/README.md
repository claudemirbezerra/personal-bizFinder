# Stories — Personal Bizfinder

Backlog executável derivado de [`plan.md`](../plan.md). Cada arquivo é **autocontido** para um agente (humano ou automatizado) atacar sem depender de contexto externo além das dependências listadas.

## Ordem sugerida

| # | Story | Agente | Depende de |
|---|--------|--------|------------|
| 01 | [Ambiente Docker local](01-local-docker.md) | `infra` | — |
| 02 | [Schema Postgres](02-database-schema.md) | `data` | 01 |
| 03 | [Business service](03-business-service.md) | `backend-business` | 01, 02 |
| 04 | [Review service](04-review-service.md) | `backend-review` | 01, 02 |
| 05 | [Ranking de negócios](05-ranking.md) | `backend-review` / `data` | 03, 04 |
| 06 | [CDC + Elasticsearch](06-cdc-elasticsearch.md) | `data` | 01, 02, 03, 05 |
| 07 | [Cache Redis na busca](07-redis-cache.md) | `backend-business` | 06 |
| 08 | [API Gateway + Keycloak](08-api-gateway.md) | `gateway` | 03, 04 |
| 13 | [Auth nas escritas](13-auth-on-writes.md) | `gateway` / `backend-business` / `backend-review` | 03, 04, 08 |
| 09 | [CI/CD GitHub Actions](09-cicd-github-actions.md) | `devops` | 03 (primeiro endpoint) |
| 10 | [Minikube + Kubernetes](10-minikube-k8s.md) | `devops` | 09 |
| 11 | [Frontend React](11-frontend-react.md) | `frontend` | 08 |
| 12 | [Observabilidade](12-observability.md) | `devops` / `platform` | 01; idealmente 03 e 08 |

## Happy path (manual)

1. Subir infra local (01) → schema (02).
2. Entregar primeiro endpoint do business (03) e **já ligar CI/CD** (09) para aprender a esteira cedo.
3. Review service (04) em paralelo ou em seguida; ranking (05).
4. CDC → ES (06) → cache (07).
5. Kong no edge + Keycloak (08); rate limit no Kong. Em seguida, access token em toda rota que altera negócio ou review (13).
6. **Observabilidade** (12) assim que 03/08 respondem HTTP — Compose `--profile obs`; runbook em [`infra/observability/README.md`](../infra/observability/README.md).
7. Minikube/K8s (10) quando a imagem já sobe via Actions (GHCR).
8. Frontend por último (11).

## Paralelismo para agentes

```mermaid
flowchart TD
  s01[01_docker]
  s02[02_schema]
  s03[03_business]
  s04[04_review]
  s05[05_ranking]
  s06[06_cdc_es]
  s07[07_redis]
  s08[08_gateway]
  s13[13_auth_writes]
  s09[09_cicd]
  s10[10_minikube]
  s11[11_frontend]
  s12[12_observability]

  s01 --> s02
  s02 --> s03
  s02 --> s04
  s03 --> s09
  s03 --> s05
  s04 --> s05
  s05 --> s06
  s03 --> s06
  s06 --> s07
  s03 --> s08
  s04 --> s08
  s03 --> s13
  s04 --> s13
  s08 --> s13
  s09 --> s10
  s08 --> s11
  s01 --> s12
  s03 --> s12
  s08 --> s12
```

Após **02**, os agentes `backend-business` e `backend-review` podem trabalhar em paralelo (cuidado com migrations no mesmo Postgres). O agente `devops` inicia **09** assim que **03** tiver um endpoint + Dockerfile mínimos. O agente `platform`/`devops` pode iniciar **12** em paralelo após **03** (e reforçar com **08**).

## Formato de cada story

1. Meta (ID, prioridade, dependências, agente)
2. User story
3. Contexto técnico
4. Tasks com abordagem/tecnologia de mercado
5. Critérios de aceite
6. Definition of Done

## Decisões técnicas do backlog

| Área | Escolha |
|------|---------|
| Auth | Keycloak emite o access token (OIDC, RS256, PKCE no front). Kong OSS valida com o plugin `jwt` e a chave pública do realm. Escritas exigem o token; Kong injeta `X-User-Id` = `sub` (story 13). Sem serviço Go de auth |
| Rate limit | Plugin `rate-limiting` do Kong + Redis (janela fixa; anônimo por IP, autenticado por token) |
| Services | 2 APIs Go (business, review), mesmo Postgres, schemas separados. Identidade no Keycloak. Edge = Kong, sem gateway em Go |
| Busca | Postgres → Debezium → Kafka → Elasticsearch |
| Cache | Redis em hot queries de busca |
| Review | Auth obrigatória + `UNIQUE (user_id, business_id)` |
| Deploy | Docker → GitHub Actions → GHCR → minikube (Helm); EKS/Terraform como evolução futura |
| Front | React por último |
| Observabilidade | OpenTelemetry + Prometheus + Grafana + Jaeger (Compose profile `obs`); logs JSON |

## Mapa de agentes

| Agente | Stories |
|--------|---------|
| `infra` | 01 |
| `data` | 02, 05 (parte), 06 |
| `backend-business` | 03, 07, 13 |
| `backend-review` | 04, 05, 13 |
| `gateway` | 08, 13 |
| `devops` | 09, 10, 12 |
| `platform` | 12 |
| `frontend` | 11 |
