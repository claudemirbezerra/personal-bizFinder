# Feature Specification: Local Cluster Deploy

**Feature Branch**: `008-local-cluster-deploy`

**Created**: 2026-11-26

**Status**: Draft

**Input**: User description: "Especificar a story `stories/10-minikube-k8s.md`. Não subir nada que gere cobrança. Se a prova do fluxo precisar de infraestrutura paga, validar no cluster local gratuito que já está em execução. Se algum passo precisar de um elemento no formato AWS, usar um substituto local gratuito que o cluster alcance. No fim, abrir branch e pull request."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Bring the lab up on an empty local cluster (Priority: P1)

A developer starts from an empty shared database on a free local cluster and installs the lab once. The install creates the identity database, applies every shared migration, and only then serves the domain capabilities through the public entry. The developer reaches a public read from their own machine. No paid cloud account is involved.

**Why this priority**: This is the learning outcome of the story. Until a first install orders identity setup, migrations, and services, the cluster is not a stand-in for a later cloud deploy.

**Independent Test**: On a free local cluster that meets the documented machine floor, with an empty shared database and no paid cloud credentials, run the documented install. Confirm the identity database exists, migrations have been applied, and a public read through the public entry succeeds. Confirm the domain services were not serving before those startup tasks succeeded.

**Acceptance Scenarios**:

1. **Given** a free local cluster that meets the documented floor, the local entry is enabled, and the shared database is empty, **When** the developer runs the documented first install, **Then** the install creates the identity database and its user, applies every shared migration, and only then starts the domain services, the public entry, and identity.
2. **Given** that first install succeeded, **When** the developer requests a public read through the cluster entry point, **Then** the read succeeds, and the domain services are not reachable as a second public door.
3. **Given** that first install succeeded, **When** the developer checks identity, **Then** identity is reachable at the issuer the public entry already trusts, and a sign-in from that issuer is still acceptable to the entry.
4. **Given** the shared database or the cache is restarted after a successful install, **When** the workload comes back, **Then** the data that was stored is still there.
5. **Given** the identity database and its user already exist, **When** the developer installs or upgrades again, **Then** the run succeeds and does not fail because those objects are already present.
6. **Given** no paid cloud account, **When** the developer follows this scenario, **Then** the install does not create a paid cluster, a managed database, a managed cache, or a paid registry.

---

### User Story 2 - Keep the previous revision when startup fails (Priority: P1)

A developer upgrades the running lab. The new revision's startup task fails. The upgrade is reported as failed, and the domain services keep serving the revision they were already serving. On a first install, a failed startup task does not leave that revision serving.

**Why this priority**: A migration that breaks only at deploy is the failure the previous pipeline story exists to prevent, and this story is where that failure must stay contained.

**Independent Test**: Install a good revision, then upgrade with a migration that cannot be applied. Confirm the upgrade fails and a public read still returns the previous revision. Separately, fail the startup task on an empty database and confirm that revision never serves.

**Acceptance Scenarios**:

1. **Given** a revision is serving, **When** an upgrade's startup task fails, **Then** the upgrade is reported as failed and the domain services keep serving the previous revision.
2. **Given** an empty shared database, **When** the first install's startup task fails, **Then** the install is reported as failed and the domain services do not serve that revision.
3. **Given** the identity database was created and the migration task then failed, **When** the developer retries, **Then** the retry does not fail merely because the identity database already exists, and an upgrade still serves the previous revision until the new startup tasks succeed.
4. **Given** a migration is marked dirty, **When** the developer records the last version that applied successfully and retries, **Then** only that marker changes, the cluster is not deleted, and the next startup task can run.
5. **Given** a startup task has failed, **When** the developer runs the upgrade again, **Then** the new attempt replaces the failed task. A task that already succeeded does not block that next upgrade.
6. **Given** several copies of a domain service are running, **When** a revision is installed, **Then** migrations run once as a startup task of the install, not once inside each copy.

---

### User Story 3 - Deploy one revision with no registry login (Priority: P1)

