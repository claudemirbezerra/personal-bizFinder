# 13 — Autenticação nas rotas que alteram dados

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-13` |
| Prioridade | P1 |
| Dependências | [03](03-business-service.md), [04](04-review-service.md), [08](08-api-gateway.md) |
| Agente sugerido | `gateway` / `backend-business` / `backend-review` |
| Repos/artefatos | `infra/kong/kong.yml`, handlers de escrita em business e review |

## User story

Como **operador do produto**, quero **que criar, atualizar ou apagar negócio ou review exija um usuário autenticado no Keycloak**, para **impedir que chamadas anônimas alterem o catálogo ou as avaliações**.

## Contexto técnico

A autenticação está decidida na [story 08](08-api-gateway.md): **Keycloak** emite o access token (OIDC, RS256) e o **Kong Gateway OSS** valida a assinatura com a chave pública do realm. Não há serviço Go de auth. Os serviços não parseiam JWT: leem `X-User-Id`, que o Kong preenche com o `sub` (UUID).

A story 08 liga o plugin `jwt` nas escritas e prova o caso do `POST` de review. O `POST /businesses` da story 03 continua marcado como “protegido depois”. Esta story fecha esse buraco para **toda rota HTTP que muda estado**.

Leitura permanece pública. Login e cadastro são telas e endpoints do Keycloak, fora do Kong. Não há papéis no MVP: qualquer access token válido do realm `bizfinder` autoriza a escrita.

O ranking (story 05) recalcula agregados dentro do processo do review service, na mesma transação do write. Esse caminho interno não passa pelo Kong e não ganha checagem de token.

## Tasks

1. **Inventariar rotas de escrita**
   - Business: `POST /businesses` e, se já existirem, `PUT` / `PATCH` / `DELETE` em `/businesses/{id}`.
   - Review: `POST /businesses/{businessId}/reviews` e, se já existirem, update/delete de review.
   - Fora do escopo: `GET` (busca, detalhe, listagem de reviews) e `GET /health`. Login e cadastro não são rotas deste sistema.

2. **Kong — JWT só nas escritas**
   - Reusar o consumer e a chave pública RS256 da story 08. Não criar outro emissor.
   - Plugin `jwt` em cada rota `POST` / `PUT` / `PATCH` / `DELETE` de business e review. Sem token ou token inválido → **401** no edge, sem chegar no upstream.
   - Em toda rota proxiada para business/review, o `request-transformer` continua removendo `X-User-Id` enviado pelo cliente.
   - Nas rotas protegidas, o `pre-function` (depois do `jwt`) grava `X-User-Id` com o `sub` já validado.
   - `GET` dessas mesmas APIs segue sem plugin `jwt`.

3. **Serviços — identidade obrigatória na escrita**
   - Defesa para quem chama o container direto, fora do Kong. Os serviços **não** parseiam JWT.
   - Middleware (ou o mesmo helper nos dois módulos) nas rotas de escrita: `X-User-Id` presente e UUID. Ausente ou inválido → **401**.
   - O id do autor não vem no body. Business não aceita dono no JSON; review continua usando só o header (story 04).
   - `GET` não exige o header.

4. **Testes**
   - Via Kong: escrita sem `Authorization` → 401; com access token do Keycloak → upstream recebe `X-User-Id` igual ao `sub`; `X-User-Id` forjado pelo cliente é descartado.
   - Direto no service (sem Kong): escrita sem `X-User-Id` → 401; com UUID válido segue o fluxo já existente (201/200 ou 409 no segundo review).
   - `GET /businesses` e `GET` de reviews sem token continuam 200.
   - `go test` nos dois serviços cobrindo o middleware.

5. **Contrato**
   - Tabela no README (ou na doc do Kong): método + path, público ou autenticado, e que o serviço espera `X-User-Id` (UUID do Keycloak) só na escrita.

## Critérios de aceite

- [ ] `POST /businesses` sem access token → 401 no Kong; com token do Keycloak → cria o negócio e o service vê `X-User-Id` = `sub`.
- [ ] `POST` de review sem token → 401 no Kong; com token → o comportamento da story 04 (incluindo 409) permanece.
- [ ] `PUT` / `PATCH` / `DELETE` de negócio ou review, se a rota existir, seguem a mesma regra.
- [ ] `GET` de negócios e reviews responde sem token.
- [ ] Chamada direta ao service de escrita sem `X-User-Id` → 401.
- [ ] `X-User-Id` mandado pelo cliente não é o valor que o service usa.
- [ ] Login e cadastro continuam no Keycloak, sem plugin `jwt` nas rotas de negócio.

## Definition of Done

Toda rota HTTP que altera negócio ou review exige access token do Keycloak no Kong e `X-User-Id` no service; leituras permanecem abertas; o emissor continua sendo o Keycloak.
