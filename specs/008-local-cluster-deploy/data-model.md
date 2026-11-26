# Data Model: Local Cluster Deploy

No new Postgres table and no new migration file. Shared migrations under `infra/migrate/migrations` are applied as they exist, including seed `000004`. Entity rules for the deploy are in [contracts/cluster-deploy.md](./contracts/cluster-deploy.md). Decisions: [research.md](./research.md).

## Local cluster package

The Helm release `bizfinder` in namespace `bizfinder`.

| Piece | Rule |
|-------|------|
| Chart | `infra/k8s/bizfinder` |
| Namespace | `bizfinder` |
| Release | `bizfinder` |
| Swappable settings | `image.registry`, `image.tag`, `ingress.className` (default `nginx`), `storageClass` (default `standard`) |
| Default workloads | Postgres, Redis, business, review, Kong, Keycloak |
| Off unless enabled | Elasticsearch (`search.enabled`), LocalStack (`localstack.enabled`) |
| Not in this package | Kafka, Debezium, the frontend, the observability profile, a real cloud account |

Relationships:

- One package revision runs at a time in the namespace.
- Secrets and data workloads belong to the release and exist before hook Jobs run.
- ConfigMaps for Kong and the realm are applied from `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` and mounted, not copied.

## Revision identifier

The tag shared by the business, review, and migrate images of one deploy.

| Piece | Rule |
|-------|------|
| Value | Make `TAG`. Default `local`. A published deploy uses the spec 006 commit identifier |
| Local names | `business:<tag>`, `review:<tag>`, `migrate:<tag>` after `minikube image load` |
| Remote names | `ghcr.io/<owner>/business:<tag>`, `review`, `migrate` when `image.registry` is set |
| Pull | `IfNotPresent`. No pull secret unless `image.pullSecret` names one created outside git |

State of a deploy attempt:

```text
images missing --> deploy fails, previous revision keeps serving
images loaded + hooks succeed --> that tag is the serving revision
hooks fail --> deploy fails, previous revision keeps serving
first install + hooks fail --> domain workloads do not serve that tag
```

## Startup task

An ordered hook Job. Both use `backoffLimit: 1` and `hook-delete-policy: before-hook-creation,hook-succeeded`.

| Order | Name | Weight | Success means |
|-------|------|--------|----------------|
| 1 | `bootstrap` | `-10` | Role `keycloak` and database `keycloak` exist on `db`. Running again is success |
| 2 | `migrate` | `-5` | `migrate up` applied every file under `/migrations`, including `000004` |

`jobs.failMigration=true` makes the migrate task exit 1. That value is the drill, default `false`.

Dirty marker:

```text
migrate up fails --> schema_migrations.dirty = true --> later up is refused
force VERSION=<last good> --> dirty cleared, version set, no schema change
next deploy --> migrate up runs again
```

`make k8s/migrate-force` only does the force step. It does not drop the database and it does not delete the cluster.

## Shared database

Postgres 16.3, Service `db`, one PVC.

| Piece | Rule |
|-------|------|
| Application database | `POSTGRES_DB` from `.env` |
| Identity database | `keycloak`, owner role `keycloak` |
| Schemas | `business` and `review` come from migrations. Identity data is not in those schemas |
| Connection | `postgres://<user>:<pass>@db:5432/<POSTGRES_DB>?sslmode=disable` |
| Survival | PVC survives a pod restart. `minikube delete` or deleting the namespace removes it |

## Cache

Redis 7, Service `redis:6379`, PVC on `/data`, append-only on. Kong and the domain services use `redis://redis:6379/0`. Restart of the Redis pod keeps the volume.

## Search store

Optional. `search.enabled=false` by default. When true: Elasticsearch 8.19.0, single node, security disabled, its own PVC, and `ELASTICSEARCH_URL=http://elasticsearch:9200`. When false the URL is empty and business answers search from Postgres. Change capture is not a cluster workload.

## Public entry

Kong 3.9.0, Service `kong` port 8000, declarative config from `infra/kong/kong.yml`. Admin listens on `127.0.0.1:8001` and is not an Ingress or a Service port. The only Ingress backend is `kong:8000`.

## Identity

Keycloak 26.8.2, Service `keycloak` port 8080. Issuer `http://localhost:8080/realms/bizfinder`. Reached from the developer machine by port-forward to that Service. Database `keycloak` on `db`. Realm imported from the existing file, including the key Kong already trusts.

## Local cloud stand-in

`localstack.enabled=false` by default. When true, one Service in the namespace fronts LocalStack Community. No license key. No real cloud account. The default public-read proof does not turn it on.

## Secret

One Secret, created before the hooks.

| Key | Present | Absent |
|-----|---------|--------|
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | yes | |
| `DATABASE_URL` | yes, host `db` | |
| `KC_BOOTSTRAP_ADMIN_USERNAME`, `KC_BOOTSTRAP_ADMIN_PASSWORD` | yes | |
| Keycloak DB password | yes | |
| `JWT_SECRET` | | not on any pod |

Values are injected from `.env` at deploy time. `values.yaml` does not contain them.
