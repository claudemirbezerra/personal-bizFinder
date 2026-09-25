# 08 — API Gateway Kong + serviço de auth

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-08` |
| Prioridade | P0 (produto integrado) |
| Dependências | [02](02-database-schema.md), [03](03-business-service.md), [04](04-review-service.md); Redis da [01](01-local-docker.md) |
| Agente sugerido | `gateway` |
| Repos/artefatos | `services/auth/`, `infra/kong/` |

## User story

Como **cliente (frontend)**, quero **um único ponto de entrada com login/cadastro, autenticação e limite de taxa**, para **chamar business e review com segurança e sem sobrecarregar os serviços**.

## Contexto técnico

O edge é **Kong Gateway OSS** em modo DB-less (config declarativa). Kong roteia, aplica CORS, rate limit e validação de JWT, e é o único componente que escreve `X-User-Id` para os serviços.

Kong não cria usuário nem emite token. Isso fica num serviço Go pequeno, `services/auth`, no schema `auth`. O review service continua confiando só no header (story 04). Keycloak/Cognito fica como evolução: troca o emissor e o plugin do Kong; o contrato `X-User-Id` dos serviços não muda.

### Por que Kong + auth service (decisão do backlog)

| Opção | Uso neste projeto |
|-------|-------------------|
| Só no frontend | Insuficiente — APIs ficam abertas |
| Gateway Go (chi) com proxy, JWT e rate limit | Reimplementa o que o Kong já faz |
| Validação em cada service | Duplica lógica; ok como defesa em profundidade depois |
| **Kong no edge + auth service (MVP)** | Kong: rota, CORS, 429, validar JWT, injetar `X-User-Id`. Auth: register/login e emissão |
| Keycloak / Cognito | Evolução: IdP externo; Kong passa a validar o token do IdP |

O plugin JWT do Kong OSS identifica um **consumer** pelo claim `iss`, não cada usuário. Todos os tokens saem do auth service com o mesmo `iss` e o mesmo segredo HS256, cadastrados uma vez no consumer do Kong. O id do usuário vai no `sub`.

## Tasks

1. **Auth service Go (chi)**  
   - `services/auth/`. Postgres com `search_path=auth` (mesmo `DATABASE_URL` das outras APIs, schema `auth`).  
   - `POST /auth/register` — cria `auth.users` com **bcrypt**.  
   - `POST /auth/login` — confere a senha e devolve access JWT.  
   - `GET /health`.  
   - JWT: **golang-jwt/jwt** v5, **HS256**. Claims: `iss` (fixo, igual à key do consumer Kong), `sub` (id numérico de `auth.users.id`, em string), `email`, `exp`.  
   - Segredo só por env (`JWT_SECRET`).

2. **Kong no Compose (DB-less)**  
   - Imagem oficial `kong`; `KONG_DATABASE=off` e config em `infra/kong/kong.yml`.  
   - Proxy publicado para o host (porta do proxy). Admin API só na rede Docker, sem publicar no host.  
   - Upstreams: `auth`, `business`, `review` pelos nomes do Compose.

3. **Roteamento**  
   - `/auth/**` → auth service, sem plugin JWT.  
   - `/api/businesses/**` → business service.  
   - `/api/businesses/{id}/reviews` e `/api/reviews/**` → review service, com **prioridade maior** que o prefixo de business.  
   - Remover o prefixo `/api` antes do upstream (os serviços expõem `/businesses` e `/reviews`, não `/api`).  
   - CORS (`cors`) com origem configurável para o React.

4. **JWT no Kong**  
   - Um consumer; credential JWT com `key` = `iss` e `secret` = `JWT_SECRET`.  
   - Plugin `jwt` só nas rotas protegidas: writes (`POST`/`PUT`/`PATCH`/`DELETE`), em especial `POST .../reviews`.  
   - Públicas: `/auth/*`, `GET` de busca/listagem e `GET` de reviews.  
   - Em toda rota proxiada para business/review, remover `X-User-Id` vindo do cliente (`request-transformer`).  
   - Nas rotas protegidas, um `pre-function` (roda depois do `jwt`) grava `X-User-Id` com o `sub` do token já validado. O cliente não consegue forjar esse header.

5. **Rate limiting**  
   - Plugin `rate-limiting` do Kong, `policy: redis`, Redis do Compose.  
   - Resposta **429** com `Retry-After` (comportamento do plugin).  
   - Anônimos: `limit_by: ip`.  
   - Autenticados: `limit_by: header` no `Authorization` (um balde por access token). `limit_by: consumer` não serve: há um consumer só, e o limite juntaria todos os usuários. O OSS não chaveia por `sub`; sliding window por `user:{id}` fica para Kong Enterprise (`rate-limiting-advanced`) ou plugin próprio.

6. **Dockerfile + testes do auth**  
   - Imagem do auth service.  
   - `go test`: senha bcrypt, JWT com `iss`/`sub`/`exp`, login inválido.  
   - Smoke no Compose (curl ou teste de integração): register/login; POST review sem token → 401; com token → review recebe `X-User-Id` igual ao `sub` e ignora um `X-User-Id` enviado pelo cliente; excesso de requests → 429; GET de busca via Kong.

7. **Nota de evolução Keycloak**  
   - Parágrafo no README: no lugar do auth service, validar JWT do Keycloak/Cognito (plugin OIDC do Kong). Services seguem lendo só `X-User-Id`.

## Critérios de aceite

- [ ] Register/login devolvem JWT HS256 com `iss`, `sub` (id de `auth.users`) e `exp`.
- [ ] POST review sem token → 401; com token → chega ao review com `X-User-Id` = `sub`.
- [ ] `X-User-Id` enviado pelo cliente é descartado.
- [ ] Excesso de requests → 429.
- [ ] GET de busca funciona via Kong.

## Definition of Done

Kong é o único entrypoint local documentado; auth service é o único emissor de JWT; `JWT_SECRET` via env (não commitado); contrato pronto para o frontend (story 11).
