# Research: 008-local-cluster-deploy

## R1 — One chart, two Helm calls, one Make command

**Decision**: Add `infra/k8s/bizfinder` and the command `make k8s/deploy TAG=<revision>`. The command does two `helm upgrade --install` calls against the same release name `bizfinder` in namespace `bizfinder`:

1. `--set workloads.apps=false` and wait until Postgres is ready. This creates Secrets, Postgres, and Redis (and Elasticsearch only when `search.enabled=true`). No hook Jobs and no domain Deployments.
2. `--set workloads.apps=true` with the same tag. The release already exists, so Helm runs `pre-upgrade` hooks and only then updates Deployments.

The data call runs only when release `bizfinder` is not installed yet. Repeating it later would render the chart without the Deployments, and Helm would delete the serving pods before the migration hook can fail closed. Before the apps upgrade, the command waits until StatefulSet `db` is Ready. Helm `--wait` on that upgrade starts only after the pre-upgrade hooks, and bootstrap has one retry, so a restarting database would fail the hook inside the 15 minute budget.

**Rationale**: Spec FR-015 asks for one documented command. Story 10’s Jobs are `pre-install,pre-upgrade` hooks. A Helm `pre-install` hook runs before any normal resource of that release exists, so a bootstrap Job cannot reach a Postgres defined in the same first install. A second call is an upgrade: Postgres is already Ready, `pre-upgrade` runs the hooks, and a hook failure aborts the upgrade before Deployments change. That is the spec’s failed-upgrade rule (FR-011). `helm uninstall` still tracks Postgres because it is a normal resource, not a hook.

**Alternatives considered**:

- One Helm call with Postgres itself as a hook — the next upgrade must delete the hook resource first, and `helm uninstall` leaves hook objects behind.
- An init container on business and review — story 10 forbids it; replicas would race.
- A second Helm release only for data — also works, but a later `helm upgrade` of the app release does not own the database. One release keeps uninstall and values in one place.
- Kind in GitHub Actions — spec FR-020 leaves that dry-run out of acceptance.

## R2 — Keep the Compose names the cluster calls

**Decision**: In namespace `bizfinder`, Services are named `db`, `redis`, `business`, `review`, `keycloak`, and `kong`. Business listens on 8080, review on 8081, Kong proxy on 8000, Keycloak HTTP on 8080. The Makefile applies ConfigMaps from `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` before Helm. The chart mounts those ConfigMaps and does not fork the files.

**Rationale**: `infra/kong/kong.yml` already targets `business:8080`, `review`, and `redis:6379`, strips `/api`, and trusts issuer `http://localhost:8080/realms/bizfinder` with the realm public key. Copying that file into the chart would split the source of truth. Short Service names resolve inside the namespace, so the declarative file works unchanged.

**Alternatives considered**:

- Rewrite Kong upstreams to `*.bizfinder.svc.cluster.local` — correct but a second config to drift from Compose.
- Rename Postgres to `postgres` — would force `DB_HOST_POSTGRES_WRITE` off the Compose value `db` for no gain. The Service is `db`.

## R3 — Durable data workloads

**Decision**: Postgres 16.3 and Redis 7 are single-replica StatefulSets with volume claim templates. Redis runs with append-only enabled. Elasticsearch 8.19.0 is the same shape, rendered only when `search.enabled=true` (default `false`). Storage class value defaults to `standard` (minikube’s provisioner). `search.enabled=false` sets `ELASTICSEARCH_URL` empty; the business service already treats that as “answer from Postgres”.

**Rationale**: Spec FR-004 requires database and cache data to survive a restart of that workload. A Deployment with a loose PVC is easier to detach from the wrong pod; a StatefulSet binds `data-<name>-0`. Search stays off the default proof because story 10 makes it a profile and the public read does not need it. CDC (Kafka, Debezium Connect) is not templated.

**Alternatives considered**:

- Postgres as a Deployment — works with one replica, weaker name stability for the volume.
- Always deploy Elasticsearch — spends RAM on the 6–8 GB floor for a path the default proof does not call.
- Put Kafka in the cluster — story 10 leaves it on the Compose `cdc` profile.

## R4 — Identity database, same issuer

