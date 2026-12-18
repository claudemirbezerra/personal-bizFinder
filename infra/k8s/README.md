# Local cluster

Day-to-day work stays on Docker Compose. This chart is the lab on an already running minikube. It does not create a paid cluster, a registry login, or a cloud account.

## Start

If minikube is already running, keep it. Do not delete it to install the lab.

A fresh cluster is only:

```text
minikube start --cpus=4 --memory=8192
minikube addons enable ingress
```

That memory floor is the documented minimum. A smaller machine is not a guaranteed install.

## Deploy

From the repo root, with the gitignored `.env` filled in:

```text
make k8s/deploy TAG=<revision>
```

`TAG` defaults to `local`. An empty `image.registry` builds `business`, `review`, and `migrate` for that tag and loads them into minikube. No `docker login` and no push.

## Public entry

In another terminal:

```text
minikube tunnel
```

Then:

```text
curl -fsS http://127.0.0.1/api/businesses
```

That is `GET /api/businesses` through the ingress to Kong. business and review are not published on host ports.

## Identity

The issuer stays `http://localhost:8080/realms/bizfinder`. Reach it with:

```text
kubectl port-forward -n bizfinder svc/keycloak 8080:8080
```

Host port 8080 must be free. Stop a Compose gateway that already publishes Keycloak there. This port-forward does not add an Ingress host and does not change the issuer Kong trusts.

## Startup tasks

```text
kubectl logs -n bizfinder job/bootstrap
kubectl logs -n bizfinder job/migrate
```

Failed hooks stay so those logs can be read. The next deploy deletes the previous hook before creating it again.

## Dirty migration

This only moves the `schema_migrations` marker. It does not drop a database and it does not delete the cluster.

```text
make k8s/migrate-force VERSION=<n> TAG=<revision>
make k8s/deploy TAG=<revision>
```

## What stays off this chart

Compose remains the daily path. Kafka and Debezium stay on the Compose `cdc` profile. Search (`search.enabled`) and LocalStack (`localstack.enabled`) default to off. The default install does not call a cloud API, so LocalStack is not required and stays off.

No current workload needs a cloud API. If a later proof step cannot be shown without one, set `localstack.enabled=true` and call Service `localstack` port 4566 in namespace `bizfinder`. That image is LocalStack Community, with no license key and no AWS account. Do not point the step at a real cloud account.

metrics-server is not required. A remote kind dry-run is not required.

## Observability (follow-along)

This chart does **not** deploy Prometheus, Grafana, or Jaeger. For Compose profile `obs` (acceptance path) and for port-forward / Kong `X-Request-Id` correlation on services already in this namespace, see [../observability/README.md](../observability/README.md) — especially the **minikube follow-along** section. Full in-cluster obs (operator, dashboards) is evolution after the local cluster deploy story, not part of this chart.

## Later cloud

A later cloud is not delivered here. The same chart would change only `image.registry`, `image.tag`, `ingress.className`, and `storageClass`.

## Teardown

Remove the lab and leave minikube running:

```text
kubectl delete namespace bizfinder
```

Or, separately, remove the whole local cluster:

```text
minikube delete
```

Neither command targets a paid cloud resource. The deploy does not create one.
