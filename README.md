# Personal bizfinder
- Projeto para simular uma arquitetura que atende o system design da bizfinder (busca e ranqueamento de empresas na região)

# Segurança / só laboratório

Este repositório é um **lab local de portfólio**, não um template de produção.

- Credenciais reais ficam só no `.env` (gitignored). Use `.env.example` como modelo.
- O realm em `infra/keycloak/bizfinder-realm.json` inclui um par de chaves RSA fixo para o Kong validar JWT no localhost. Trate essa chave como **queimada** assim que o repo for público: não reutilize em ambiente compartilhado; regenere antes de qualquer uso fora deste lab.
- Usuários de demo (`ada@example.com`, `grace@example.com`, senha `password`) e defaults de Compose/Helm são só para máquina local.
- Elasticsearch no Compose sobe sem autenticação (`xpack.security.enabled=false`). Não exponha essa stack na internet.

# Create local infra
- `make deps/up` sobe Postgres, Redis e Elasticsearch e aplica as migrations. Kafka e Connect ficam desligados.
- `make deps/cdc` sobe essa stack e o profile `cdc` (Kafka, Debezium Connect e o registro dos conectores).

O Postgres do dia a dia já nasce com `wal_level=logical`. Se o volume `db_data` foi criado antes dessa configuração, recrie só o container `db` para o parâmetro passar a valer. Não apague o volume `db_data`.

```bash
cd infra && docker compose --env-file ../.env up -d --force-recreate --no-deps db
```

A busca e o rebuild do índice estão em [`business-bizfinder/README.md`](business-bizfinder/README.md). `make reindex/search` recria o índice `businesses` a partir do catálogo.

# Entrada pública

`make gateway/up` sobe Keycloak, Kong e as duas APIs em cima do Postgres, Redis e Elasticsearch do laboratório. Não entra gateway pago nem provedor de identidade pago. `make gateway/down` para esse profile e mantém os volumes.

A porta do visitante é `http://localhost:8000`. O issuer é `http://localhost:8080/realms/bizfinder`. O pedido de token vai direto ao Keycloak, não passa pelo Kong.

As pessoas de laboratório são `ada@example.com` e `grace@example.com`, senha `password`. O usuário e a senha de administrador do Keycloak ficam só no ambiente (`KC_BOOTSTRAP_ADMIN_USERNAME` e `KC_BOOTSTRAP_ADMIN_PASSWORD` no `.env`, que não vai para o git).

Na janela fixa de 60 segundos a cota é 30 chamadas por endereço quando não há `Authorization`, e 120 chamadas por valor exato de `Authorization`.

Toda escrita exige access token do Keycloak (`Authorization: Bearer ...`); toda leitura segue pública. A regra é default-deny: qualquer `PUT`/`PATCH`/`DELETE` e `POST` sob `/api/businesses` e `/api/reviews` exige token, mesmo que ainda não exista rota no serviço (sem token a resposta é `401` no Kong, não `404`).

| Método e caminho | Acesso |
|------------------|--------|
| `GET /api/businesses` | público |
| `GET /api/businesses/search` | público |
| `GET /api/businesses/{id}` | público |
| `GET /api/businesses/{id}/reviews` | público |
| `GET /api/reviews/{id}` | público |
| `POST /api/businesses` | autenticado |
| `POST /api/businesses/{id}/reviews` | autenticado |
| `PUT`, `PATCH`, `DELETE` em `/api/businesses/...` | autenticado |
| `POST`, `PUT`, `PATCH`, `DELETE` em `/api/reviews/...` | autenticado |
| `OPTIONS` nas rotas de leitura | respondido pelo Kong (CORS), sem token |

Os serviços não leem o token. Eles esperam `X-User-Id` (o UUID do `sub`, que o Kong grava depois de validar o token) só nas escritas e respondem `401` sem ele, ou se ele não for um UUID. Leituras seguem sem token nem header. Um `X-User-Id` enviado pelo cliente é removido no Kong, então só vale o do token. O negócio não guarda dono; a avaliação guarda o autor. Contrato completo: `specs/011-auth-on-writes/contracts/write-routes.md`.

A origem padrão do browser no dia a dia é `http://localhost:5173`. No cluster a página abre em `http://localhost`, porque esse endereço é um contexto seguro e o PKCE funciona. `http://web.local` continua liberado no Kong e no client `web` para quem trocar o host do chart. Esses endereços podem ser acrescentados num realm que já está no ar, no lugar, como na seção 2 de `specs/009-web-experience/quickstart.md`.

Se `infra/keycloak/bizfinder-realm.json` mudar depois do primeiro import, apague o volume `keycloak_data` e suba de novo. O import não altera um realm que já existe. `make deps/down` é o comando que remove os volumes, inclusive `keycloak_data`.

# Migrations

O Postgres precisa estar no ar. Os alvos do `Makefile` leem `DATABASE_URL` do `.env`. O bash expande `${POSTGRES_USER}`, `${POSTGRES_PASSWORD}` e `${POSTGRES_DB}` na hora de carregar o arquivo.

```
DATABASE_URL=postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/${POSTGRES_DB}?sslmode=disable
```