**Decision**: Keycloak 26.8.2 runs `start-dev --import-realm` with the Compose hostname settings (`KC_HOSTNAME=http://localhost:8080`, `KC_HOSTNAME_STRICT=false`, `KC_HTTP_ENABLED=true`, `KC_HEALTH_ENABLED=true`) plus `KC_DB=postgres` pointed at database `keycloak` on Service `db`. The bootstrap hook creates role `keycloak` and database `keycloak` when they are missing. The realm file, which already contains the key pair Kong trusts, is mounted at the import path. The developer reaches identity with `kubectl port-forward -n bizfinder svc/keycloak 8080:8080`. No Ingress rule serves Keycloak.

**Rationale**: Spec FR-009 and spec 005 require the issuer `http://localhost:8080/realms/bizfinder`. An Ingress hostname would publish a different issuer and break the static Kong credential. Port-forward keeps that URL on the developer machine. The identity database on the shared instance is what story 10 asks for; Compose can keep the dev-file volume. Import uses the existing realm file so the public key in `kong.yml` still matches. A second start must tolerate an already imported realm (Keycloak ignore-existing import). The bootstrap SQL is idempotent (`WHERE NOT EXISTS`), which is FR-006.

**Alternatives considered**:

- Leave Keycloak on the dev-file volume inside the cluster — ignores the spec’s identity database.
- Publish Keycloak on the nginx Ingress — changes the issuer unless every client uses `localhost`, which the addon does not guarantee.
- Optional admin Ingress on another host — spec allows it and says it must not change the issuer. Leaving it out avoids a second URL. Admin and the token endpoint are both on the port-forward.

## R5 — Hook Jobs

**Decision**:

| Job | Annotations | Command |
|-----|-------------|---------|
| `bootstrap` | `pre-install,pre-upgrade`, `hook-weight: "-10"`, `hook-delete-policy: before-hook-creation,hook-succeeded`, `backoffLimit: 1` | `postgres:16.3` image runs idempotent `psql` against `db` |
| `migrate` | same, `hook-weight: "-5"` | `migrate -path /migrations -database "$DATABASE_URL" up`, or `exit 1` when `jobs.failMigration=true` |

Both Jobs share the release Secret (normal resource, created in step 1 of R1). The migrate image is the chart’s migrate tag. Failed Jobs stay for logs because `hook-failed` is not a delete policy. The next attempt uses `before-hook-creation`. Domain pods have no migration init container.

**Rationale**: These are the story 10 hook settings, and they match spec FR-007, FR-012, and the assumption block. On the supported Make path only `pre-upgrade` fires (R1), and the annotations still include `pre-install` so a cluster that already has this release’s database behaves the same way. `jobs.failMigration` is the quickstart drill for “a bad migration does not roll images”. Default is `false`. `backoffLimit: 1` stops infinite retries.

**Alternatives considered**:

- `post-install` migrate — Deployments would already exist.
- Helm hook on the Deployments to scale from zero — more moving parts than a hook Job the story already names.
- `backoffLimit: 3` — spec says a failed task is not retried without limit; one retry bucket is the story’s number.

## R6 — One tag, loaded locally

**Decision**: `image.tag` is the Make `TAG` (default `local`, same default as `IMAGE_TAG`). `image.registry` empty means the pod image names are `business`, `review`, and `migrate`. `make k8s/deploy` depends on `docker/build-business`, `docker/build-review`, and `docker/build-migrate`, then `minikube image load` for those three tags, then the Helm steps. `image.pullPolicy` is `IfNotPresent`. Setting `image.registry` to `ghcr.io/<owner>` selects the spec 006 names and does not load. No `imagePullSecret` is rendered unless `image.pullSecret` is set, and that secret is created outside git.

**Rationale**: Spec FR-014 makes the loaded path the unpaid proof. The three local tags are what `make docker/build-*` already produces. GHCR stays available for a free pull of an already published SHA. Immutable tags plus `IfNotPresent` avoid a registry call when the image is already loaded.

**Alternatives considered**:

- `eval $(minikube docker-env)` and rebuild — story 10 allows it; load is enough and reuses the images the pipeline proof already builds.
- `imagePullPolicy: Always` — forces a registry contact and breaks the no-login proof.
- Commit a GHCR pull secret — spec forbids committed credentials.

## R7 — LocalStack stays off

