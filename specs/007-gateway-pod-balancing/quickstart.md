# Quickstart: Balanced calls on the local cluster

Proves [the cluster-routing contract](./contracts/cluster-routing.md) on the chart from spec 008. Visitor paths and the author rule are the ones in [the public-entry quickstart](../005-api-gateway/quickstart.md). This guide does not open a cloud account and does not start LocalStack.

## Prerequisites

- Docker, kubectl, Helm 3, and minikube on the path.
- `minikube status` reports the cluster running. If it is not running, the floor is `minikube start --cpus=4 --memory=8192`. Do not delete a cluster that is already up.
- `minikube addons enable ingress`
- A gitignored `.env` at the repo root with `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `KC_BOOTSTRAP_ADMIN_USERNAME`, and `KC_BOOTSTRAP_ADMIN_PASSWORD`.
- Host port 8080 is free. Stop Compose profile `gateway` if it already publishes Keycloak there.

## Install

From the repo root:

```text
make k8s/deploy TAG=local
```

That builds and loads `business:local`, `review:local`, and `migrate:local`. It does not build `business-bizfinder:local`. There is no `k8s/up`.

Expect 2 Ready pods for `business`, `review`, and `kong`, and 1 Ready pod for `db`, `redis`, and `keycloak`. No Elasticsearch pod and no LocalStack pod.

```text
kubectl -n bizfinder rollout status deploy/business
kubectl -n bizfinder rollout status deploy/review
kubectl -n bizfinder rollout status deploy/kong
kubectl -n bizfinder get endpoints business review kong
```

Each of `business`, `review`, and `kong` shows two addresses.

In another terminal, leave this running:

```text
minikube tunnel
```

The door used below is `http://127.0.0.1`. Each call sends `Connection: close` so the sample is not held on one connection. See [research decision 2](./research.md).

Keycloak, for the author check only:

```text
kubectl -n bizfinder port-forward svc/keycloak 8080:8080
```

Issuer stays `http://localhost:8080/realms/bizfinder`.

Log selectors use the chart label `app.kubernetes.io/name`. A `kubectl scale` in the sections below lasts until the next `make k8s/deploy`, which restores the replica values.

## 1. Catalog calls hit both business pods

```powershell
1..40 | ForEach-Object {
  curl.exe -sS -o NUL -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since=2m | Select-String "request"
```

Expected: 40 responses are HTTP 200. The log lines name both business pods at least once. No review pod logs `request` for these calls. The response body has no pod name.

## 2. Review reads hit both review pods

Take `id` from the first business in `GET http://127.0.0.1/api/businesses`.

```powershell
1..40 | ForEach-Object {
  curl.exe -sS -o NUL -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses/$id/reviews"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=review --prefix --since=2m | Select-String "request"
```

Expected: 40 responses are HTTP 200, including an empty list. Both review pods appear. No business pod logs these paths.

## 3. A stopped copy receives nothing

```powershell
kubectl -n bizfinder scale deploy/business --replicas=1
kubectl -n bizfinder rollout status deploy/business
1..20 | ForEach-Object {
  curl.exe -sS -o NUL -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
```

Expected: 20 times HTTP 200, all `request` lines on the remaining business pod.

```powershell
kubectl -n bizfinder scale deploy/review --replicas=0
curl.exe -sS -m 5 -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses/$id/reviews"
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since=1m | Select-String "/reviews"
```

Expected: HTTP 503 within 5 seconds. The catalog pods do not log that review path.

```powershell
kubectl -n bizfinder scale deploy/review --replicas=2
kubectl -n bizfinder rollout status deploy/review
```

## 4. A new pod joins and leaves without editing Kong

```powershell
kubectl -n bizfinder scale deploy/business --replicas=3
kubectl -n bizfinder rollout status deploy/business
1..50 | ForEach-Object {
  curl.exe -sS -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
```

Expected: the new pod name appears in at least one `request` line. `infra/kong/kong.yml` has no new host and no pod IP. The only fields this feature adds there are the timeouts and `retries: 0`.

Scale back to 2 (or delete the extra pod) and send 20 more catalog reads. Expected: HTTP 200, and zero lines from the removed pod name.

```powershell
kubectl -n bizfinder scale deploy/business --replicas=2
kubectl -n bizfinder rollout status deploy/business
```

## 5. Both Kong pods serve, and they share one quota

Wait for a new 60-second window. Sections 1–4 already spend the anonymous quota.

```powershell
1..20 | ForEach-Object {
  curl.exe -sS -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=kong --prefix --since=2m | Select-String "GET /api/businesses"
```

Expected: both Kong pods logged at least one of those calls. One call in the wider sample is a review read and is answered by a review pod.

Keep calling from the workstation until both Kong pods have logged at least one call in this window and the window has at most 29 calls. The next call:

```powershell
curl.exe -sS -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
```

Expected: HTTP 429 and a `Retry-After` header. If one pod logged all 30 before the other logged any, discard the window and repeat.

Second address, from inside the cluster, while the workstation address is over its quota. Do not set `X-Forwarded-For`.

```powershell
kubectl -n bizfinder delete pod quota-other --ignore-not-found
kubectl -n bizfinder run quota-other --restart=Never --image=curlimages/curl --command -- curl -sS -D - --http1.1 -H "Connection: close" "http://kong:8000/api/businesses?page=1&size=1"
kubectl -n bizfinder logs quota-other
kubectl -n bizfinder delete pod quota-other --ignore-not-found
```

Expected: HTTP 200. That source is still inside its own 30. `curlimages/curl` is a public image used only for this one pod.

## 6. Author survives two review pods

With the port-forward running, request a token the same way as step 3 of the public-entry quickstart (`ada@example.com` / `password`, issuer `http://localhost:8080/realms/bizfinder`).

```powershell
1..10 | ForEach-Object {
  curl.exe -sS -D - --http1.1 -H "Connection: close" -H "Authorization: Bearer $token" -H "Content-Type: application/json" -d "{\"rating\":5,\"comment\":\"pod-share\"}" "http://127.0.0.1/api/businesses/$id/reviews"
}
```

Expected: the first response is HTTP 201 and the other nine are the existing HTTP 409, unless that visitor already reviewed this business, in which case all ten are HTTP 409. Read the stored review and confirm `user_id` is Ada's subject. The ten `request` lines are on review pods, both pod names appear at least once, and the response bodies do not contain a pod name. Repeat once with `grace@example.com` on a second seeded business if the first ten lines all landed on one pod. A 409 is still a review call and still counts.

## 7. Tear down

```text
kubectl delete namespace bizfinder
```

Leave minikube running. Compose `make deps/up` is unchanged and is not required to run two copies.
