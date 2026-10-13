# 11 — Frontend React (por último)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-11` |
| Prioridade | P2 (após APIs estáveis) |
| Dependências | [08](08-api-gateway.md) |
| Agente sugerido | `frontend` |
| Repos/artefatos | `apps/web/` (Vite + React) |

## User story

Como **usuário final**, quero **cadastrar/login, buscar negócios com filtros, ver detalhes/reviews e criar uma review**, para **usar o produto Bizfinder-like de ponta a ponta**.

## Contexto técnico

Última camada. APIs de negócio e review saem **somente do API Gateway**. Login e cadastro saem do **Keycloak** (realm `bizfinder`, client público `web`, authorization code + PKCE). Stack: React + TypeScript + Vite + `keycloak-js`. O access token fica na memória do adapter. Telas: entrada (redirect ao Keycloak), home/busca, detalhe do negócio (reviews), formulário de review na listagem/detalhe.

## Tasks

1. **Scaffold**  
   - Tecnologia: **Vite + React 18 + TypeScript**.  
   - Roteamento: **React Router**.  
   - HTTP: **fetch** ou **ky**/axios — preferência **ky** ou fetch wrapper tipado.

2. **Telas**  
   - **Login / Cadastro** → `keycloak.login()` e `keycloak.register()` no realm `bizfinder`. O Bearer nas chamadas ao Kong é o access token do adapter.  
   - **Home / Busca** — inputs: termo, localização, categoria → `GET /api/businesses/search` (ou list).  
   - **Detalhe do negócio** — dados + lista de reviews.  
   - **Criar review** — rating + comentário; token obrigatório; tratar 409 (já revisou).

3. **Estado de auth**  
   - Context ou store leve; redirecionar anônimos nas rotas de escrita.

4. **UX mínima**  
   - Loading/empty/error states; formulários com validação básica.  
   - Não over-engineer design system; UI clara e responsiva.

5. **Env**  
   - `VITE_API_BASE_URL` apontando para o gateway local/Ingress.  
   - `VITE_KEYCLOAK_URL`, `VITE_KEYCLOAK_REALM` (`bizfinder`), `VITE_KEYCLOAK_CLIENT_ID` (`web`).

6. **Dockerfile (nginx)**  
   - Build estático + nginx para servir no cluster (opcional na mesma story se 10 já existir).

7. **Testes**  
   - Vitest + Testing Library nos fluxos de auth e busca (smoke).

## Critérios de aceite

- [ ] Fluxo cadastro/login no Keycloak → busca → detalhe funciona contra o gateway local.
- [ ] Usuário autenticado cria review; segunda tentativa mostra erro amigável (409).
- [ ] Filtros termo / localização / categoria refletem na API.
- [ ] Anônimo não consegue POST review.

## Definition of Done

App web usável ponta a ponta no ambiente Docker/gateway; contrato alinhado às stories 03–08; front versionado e documentado.
