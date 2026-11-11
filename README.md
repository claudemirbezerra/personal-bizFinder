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

Um único database. Três schemas separam os domínios. As migrations usam nomes qualificados (`auth.users`, `business.businesses`, `review.reviews`), então o `DATABASE_URL` das migrations fica sem `search_path` e a tabela `schema_migrations` permanece em `public`.

Business e review services usam o mesmo `DATABASE_URL` e só mudam o `search_path` (ou qualificam o nome da tabela no SQL).

| Serviço | search_path | Tabelas que lê/escreve |
|---------|-------------|-------------------------|
| migrations | `public` (padrão) | todas, com nome qualificado |
| business | `business` | `businesses` |
| review | `review` | `reviews`; FKs para `auth.users` e `business.businesses` |

```
# business service
postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/${POSTGRES_DB}?sslmode=disable&options=-csearch_path%3Dbusiness

# review service
postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:5432/${POSTGRES_DB}?sslmode=disable&options=-csearch_path%3Dreview
```

```mermaid
erDiagram
  auth_users ||--o{ review_reviews : "user_id RESTRICT"
  business_businesses ||--o{ review_reviews : "business_id RESTRICT"

  auth_users {
    bigint id PK
    citext email UK
    text password_hash
    timestamptz created_at
  }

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
    bigint user_id FK
    bigint business_id FK
    smallint rating
    text comment
    timestamptz created_at
    timestamptz updated_at
  }
```

| Schema | Tabela | Regras |
|--------|--------|--------|
| `auth` | `users` | schema atual do MVP anterior: `email` único e `password_hash` bcrypt. A story 08 remove esta tabela; login passa a ser Keycloak |
| `business` | `businesses` | índices em `category`, `city` e GIN `pg_trgm` em `name`; `avg_rating` / `review_count` / `ranking_score` atualizados no create de review — fórmula em [`review-bizfinder/README.md`](review-bizfinder/README.md) |
| `review` | `reviews` | `rating` entre 1 e 5; `UNIQUE (user_id, business_id)`; `ON DELETE RESTRICT` nas duas FKs |

A migration `000004_seed` insere 2 usuários (`ada@example.com`, `grace@example.com`, senha `password`) e 3 negócios para smoke test local.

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