**Decision**: `localstack.enabled` defaults to `false` and the template is omitted. The runbook says: no current workload calls AWS (the only AWS workflow is the legacy `publish-ecr.yml`, which this feature does not run). If a later proof step needs a cloud API, set the flag, run `localstack/localstack` Community with no license key, and point only that step at the in-cluster Service. Do not use LocalStack Cloud, LocalStack Pro, or a real AWS account.

**Rationale**: Application code and this chart’s default path use Postgres, Redis, and optional Elasticsearch. Spec FR-021 requires the stand-in to stay off until a step needs it, and to be free and reachable from the cluster when it is on. Shipping a disabled template means the reachability path is a value, not a future rewrite.

**Alternatives considered**:

- Start LocalStack in the default install — spends RAM and pretends there is an AWS dependency the lab does not have.
- Document LocalStack only in prose, with no template — the flag would be invented later, under time pressure, and might point at real AWS.
- LocalStack on the host with `host.minikube.internal` — works, but a Service inside the namespace is the same reachability story as Redis and is easier to tear down with the namespace.

## R8 — Probes, secrets, and the dirty marker

**Decision**: Business and review readiness and liveness are `httpGet` `/health` on their listen ports. When a `/ready` route exists, switch the readiness path in values (`probe.readyPath`, default `/health`). Kong readiness is TCP 8000. Kong admin listens on `127.0.0.1:8001` and has no Service port. Keycloak readiness is TCP 9000, matching the Compose healthcheck. Postgres uses `pg_isready`. Redis uses `redis-cli ping`.

Secrets are rendered from `--set-string` values the Makefile reads from `.env` (`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `KC_BOOTSTRAP_ADMIN_USERNAME`, `KC_BOOTSTRAP_ADMIN_PASSWORD`). Both Helm calls receive those values. The data call needs a non-empty `POSTGRES_PASSWORD`: the Postgres image refuses to initialize without one, and the chart does not enable trust authentication. `DATABASE_URL` is built in the chart as `postgres://<user>:<pass>@db:5432/<db>?sslmode=disable`, with each component percent-encoded and spaces encoded as `%20`. The Keycloak DB password is a separate key in that Secret. An empty `secrets.keycloakDbPassword` copies `POSTGRES_PASSWORD` into that key; a non-empty value overrides it. `values.yaml` keeps those fields empty. Nothing from `.env` is committed.

Dirty recovery is `make k8s/migrate-force VERSION=<n> TAG=<revision>`. It runs the migrate image once with `migrate ... force <n>` and the same `DATABASE_URL` Secret. As in the root README, that only updates `schema_migrations`. The developer then runs `make k8s/deploy` again.

**Rationale**: `/health` is the route both services already expose. Story 12’s `/ready` is a value change, not a dependency. Binding Kong admin to localhost keeps it off the Ingress. The force command is the README rule, executed with the migration package instead of the host CLI.

**Alternatives considered**:

- A new `/ready` handler in this feature — pulls story 12 into scope.
- Publish Kong admin on a ClusterIP “for debugging” — spec FR-020 keeps that interface off the public door. `kubectl exec` or a local port-forward done by hand is enough and is not part of the chart.
- Store the lab password in `values.yaml` — would commit a secret.

## R9 — Ingress and the machine floor

**Decision**: The chart’s only Ingress uses class `nginx`, backend `kong:8000`, path `/`. The runbook enables `minikube addons enable ingress` and uses `minikube tunnel` so the developer can `curl` the public read on port 80. Metrics-server is mentioned as optional and is not required. The runbook states the fresh-cluster floor `minikube start --cpus=4 --memory=8192` and tells the developer to keep an already running cluster. `minikube delete` is the full teardown. `kubectl delete namespace bizfinder` removes the lab namespace when the cluster should stay.

**Rationale**: Spec FR-010’s public door is the ingress in front of Kong, not a host port on business or review. The user already has minikube running; the proof must not require deleting it. 4 CPU and 6–8 GB is the story’s floor when entry, identity, and the search store share the machine. The default install leaves search off, so the same floor is sufficient and is what the runbook records.

**Alternatives considered**:

- `NodePort` on Kong and no ingress addon — skips the ingress learning goal in story 10.
- Require `minikube delete` before the proof — throws away the cluster the user already started.
