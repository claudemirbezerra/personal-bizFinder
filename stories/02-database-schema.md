# 02 — Schema Postgres (domínio compartilhado)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-02` |
| Prioridade | P0 |
| Dependências | [01-local-docker](01-local-docker.md) |
| Agente sugerido | `data` |
| Repos/artefatos | `migrations/`, schemas `business` e `review` (ou prefixos claros) |

## User story

Como **backend engineer**, quero **um schema versionado no Postgres com users, businesses e reviews**, para **que business e review services compartilhem o mesmo database com fronteiras claras**.

## Contexto técnico

Dois serviços Go usam o **mesmo Postgres**, separados por schema SQL (recomendado) ou por prefixo de tabelas. Users ficam acessíveis para auth/reviews; businesses no domínio de negócios; reviews no domínio de avaliação. Migrations devem ser a única forma de alterar o banco.

## Tasks

1. **Escolher ferramenta de migration**  
   - Tecnologia: **golang-migrate/migrate** (CLI + arquivos SQL `up`/`down`) — padrão de mercado em Go.

2. **Criar schemas lógicos**  
   - `auth` ou `app`: `users` (`id`, `email` unique, `password_hash`, `created_at`).  
   - `business`: `businesses` (`id`, `name`, `description`, `category`, `city`, `state`, `country`, `lat`, `lng`, `avg_rating`, `review_count`, `ranking_score`, timestamps).  
   - `review`: `reviews` (`id`, `user_id`, `business_id`, `rating` 1–5, `comment`, timestamps) + **`UNIQUE (user_id, business_id)`**.

3. **Índices de busca inicial (antes do ES)**  
   - Índice em `businesses(category)`, `businesses(city)`, e GIN/`pg_trgm` em `name` para listagem básica na story 03.

4. **FKs e integridade**  
   - `reviews.user_id` → `users.id`, `reviews.business_id` → `businesses.id` com `ON DELETE` explícito (ex.: CASCADE em review se business sumir, ou RESTRICT — escolher RESTRICT no MVP).

5. **Seed mínimo (opcional, migration ou script)**  
   - 1–2 users e alguns businesses para smoke test local.

6. **Documentar como rodar migrations**  
   - Comando contra o Postgres do Compose (`migrate -path ... -database $DATABASE_URL up`).

## Critérios de aceite

- [ ok ] Migrations `up`/`down` aplicam e revertem limpo no Postgres do Compose.
- [ ok ] Constraint unique impede duas reviews do mesmo user no mesmo business.
- [ ok ] Schemas/tabelas documentados (diagrama ou tabela no próprio MD do serviço).
- [ ok ] Business e review services conseguem apontar para o mesmo `DATABASE_URL` com search_path ou nomes qualificados.

## Definition of Done

Schema versionado no repositório; banco local migrado; pronto para story 03 e 04.

## Decisão revisada

Identidade saiu deste banco. O Keycloak (story 08) guarda usuário e senha. `auth.users.password_hash` e o `user_id bigint` deixam de ser o contrato: a story 08 migra `review.reviews.user_id` para o `sub` UUID e remove `auth.users`.