A developer chooses one revision identifier and deploys it on the local cluster. The business capability, the review capability, and the migration package all use that identifier. The developer can do this with images already published by the versioned image pipeline, or by loading images into the local cluster. The loaded path needs no registry login and no paid account.

**Why this priority**: The previous story publishes one identifier for all three packages. This story is the place that identifier is consumed. The unpaid proof has to work when the developer does not log in to a registry.

**Independent Test**: Load locally built business, review, and migration packages that share one identifier, with no registry login, and complete the first-install proof. Repeat the documented upgrade command with a published identifier only when that pull stays inside free quota; the loaded path alone is enough to accept the feature.

**Acceptance Scenarios**:

1. **Given** business, review, and migration packages that share one revision identifier, **When** the developer runs the documented upgrade with that identifier, **Then** all three use that identifier and no component is left on another identifier.
2. **Given** those packages are loaded into the local cluster and the developer has no registry login, **When** the developer runs the same upgrade, **Then** the first-install proof succeeds and no paid registry is contacted.
3. **Given** the identifier is missing and the packages were not loaded, **When** the developer upgrades a cluster that is already serving, **Then** the upgrade fails and the previous revision keeps serving.
4. **Given** the versioned image pipeline, **When** this feature is used, **Then** that pipeline still only builds and publishes. It does not deploy to the cluster, and the developer does not log in to a cloud account to deploy.

---

### User Story 4 - Operate the cluster from the runbook (Priority: P2)

A developer who was not part of the install can start the cluster, or use one that is already running, reach the public entry, read the startup-task logs, recover a dirty migration, and delete the cluster. The same document says what stays on the fast day-to-day path, and that a future paid cloud is a settings change rather than new work in this feature.

**Why this priority**: The cluster is a practice environment. Without the runbook, the first install is not repeatable, and the boundary with the fast path and with a future cloud stays tribal knowledge.

**Independent Test**: Using only the cluster runbook, find the start steps, the already-running path, the upgrade command, the entry address, the startup-task logs, dirty recovery, the fast-path boundary, teardown, and the rule for a local stand-in of a cloud API. Follow teardown and confirm no paid resource remains, because none was created. Confirm the default install does not require that stand-in.

**Acceptance Scenarios**:

1. **Given** the cluster runbook, **When** a developer looks up start, an already-running cluster, upgrade, the entry address, startup-task logs, dirty recovery, or teardown, **Then** each topic is present and usable without a paid account.
2. **Given** the fast day-to-day path, **When** the developer reads the runbook, **Then** it states that the fast path stays the daily loop, that change capture stays on the fast path for this feature, and that the search store is an optional profile rather than part of the default install.
3. **Given** the runbook's future-cloud note, **When** the developer reads it, **Then** it says the same package is reused by changing image source, entry class, and storage class, and that this feature does not deliver that cloud.
4. **Given** a successful install, **When** the developer deletes the local cluster as the runbook describes, **Then** the lab cluster is gone and no paid cloud resource was created along the way.
5. **Given** a proof step that cannot be shown without a cloud API, **When** the developer follows the runbook, **Then** a free local stand-in serves that API, workloads on the cluster can call it, and no paid cloud account is used.
6. **Given** no proof step needs a cloud API, **When** the developer runs the default install, **Then** the local stand-in stays off and the install still succeeds.

---

### Edge Cases

