# 04 — Review service (Go)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-04` |
| Prioridade | P0 |
| Dependências | [01](01-local-docker.md), [02](02-database-schema.md) |
| Agente sugerido | `backend-review` |
| Repos/artefatos | `services/review/` |

## User story

Como **usuário autenticado**, quero **criar e listar reviews de um negócio, com no máximo uma review minha por negócio**, para **compartilhar avaliação sem duplicar notas**.

## Contexto técnico

Segundo serviço de domínio, mesmo Postgres, schema/tabelas de review. Autenticação forte fica no Kong (story 08); neste serviço, **confiar no `X-User-Id` injetado pelo Kong** em rotas internas, e rejeitar create sem identidade. A regra de negócio `UNIQUE (user_id, business_id)` é enforced no banco e tratada como 409 no API.

## Tasks

1. **Scaffold Go** (mesmo padrão da story 03: chi, pgx, `cmd`/`internal`).

2. **Endpoints**  
   - `GET /health`  
   - `GET /businesses/{businessId}/reviews`  
   - `POST /businesses/{businessId}/reviews` — body: `rating`, `comment`  
   - `GET /reviews/{id}` (opcional)

3. **Identidade do autor**  
   - Header interno `X-User-Id` obrigatório no POST. Valor: id numérico de `auth.users` em string (o `sub` do JWT).  
   - Kong (08) será o único que popula esse header a partir do JWT; documentar que o service **não** aceita user_id no body.

4. **Regra one-review-per-user-per-business**  
   - Rely on DB unique + mapear erro Postgres `23505` → HTTP 409.  
   - Validar `rating` ∈ [1, 5].

5. **Listagem paginada**  
   - `limit`/`offset` ou cursor; ordenar por `created_at DESC`.

6. **Dockerfile + testes**  
   - Igual ao business service; testes cobrindo conflito unique e validação de rating.

7. **Hook para ranking**  
   - Após create/update/delete bem-sucedido, expor evento interno ou chamar atualização de agregados (detalhado na story 05) — no mínimo deixar interface `OnReviewChanged(businessID)` pronta.

## Critérios de aceite

- [ ] POST sem `X-User-Id` retorna 401/403.
- [ ] Segundo POST do mesmo user+business retorna 409.
- [ ] GET lista reviews do negócio.
- [ ] Imagem Docker e `go test ./...` ok.

## Definition of Done

Review service operacional no Compose; contrato documentado para gateway e frontend; constraint unique validada por teste.
