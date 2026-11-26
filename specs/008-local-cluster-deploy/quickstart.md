# Quickstart: Local Cluster Deploy

Proof for [spec.md](./spec.md) after the chart in [plan.md](./plan.md) exists. Rules: [contracts/cluster-deploy.md](./contracts/cluster-deploy.md).

This guide does not start a paid account. It does not start LocalStack. It uses the minikube already running on the developer machine.

## Prerequisites

- Docker, kubectl, Helm 3, and minikube on the path.
- `minikube status` reports the cluster running. If it is not running, `minikube start --cpus=4 --memory=8192` is the documented floor. Do not delete a cluster that is already up.
- `minikube addons enable ingress`
- A gitignored `.env` at the repo root with `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `KC_BOOTSTRAP_ADMIN_USERNAME`, and `KC_BOOTSTRAP_ADMIN_PASSWORD`.
- Host port 8080 is free. Stop the Compose gateway profile if it already publishes Keycloak there. The cluster proof does not need the Compose stack running.

## 1. Deploy one local revision

```text
make k8s/deploy TAG=local
```

Expected:

- Images `business:local`, `review:local`, and `migrate:local` are loaded into minikube. No registry login.
- Namespace `bizfinder` has StatefulSets `db` and `redis`, Deployments `business`, `review`, `kong`, and `keycloak`, and the hook Jobs succeeded.
- `search.enabled` and `localstack.enabled` stayed false. No Elasticsearch pod and no LocalStack pod.

In another terminal:

```text
minikube tunnel
```

```text
curl -fsS http://127.0.0.1/api/businesses
```

Expected: HTTP 200. That request went through the ingress to Kong. business and review are not published on host ports.

## 2. Identity issuer

```text
kubectl port-forward -n bizfinder svc/keycloak 8080:8080
```

Expected: `http://localhost:8080/realms/bizfinder` answers. That is the issuer already configured in `infra/kong/kong.yml`. Do not add an Ingress host for Keycloak as part of this proof.

## 3. Second deploy

```text
make k8s/deploy TAG=local
```

Expected: the command finishes successfully when database `keycloak` and role `keycloak` already exist. `GET /api/businesses` still returns HTTP 200.

## 4. Failed migration keeps the previous tag

After step 1 has served `local`:

```text
make k8s/deploy TAG=local JOBS_FAIL_MIGRATION=true
```

Expected: the command exits non-zero, the migrate Job is failed, and the business and review Deployments still run `local`. `GET /api/businesses` still returns HTTP 200.

Then deploy again without the flag so the lab is left green:

```text
make k8s/deploy TAG=local
```

## 5. Dirty marker

Use this only if a real `migrate up` has marked the database dirty. It is not part of the happy path.

```text
make k8s/migrate-force VERSION=<last-good> TAG=local
make k8s/deploy TAG=local
```

Expected: the force command changes only `schema_migrations`, and the following deploy runs `up` again. The cluster is not deleted.

## 6. What this proof does not do

- It does not enable the search store or the Compose `cdc` profile.
- It does not set `localstack.enabled`.
- It does not log in to GHCR, ECR, or AWS.
- It does not install the observability stack or the frontend.

To read hook logs after a failure:

```text
kubectl logs -n bizfinder job/bootstrap
kubectl logs -n bizfinder job/migrate
```

## 7. Teardown

Leave minikube up and remove only the lab:

```text
kubectl delete namespace bizfinder
```

Or remove the whole local cluster:

```text
minikube delete
```

Expected: no paid cloud resource exists afterward, because none was created.