- The machine is below the documented floor: the runbook states the floor, and a reproducible install is not guaranteed.
- The search profile is off: the default install succeeds without the search store. Search behavior that needs that store is outside this proof.
- Change capture is not on the cluster: that is the documented boundary, not a failed install.
- The local entry add-on is off: the public entry is not reachable until the runbook's entry step is done.
- The cluster is already running: the developer does not have to delete it before the install. The runbook covers that path.
- A startup task fails after the identity database was created: the release fails, the previous revision keeps serving on an upgrade, and the next attempt treats the existing identity database as success.
- The migration marker is dirty: recovery moves only the marker, then the upgrade is retried. The cluster is not deleted.
- The chosen revision has no loaded packages and no reachable published packages: the release fails. An upgrade keeps the previous revision.
- The registry would require a login the developer does not want to give: the loaded-image path is the required proof. Registry credentials are not stored in the repository.
- Several copies of a service are running: they do not each apply migrations.
- The identity admin screen is exposed: it uses a separate local address and does not change the issuer the entry already trusts. It is not required for acceptance.
- The public entry's own admin interface stays off the public door.
- The optional metrics add-on is absent: the install still succeeds.
- Local sample data that already ships with the migrations is applied on this local lab. This feature does not add a separate production seed policy.
- A dedicated ready signal does not exist yet: services withhold traffic until the existing health signal passes. When a dedicated ready signal exists, that signal is the one that gates traffic.
- A proof step would call a real cloud API: the free local stand-in serves that API and the cluster can reach it. The step fails closed when the stand-in is required and is not running. It does not fall through to a real cloud account.
- No proof step needs a cloud API: the default install succeeds with the stand-in left off.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A developer MUST be able to install the lab on a free local cluster from documented prerequisites, with no paid cloud account and no paid cluster.
- **FR-002**: The runbook MUST state the minimum machine size for a reproducible install, including the larger case where the optional search store shares the cluster.
- **FR-003**: The default install MUST run the domain services, the public entry, identity, the shared database, and the cache in one lab space on that cluster. The search store MUST stay out of the default install and MUST be available as a documented optional profile.
- **FR-004**: Data in the shared database and in the cache MUST survive a restart of that workload. When the search profile is on, search data MUST survive a restart of the search workload.
- **FR-005**: The first successful install against an empty shared database MUST create the identity database and its user when they are missing, MUST apply every shared migration, including the local sample data, and MUST start the domain services, the public entry, and identity only after those startup tasks succeed.
- **FR-006**: Creating the identity database and its user MUST be safe to repeat. A later install or upgrade MUST NOT fail because they already exist.
- **FR-007**: Migrations MUST run once, as a startup task of the install, before the new revision serves traffic. Copies of a domain service MUST NOT apply migrations themselves.
- **FR-008**: The database location and the identity admin secret MUST exist before the startup tasks run. Those secrets MUST NOT be stored in the repository. Domain services MUST NOT receive a shared signing secret.
- **FR-009**: Identity MUST keep its own database on the same shared database instance, outside the business and review schemas, and MUST keep the issuer the public entry already trusts. This feature MUST NOT introduce a second issuer.
- **FR-010**: After a successful install, a public read MUST succeed through the cluster entry point, that entry point MUST be the only public door to the domain services, and identity MUST be reachable at the issuer the entry already trusts.
- **FR-011**: A failed startup task MUST fail the release. On an upgrade, the domain services MUST keep serving the previous revision. On a first install, the domain services MUST NOT serve the failed revision.
- **FR-012**: A failed startup task MUST NOT be retried without limit. The next attempt MUST replace the failed task, and a task that succeeded MUST NOT block the next upgrade.
- **FR-013**: When a migration is marked dirty, a developer MUST be able to record the last version that applied successfully, using that revision's migration package, and then retry. That recording MUST only move the marker, matching the rule already documented for the fast path, and MUST NOT require deleting the cluster.
- **FR-014**: The business capability, the review capability, and the migration package MUST all use one revision identifier chosen at deploy time. The install MUST accept packages already published by the versioned image pipeline, or packages loaded into the local cluster. The loaded path MUST complete the install with no registry login and no paid account.
- **FR-015**: Deploy MUST stay on the developer machine. The versioned image pipeline MUST continue only to build and publish. One documented command MUST upgrade the local cluster to a chosen revision identifier. No cloud login is required.
- **FR-016**: Domain services MUST NOT receive traffic until they report ready. Until a dedicated ready signal exists, the existing health signal is that report.
- **FR-017**: The runbook MUST explain how to start the cluster, how to use a cluster that is already running, how to enable the local entry, how to upgrade to a revision, how to reach the public entry, how to read startup-task logs, how to recover a dirty migration, and how to delete the cluster.
- **FR-018**: The runbook MUST state that the fast path remains the day-to-day loop, that change capture stays on the fast path for this feature, that the search store is an optional profile, and that a future paid cloud reuses the same package by changing image source, entry class, and storage class.
- **FR-019**: The package MUST allow image source, entry class, and storage class to change without rewriting the workloads. This feature MUST NOT provision a cloud network, a managed cluster, a managed database, a managed cache, a paid registry, or a cloud login.
- **FR-020**: An optional metrics add-on, an optional remote dry-run of the package, and an optional separate address for the identity admin screen are not required for acceptance. If the identity admin screen is exposed, it MUST NOT change the issuer the entry already trusts, and the public entry's own admin interface MUST stay off the public door.
- **FR-021**: The default install MUST NOT depend on a cloud API. If a proof step of this feature cannot be shown without a cloud API, that API MUST be served by a free local stand-in that workloads on the cluster can call. The stand-in MUST NOT be a paid product, a paid tier, or a real cloud account. The runbook MUST say when the stand-in is required and how the cluster reaches it. When no step needs that API, the stand-in MUST stay off.

