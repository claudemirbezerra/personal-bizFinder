# Personal BizFinder Constitution

## Core Principles

### I. Lab de System Design, Não Produto SaaS
Personal BizFinder é um laboratório pessoal para aprender e praticar uma
arquitetura no estilo Yelp/BizFinder (busca, reviews, ranking, edge, auth,
CDC, cache, CI/CD e K8s local). Toda decisão MUST priorizar clareza
didática, repetibilidade local e backlog executável por humanos ou agentes.
NÃO inventar requisitos de escala/produção cloud (multi-região, EKS pago,
Terraform AWS) como bloqueio do MVP — esses ficam como evolução documentada.

### II. Fronteiras de Arquitetura Fixas
O sistema MUST seguir estes limites de domínio e infraestrutura:

- Dois serviços de domínio em Go: `business-bizfinder` e `review-bizfinder`.
- Um Postgres compartilhado com schemas separados (`business`, `review`;
  identidade migra para Keycloak — ver story 08).
- Edge único: Kong OSS (CORS, JWT, rate-limit). Sem gateway escrito em Go.
- Identidade: Keycloak (OIDC). Proibido criar serviço Go de autenticação.
- Busca otimizada: Elasticsearch alimentado por CDC a partir do Postgres
  (fonte da verdade). Redis é cache-aside em hot paths, fail-open.
- Frontend React (Vite + TypeScript) é o último grande entregável e MUST
  falar só com o Kong, nunca direto com os serviços de domínio.

Novos componentes MUST justificar por que não cabem nessas fronteiras.

### III. Confiança no Edge e Regras de Escrita (NON-NEGOTIABLE)
- Leituras (GET) permanecem públicas, salvo decisão explícita em spec/story.
- Escritas (POST/PUT/PATCH/DELETE) MUST exigir access token no Kong.
- Kong valida JWT (RS256 do realm Keycloak), remove `X-User-Id` enviado pelo
  cliente e injeta `X-User-Id` = claim `sub` (UUID após story 08).
- Serviços de domínio NÃO parseiam JWT; em mutações MUST exigir
  `X-User-Id` e rejeitar ausência/formato inválido.
- Uma review por usuário por negócio: UNIQUE no banco + HTTP 409 em conflito
  (`23505`). Rating MUST estar em 1–5.

### IV. Consistência com o Código Já Existente
Novos serviços e mudanças em Go MUST espelhar o padrão já estabelecido em
`business-bizfinder`, salvo spec que mude o padrão de propósito:

- HTTP: Fiber + Cobra (`api` subcommand), shutdown gracioso.
- Camadas: handler → service → repository, com interfaces e DTOs em
  `internal/domain`.
- SQL: pgx via `database/sql`, Squirrel, nomes qualificados de schema,
  migrations golang-migrate com par `up`/`down`.
- Validação: ozzo-validation; docs: Swaggo; logs: `log/slog`.
- Containers: multi-stage → distroless nonroot; health em `/health`.
- JSON de API em snake_case alinhado ao schema (`avg_rating`, etc.).

Não reintroduzir chi ou layouts `services/<name>/` sugeridos em stories
antigas quando o código vivo já diverge — o código implementado vence o
texto legado da story até a story ser atualizada.

### V. Qualidade Observável e Entrega Incremental
- Todo endpoint/domínio novo MUST ter testes unitários e, quando toca
  Postgres ou HTTP de ponta a ponta, testes `integration`/`e2e` com
  testcontainers (tags de build já usadas no business).
- CI (GitHub Actions) MUST entrar cedo: testes em PR por path filter;
  imagens publicadas no GHCR por SHA. Workflows ECR/AWS legados NÃO são
  requisito do MVP.
- Observabilidade evolui via profile Compose `obs` (Prometheus, OTel,
  Grafana, Jaeger); `/metrics` e logs estruturados são o mínimo progressivo.
- Deploy de estudo: Docker Compose (dia a dia) → GHCR → minikube + Helm.
  EKS/Terraform é evolução futura, não gate de aceite do MVP.

## Architecture Constraints

| Área | Decisão vigente |
|------|------------------|
| Auth | Keycloak emite token; Kong valida; serviços confiam em `X-User-Id` |
| Rate limit | Plugin Kong + Redis (anônimo por IP; autenticado por token) |
| Dados | Postgres = SoT; ES = read model via CDC; Redis = cache |
| Ranking | `avg_rating`, `review_count`, `ranking_score` em `businesses`; atualização no fluxo de review |
| Stories | `stories/` é o backlog canônico de produto/arquitetura; Spec Kit governa mudanças novas via `specs/` |
| Paralelismo | Após schema, business e review podem avançar em paralelo; cuidado com migrations concorrentes |

Infra local obrigatória para desenvolvimento: Postgres, Redis e Elasticsearch
via `infra/docker-compose.yml`. Profiles `cdc` e `obs` entram quando as
stories correspondentes forem atacadas — não bloquear o happy path atual.

## Delivery & Workflow

1. Preferir mudanças delimitadas (uma story ou uma feature Spec Kit por vez).
2. Fluxo Spec Kit para trabalho novo: `/speckit-constitution` (já ratificada)
   → `/speckit-specify` → `/speckit-clarify` (se ambíguo) → `/speckit-plan`
   → `/speckit-tasks` → `/speckit-implement` → `/speckit-converge`.
3. Ao implementar a partir de `stories/`, preservar DoD e critérios de aceite
   da story; se o código existente contradisser a story, atualizar a story
   ou abrir amendment desta constitution — não silenciar a divergência.
4. Frontend por último; CI assim que houver endpoint + Dockerfile mínimos.
5. Migrations SQL MUST ter `up` e `down`; nomes de tabela qualificados por
   schema; `schema_migrations` permanece em `public`.

## Governance

Esta constitution prevalece sobre preferências ad hoc em chat, PRs ou
stories desatualizadas. Em conflito:

1. Constitution
2. Spec ativa em `specs/` ( Spec Kit )
3. Story em `stories/` ainda não supersedida
4. Código existente como evidência de padrão de implementação

Amendments MUST: (a) editar `.specify/memory/constitution.md`; (b) bumpar
versão semântica (MAJOR = remoção/redefinição incompatível; MINOR = novo
princípio ou expansão material; PATCH = esclarecimento); (c) atualizar
`Last Amended`; (d) registrar Sync Impact Report temporário no topo do
arquivo até o commit. Compliance: planos, tasks e reviews MUST checar
fronteiras de arquitetura, regras de auth e padrões do `business-bizfinder`
antes de mergear.

**Version**: 1.0.0 | **Ratified**: 2026-10-28 | **Last Amended**: 2026-10-28
