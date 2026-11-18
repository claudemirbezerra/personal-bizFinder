# Personal bizfinder
- Projeto para simular uma arquitetura que atende o system design da bizfinder (busca e ranqueamento de empresas na região)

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

Na janela fixa de 60 segundos a cota é 30 chamadas por endereço quando não há `Authorization`, e 120 chamadas por valor exato de `Authorization`. Só `POST /api/businesses/{id}/reviews` exige sign-in. `GET /api/businesses`, `GET /api/businesses/search`, `GET /api/businesses/{id}`, `POST /api/businesses`, `GET /api/businesses/{id}/reviews` e `GET /api/reviews/{id}` seguem sem token. A story 13 ainda é dona do sign-in nas escritas de negócio e nas chamadas que pulam o Kong.

A origem padrão do browser é `http://localhost:5173`.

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

[![Business CI](https://github.com/claudemirbezerra/personal-yelp/actions/workflows/business-ci.yml/badge.svg)](https://github.com/claudemirbezerra/personal-yelp/actions/workflows/business-ci.yml)

Workflow: [`.github/workflows/business-ci.yml`](.github/workflows/business-ci.yml)

| Evento | Comportamento |
|--------|----------------|
| **Pull request** em `business-bizfinder/**` ou `infra/migrate/**` | unit, integration e e2e; build das imagens **sem** push |
| **Push em `main`** (sem path filter) | mesmos testes; push de `business` e `migrate` para o GHCR com a mesma tag `${{ github.sha }}` |

Imagens GHCR (tag = SHA do commit):

- `ghcr.io/<owner>/business:<sha>`
- `ghcr.io/<owner>/migrate:<sha>`

Auth: só o `GITHUB_TOKEN` padrão do Actions, com `packages: write` no job de build/push. Nenhum secret extra.

Builds locais (paridade com o CI):

```
make docker/build-business
make docker/build-migrate
```

Tag padrão `local` (`business:local`, `migrate:local`). Override: `make docker/build-business IMAGE_TAG=dev`.