### Key Entities

- **Local cluster package**: The installable description of the lab on the free cluster. Its settings include image source, revision identifier, entry class, and storage class. Changing those settings does not rewrite the workloads.
- **Revision identifier**: The single label shared by the business package, the review package, and the migration package of one deploy. It is the identifier the versioned image pipeline publishes.
- **Startup task**: An ordered step that must succeed before a revision serves. The identity-database task runs first and is safe to repeat. The migration task runs after it, once per install, and applies every shared migration.
- **Shared database**: The lab's source of truth on the cluster. It holds the business and review schemas and a separate identity database on the same instance.
- **Cache**: The cluster cache used by the public entry's existing limits. It is part of the default install.
- **Search store**: The optional read model. It is a profile, not part of the default install. Change capture that fills it stays on the fast path for this feature.
- **Public entry**: The only public door to the domain services. It keeps the configuration the lab already uses.
- **Identity**: The existing sign-in service, reachable at the issuer the public entry already trusts, with its own database on the shared instance.
- **Local cloud stand-in**: A free local substitute for a cloud API, used only when a proof step would otherwise need that API. Workloads on the cluster can call it. It is off for the default install.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: On a machine that meets the documented floor, with no paid cloud account, a developer completes a first install on an empty shared database and gets a successful public read through the public entry. The identity database exists and the shared migrations have been applied before that read is served.
- **SC-002**: A second install, after the identity database already exists, succeeds without deleting the cluster or the database.
- **SC-003**: 100% of upgrades whose migration task fails are reported as failed, and a public read still returns the previous revision.
- **SC-004**: A developer with no registry login can load one revision's business, review, and migration packages into the local cluster and complete the SC-001 proof without contacting a paid registry.
- **SC-005**: From the cluster runbook, a developer can find start, upgrade, the entry address, startup-task logs, dirty recovery, the fast-path boundary, and teardown in under 2 minutes per topic.
- **SC-006**: The whole proof, including teardown, creates zero paid cloud resources. The future-cloud note is present in the runbook and is not something the developer has to run.
- **SC-007**: The default install succeeds with the local cloud stand-in left off. If a proof step uses that stand-in, every call in that step stays on the stand-in, the cluster can reach it, and the step still creates zero paid cloud resources.

## Assumptions