Requer o CLI [golang-migrate](https://github.com/golang-migrate/migrate). Os SQL ficam em `infra/migrate/migrations`.

- `make migrate-up` — aplica as migrations pendentes.
- `make migrate-down` — reverte a última migration.
- `make migration nome_da_migration` — cria o par `up`/`down` numerado.

Se um `up` falhar, o migrate marca essa versão como dirty e recusa o próximo `up` (`Dirty database version N. Fix and force version.`). Force a última versão que aplicou com sucesso. Esse comando só atualiza `schema_migrations`; em seguida rode o `up` de novo.

```
make migrate-force VERSION=2
make migrate-up
```

# Schema

Um único database. Os schemas `business` e `review` separam o catálogo das avaliações. O schema `auth` e a extensão `citext` permanecem, mas não existe tabela `auth.users` nem coluna `password_hash`. Login e a senha de laboratório ficam no realm do Keycloak. As migrations usam nomes qualificados (`business.businesses`, `review.reviews`), então o `DATABASE_URL` das migrations fica sem `search_path` e a tabela `schema_migrations` permanece em `public`.

Business e review services usam o mesmo `DATABASE_URL` e só mudam o `search_path` (ou qualificam o nome da tabela no SQL).

| Serviço | search_path | Tabelas que lê/escreve |
|---------|-------------|-------------------------|
| migrations | `public` (padrão) | todas, com nome qualificado |
| business | `business` | `businesses` |
| review | `review` | `reviews`; `business_id` referencia `business.businesses`. `user_id` não tem chave estrangeira |

```
# business service
postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/${POSTGRES_DB}?sslmode=disable&options=-csearch_path%3Dbusiness

# review service
postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/${POSTGRES_DB}?sslmode=disable&options=-csearch_path%3Dreview
```

```mermaid
erDiagram
  business_businesses ||--o{ review_reviews : "business_id RESTRICT"

  business_businesses {
    bigint id PK
    varchar name
    text description
    varchar category
    varchar city
    varchar state
    varchar country
    float lat
    float lng
    numeric avg_rating
    int review_count
    numeric ranking_score
    timestamptz created_at
    timestamptz updated_at
  }

  review_reviews {
    bigint id PK
    uuid user_id
    bigint business_id FK
    smallint rating
    text comment
    timestamptz created_at
    timestamptz updated_at
  }
```

| Schema | Tabela | Regras |
|--------|--------|--------|
| `business` | `businesses` | índices em `category`, `city` e GIN `pg_trgm` em `name`; `avg_rating` / `review_count` / `ranking_score` atualizados no create de review — fórmula em [`review-bizfinder/README.md`](review-bizfinder/README.md) |
| `review` | `reviews` | `user_id` é `uuid NOT NULL`, sem chave estrangeira para tabela de login, único com `business_id` em `reviews_user_id_business_id_key`; `business_id` referencia `business.businesses` com `ON DELETE RESTRICT`; `rating` entre 1 e 5 |

A migration `000004_seed` insere só os três negócios de demonstração. As pessoas de laboratório existem no realm, não no Postgres.

# CI/CD

[![Business CI](https://github.com/claudemirbezerra/personal-bizFinder/actions/workflows/business-ci.yml/badge.svg)](https://github.com/claudemirbezerra/personal-bizFinder/actions/workflows/business-ci.yml)
[![Review CI](https://github.com/claudemirbezerra/personal-bizFinder/actions/workflows/review-ci.yml/badge.svg)](https://github.com/claudemirbezerra/personal-bizFinder/actions/workflows/review-ci.yml)

Workflows: [`.github/workflows/business-ci.yml`](.github/workflows/business-ci.yml) e [`.github/workflows/review-ci.yml`](.github/workflows/review-ci.yml). Os dois sobem só com `workflow_dispatch`. Não há trigger de pull request nem de push.

| Disparo | Comportamento |
|---------|----------------|
| **workflow_dispatch** em `main` | unit, integration e e2e; se passarem, publica as imagens desse workflow no GHCR com a tag `${{ github.sha }}` |
| **workflow_dispatch** fora de `main` | os mesmos testes e o build, com `push: false` |
| Pull request ou push | estes workflows não iniciam |

Business CI publica `business` e `migrate`. Review CI publica `review`. Uma revisão só é implantável quando os dois workflows passaram e as três tags existem para a mesma SHA.

Imagens GHCR (tag = SHA do commit):

- `ghcr.io/<owner>/business:<sha>`
- `ghcr.io/<owner>/review:<sha>`
- `ghcr.io/<owner>/migrate:<sha>`

Auth: só o `GITHUB_TOKEN` padrão do Actions, com `packages: write` no job de build/push. Nenhum secret extra.

[`.github/workflows/publish-ecr.yml`](.github/workflows/publish-ecr.yml) é o caminho legado de ECR. Continua só em `workflow_dispatch` e não faz parte deste gate.

Builds locais, sem login no GHCR e sem AWS. `IMAGE_TAG` padrão é `local`. `IMAGE_REGISTRY` padrão é `localhost:5000`.

```
make docker/build-business
make docker/build-review
make docker/build-migrate
```

`make docker/publish-local` é o substituto local de uma publicação bem-sucedida: sobe as três imagens para `$(IMAGE_REGISTRY)/business|review|migrate:$(IMAGE_TAG)`. Pule esse alvo quando algum check falhar. O registry descartável:

```
make docker/registry-up
make docker/publish-local IMAGE_TAG=local-proof
make docker/registry-down
```

