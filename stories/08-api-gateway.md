# 08 — API Gateway Kong + Keycloak

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-08` |
| Prioridade | P0 (produto integrado) |
| Dependências | [02](02-database-schema.md), [03](03-business-service.md), [04](04-review-service.md); Redis da [01](01-local-docker.md) |
| Agente sugerido | `gateway` |
| Repos/artefatos | `infra/keycloak/`, `infra/kong/` |

## User story

Como **cliente (frontend)**, quero **um único ponto de entrada para as APIs, com login no Keycloak e limite de taxa**, para **chamar business e review com segurança e sem sobrecarregar os serviços**.

## Contexto técnico

O edge continua **Kong Gateway OSS** em modo DB-less (config declarativa). Kong roteia, aplica CORS, rate limit e validação do access token, e é o único componente que escreve `X-User-Id` para os serviços.

Quem cria usuário, guarda senha e emite token é o **Keycloak**, não um serviço Go. Não existe `services/auth`. O review service continua confiando só no header (story 04). O valor do header é o claim `sub` do access token: um **UUID** do Keycloak, não o `id` numérico de `auth.users`.

### Por que Keycloak + Kong OSS

| Opção | Uso neste projeto |
|-------|-------------------|
| Só no frontend | Insuficiente — APIs ficam abertas |
| Serviço Go (`register`/`login`, bcrypt, HS256) | Reimplementa IdP; deixou de ser a decisão |
| Gateway Go (chi) com proxy, JWT e rate limit | Reimplementa o que o Kong já faz |
| Plugin `openid-connect` do Kong | Valida JWKS e `aud` sozinho, mas é **Kong Enterprise** |
| **Keycloak + Kong OSS** | Keycloak: realm, usuário, senha, OIDC, RS256. Kong: rota, CORS, 429, validar assinatura, injetar `X-User-Id` |

O plugin `jwt` do OSS não busca o JWKS. A chave pública do realm entra na credential do consumer. O `iss` do token identifica esse consumer; o usuário vai no `sub`. Rotação de chave do Keycloak exige atualizar a credential. O volume do Keycloak persiste a chave para o `start-dev` não gerar outra a cada subida.

O browser fala com o Keycloak (authorization code + PKCE). As chamadas de negócio e review vão ao Kong com `Authorization: Bearer`. Kong não faz proxy do admin nem da tela de login.

## Tasks

1. **Keycloak no Compose**
   - Imagem oficial `quay.io/keycloak/keycloak`, `start-dev`, porta publicada no host (8080).
   - Admin só por env (`KC_BOOTSTRAP_ADMIN_USERNAME` / `KC_BOOTSTRAP_ADMIN_PASSWORD`), não commitado.
   - `KC_HOSTNAME=localhost` para o `iss` do token ser `http://localhost:8080/realms/bizfinder` — o mesmo valor que o browser e a credential do Kong usam.
   - Volume para o data dir do `start-dev`.
   - Realm `bizfinder` importado de `infra/keycloak/bizfinder-realm.json` (não configurar o realm só pelo console).
   - Client público `web`: Standard Flow, PKCE S256, redirect do Vite. Registration ligada.
   - Client `bizfinder-api` como audience do access token (`aud`), para o front pedir esse audience.
   - Sem roles no MVP: qualquer access token válido do realm autoriza escrita.
   - Usuários de smoke no realm, no lugar do seed SQL: `ada@example.com` e `grace@example.com`, senha `password`.

2. **Trocar a identidade no Postgres**
   - Migration: `review.reviews.user_id` deixa de ser `bigint` com FK para `auth.users` e passa a ser `uuid` (o `sub`). Unique `(user_id, business_id)` permanece.
   - Remover `auth.users` (senha e e-mail de login ficam no Keycloak).
   - Ajustar o seed `000004` para não inserir mais usuário local.

3. **Kong no Compose (DB-less)**
   - Imagem oficial `kong`; `KONG_DATABASE=off` e config em `infra/kong/kong.yml`.
   - Proxy publicado para o host. Admin API só na rede Docker, sem publicar no host.
   - Upstreams: `business` e `review` pelos nomes do Compose. Keycloak não é upstream do Kong.

4. **Roteamento**
   - `/api/businesses/**` → business service.
   - `/api/businesses/{id}/reviews` e `/api/reviews/**` → review service, com **prioridade maior** que o prefixo de business.
   - Remover o prefixo `/api` antes do upstream (os serviços expõem `/businesses` e `/reviews`, não `/api`).
   - CORS (`cors`) com origem configurável para o React. O browser também chama o Keycloak direto; o CORS do realm precisa liberar a origem do Vite.

5. **JWT no Kong**
   - Um consumer. Credential JWT: `algorithm: RS256`, `key` = `iss` (`http://localhost:8080/realms/bizfinder`), `rsa_public_key` = chave pública do realm.
   - `claims_to_verify` inclui `exp`.
   - Plugin `jwt` só nas rotas protegidas: writes (`POST`/`PUT`/`PATCH`/`DELETE`), em especial `POST .../reviews`.
   - Públicas: `GET` de busca/listagem e `GET` de reviews. Login e cadastro não passam pelo Kong.
   - Em toda rota proxiada para business/review, remover `X-User-Id` vindo do cliente (`request-transformer`).
   - Nas rotas protegidas, um `pre-function` (roda depois do `jwt`) grava `X-User-Id` com o `sub` do token já validado. O cliente não consegue forjar esse header.

6. **Rate limiting**
   - Plugin `rate-limiting` do Kong, `policy: redis`, Redis do Compose.
   - Resposta **429** com `Retry-After` (comportamento do plugin).
   - Anônimos: `limit_by: ip`.
   - Autenticados: `limit_by: header` no `Authorization` (um balde por access token). `limit_by: consumer` não serve: há um consumer só (o realm), e o limite juntaria todos os usuários. O OSS não chaveia por `sub`; sliding window por usuário fica para Kong Enterprise (`rate-limiting-advanced`) ou plugin próprio.

7. **Testes**
   - Smoke no Compose (curl ou teste de integração): token pelo endpoint do realm (`/realms/bizfinder/protocol/openid-connect/token`, usuário do realm); POST review sem token → 401; com token → review recebe `X-User-Id` igual ao `sub` e ignora um `X-User-Id` enviado pelo cliente; excesso de requests → 429; GET de busca via Kong.
   - Não há `go test` de auth: a emissão é do Keycloak.

## Critérios de aceite

- [ ] Login no realm `bizfinder` devolve access token RS256 cujo `iss` é o do realm e cujo `sub` é UUID.
- [ ] POST review sem token → 401; com token → chega ao review com `X-User-Id` = `sub`.
- [ ] `reviews.user_id` persiste esse UUID; não há `auth.users` nem `password_hash` no Postgres da aplicação.
- [ ] `X-User-Id` enviado pelo cliente é descartado.
- [ ] Excesso de requests → 429.
- [ ] GET de busca funciona via Kong sem token.
- [ ] Nenhum módulo `services/auth`.

## Definition of Done

Kong é o entrypoint das APIs de negócio e review; Keycloak é o único emissor de token; realm versionado em `infra/keycloak/`; admin do Keycloak via env (não commitado); contrato `X-User-Id` = `sub` pronto para o frontend (story 11).