- Story 10 (`stories/10-minikube-k8s.md`) is the product source. This spec refines it where the constitution, spec 005, spec 006, and the no-charge constraint are more specific. Spec Kit artifacts supersede the story where they intentionally refine scope.
- Constitution principle I and V bind the target: daily work stays on the Compose fast path; this feature is the free local cluster (minikube) with Helm; EKS, Terraform, VPC, RDS, ElastiCache, and ECR are a documented later step, not acceptance. The developer already has minikube running. The required proof uses that local cluster. Nothing in the proof may create a charge.
- The reproducible machine floor from the story is 4 CPU and 6–8 GB of memory when the public entry, identity, and the search store share the cluster. The runbook records that floor. A smaller machine is not a guaranteed install.
- The lab space name is `bizfinder`. The story also allowed `dev`; one name keeps the runbook and the package aligned.
- The package is Helm 3. Planning chooses one chart or a small set, as long as one documented command upgrades the lab: `make k8s/deploy TAG=<revision>`. Values that must be swappable without rewriting workloads are image repository, image tag, ingress class, and storage class.
- The local entry add-on is the nginx ingress add-on. `metrics-server` is optional and is not an acceptance check. A remote kind job that only renders the package is the story's nice-to-have and is out of scope.
- Postgres 16 is the shared database on the cluster, with durable storage so a restart keeps data. Redis is the cache, also on the cluster, and keeps its data across a restart. Elasticsearch is the optional search profile (durable storage when the profile is on) and is not part of the default proof, even though the search stories exist. Kafka and Debezium stay on the Compose `cdc` profile for this feature.
- The identity database name is `keycloak`, on that same Postgres instance, outside schemas `business` and `review`. The bootstrap task is a Helm hook `pre-install,pre-upgrade` with `hook-weight: -10`. It creates the identity database and user if missing.
- The migration task uses the migration image from spec 006 (`FROM migrate/migrate` plus the shared migrations). It is a Helm hook with `hook-weight: -5`, runs `migrate up`, uses `backoffLimit: 1`, and `hook-delete-policy: before-hook-creation,hook-succeeded`. Secrets for `DATABASE_URL` and the identity admin password exist before those hooks, by manifest or by an earlier hook. Domain services do not get a `JWT_SECRET`. They keep trusting the author header the public entry injects.
- Migrations do not run in an init container of the domain services. Copies would race.
- Local sample migration `000004` is applied on this local cluster. The story allows it.
- A dirty migration is recovered the same way the repository README already describes for the fast path: record the last version that applied successfully (that command only updates `schema_migrations`), then run the upgrade again. On the cluster this uses the migration image, not a new tool.
- Readiness uses `/ready` when story 12 has provided it. Until then, `/health` is the ready signal. Story 12 is not a dependency of this feature.
- Published images, when used, are the spec 006 trio on GHCR (`ghcr.io/<owner>/business`, `ghcr.io/<owner>/review`, `ghcr.io/<owner>/migrate`) tagged with the commit identifier. The pipeline does not deploy. The required unpaid proof does not need a GHCR login: `minikube image load`, or a build against the cluster's container runtime, is enough. A pull from GHCR is allowed only when it stays inside free quota and the developer already has the images. Credentials are never committed. If a pull would need a paid account, the loaded path is the proof.
- Kong and Keycloak stay on their official images. Kong stays DB-less and loads the existing declarative config. Keycloak imports the existing realm. The issuer stays `http://localhost:8080/realms/bizfinder`, which spec 005 already requires the public entry to trust. The runbook says how the developer reaches identity at that issuer from the local cluster (tunnel, port publish, or an entry name that still presents that issuer). An optional admin screen may use a separate host or path and must not fork the issuer. Kong's admin interface stays off the public door, as story 08 already requires.
- The public-read proof is a read the entry already exposes without sign-in. This feature does not reopen search, ranking, review, or sign-in behavior specified elsewhere. It proves those doors come up on the cluster.
- The frontend and the observability profile stay out of this package. Health and readiness probes are in scope; the metrics stack is not.
- Acceptance MUST NOT require a paid runner, a paid registry, ECR, EKS, or any billed cloud resource. Deleting the local cluster (`minikube delete` in the runbook) removes only the local lab.
- A cloud API is not part of the default install. Postgres, Redis, the optional search store, the public entry, and identity already cover story 10. If planning finds a proof step that would otherwise call AWS (for example a registry, a secret store, or an object store), that step uses LocalStack Community on the developer machine, reachable from the minikube workloads. LocalStack Cloud, LocalStack Pro, and a real AWS account stay out. The runbook records the endpoint the cluster uses and the fact that the stand-in stays off when nothing needs it. No LocalStack license key is committed.
