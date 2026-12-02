# Contract: Local cluster deploy

Caller-visible rules for installing the lab on the free local cluster. Shapes: [data-model.md](../data-model.md). Decisions: [research.md](../research.md).

## Command

The supported deploy is:

```text
make k8s/deploy TAG=<revision>
```

`TAG` defaults to `local`. The command:

1. Builds `business`, `review`, and `migrate` for that tag if `image.registry` is empty, then `minikube image load`s the three images.
2. Applies ConfigMaps from `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` into namespace `bizfinder`.
3. When release `bizfinder` is not installed yet, `helm upgrade --install bizfinder infra/k8s/bizfinder -n bizfinder --create-namespace` with apps disabled, and waits until Postgres is ready. A later deploy skips this call so Helm does not delete the serving Deployments.
4. Waits until StatefulSet `db` is Ready, without rendering apps disabled, then runs the upgrade with apps enabled. Hooks run, then Deployments roll. The Kong pod template carries the sha256 of `infra/kong/kong.yml`, so a changed declarative file rolls Kong. The realm file is not a rollout trigger: startup import skips a realm that already exists.

A raw first `helm upgrade --install` that already enables apps is not the supported path: the `pre-install` hooks would run before Postgres exists.

Passwords are read from `.env` and passed as `--set-string` on every Helm call this command makes. The data call needs them: Postgres rejects an empty `POSTGRES_PASSWORD` while initializing. They are not written to the chart. `KEYCLOAK_DB_PASSWORD` is a separate Secret key. When `secrets.keycloakDbPassword` is empty, that key copies `POSTGRES_PASSWORD`.

## Revision

| Workload | Image |
|----------|--------|
| business | `<registry/>business:<TAG>` |
| review | `<registry/>review:<TAG>` |
| migrate hook | `<registry/>migrate:<TAG>` |
| Kong, Keycloak, Postgres, Redis | the pinned official images in [research.md](../research.md) R3 and R4 |

Empty `image.registry` means the short local names. `pullPolicy` is `IfNotPresent`. A missing image fails the deploy. On an upgrade, the previous tag keeps serving.

## Order

| Step | When | Effect of failure |
|------|------|-------------------|
| Data workloads and Secret | Make step 3 | Deploy stops. No domain pod serves the new tag |
| Job `bootstrap` (weight `-10`) | Make step 4, before Deployments | Helm upgrade fails. Previous Deployments stay |
| Job `migrate` (weight `-5`) | After bootstrap succeeds | Helm upgrade fails. Previous Deployments stay. A dirty marker is cleared only by `make k8s/migrate-force VERSION=<n>` |
| Deployments | After both Jobs succeed | This tag serves traffic once `/health` passes |

Bootstrap may be run again. Creating role `keycloak` or database `keycloak` when they exist is success.

Domain pods do not run migrations. `jobs.failMigration=true` forces the migrate Job to exit 1 and is how the failed-upgrade rule is proved. The default deploy leaves it `false`.

## Public door

| From the developer machine | Destination |
|----------------------------|-------------|
| Ingress, class `nginx`, after `minikube tunnel` | Kong Service port 8000 |
| `GET /api/businesses` | public read, HTTP 200 after a successful deploy |
| `kubectl port-forward -n bizfinder svc/keycloak 8080:8080` | identity at `http://localhost:8080/realms/bizfinder` |
| business or review Service from outside the cluster | not published |
| Kong admin port 8001 | not a Service and not an Ingress |

Host port 8080 must be free for the port-forward. Stop a Compose gateway that already publishes Keycloak on 8080 before that check.

## Flags that default off

| Value | Default | When true |
|-------|---------|-----------|
| `search.enabled` | `false` | Elasticsearch joins the data step and `ELASTICSEARCH_URL` is set |
| `localstack.enabled` | `false` | LocalStack Community joins the namespace. No license key. No AWS account |
| `jobs.failMigration` | `false` | Migrate hook exits 1. `make k8s/deploy JOBS_FAIL_MIGRATION=true` sets this |

Kafka, Debezium, the frontend, and the metrics stack have no flag in this chart. The runbook states they stay on Compose or out of this feature.

## Settings that can change without rewriting workloads

| Value | This lab | Later cloud note only |
|-------|----------|------------------------|
| `image.registry` | empty, or `ghcr.io/<owner>` | another registry |
| `image.tag` | `local` or a commit identifier | the same field |
| `ingress.className` | `nginx` | another class |
| `storageClass` | `standard` | another class |

This feature does not apply those later-cloud values and does not create a cloud account.

## Teardown

| Command | Removes |
|---------|---------|
| `kubectl delete namespace bizfinder` | the lab namespace and its volumes |
| `minikube delete` | the whole local cluster |

Neither command targets a paid cloud resource. The deploy does not create one.
