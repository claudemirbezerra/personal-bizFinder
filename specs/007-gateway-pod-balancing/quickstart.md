# Quickstart: Balanced calls on the local cluster

Proves [the cluster-routing contract](./contracts/cluster-routing.md) on minikube. Visitor paths and the author rule are the ones in [the public-entry quickstart](../005-api-gateway/quickstart.md). This guide does not open a cloud account and does not start LocalStack.

## Prerequisites

- Docker Desktop, minikube, kubectl, Helm 3.
- A local `.env` with the same `POSTGRES_*` and `KC_BOOTSTRAP_ADMIN_*` values Compose already uses. The chart reads those values. Do not commit them.
- Ports `8080` (Keycloak port-forward) and the Ingress port free. Stop Compose profile `gateway` first so it is not holding `8080`.

```powershell
minikube start --cpus=4 --memory=6g
minikube addons enable ingress
```

## Install

From the repo root, after the chart and Make targets exist:

```powershell
make k8s/load
make k8s/up
kubectl -n bizfinder rollout status deploy/business
kubectl -n bizfinder rollout status deploy/review
kubectl -n bizfinder rollout status deploy/kong
```

`k8s/load` builds `business-bizfinder:local`, `review-bizfinder:local`, and `bizfinder-migrate:local`, then `minikube image load`s them. `k8s/up` copies `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` into the chart files, then `helm upgrade --install bizfinder infra/k8s/bizfinder -n bizfinder --create-namespace`.

Expect 2 Ready pods for `business`, `review`, and `kong`, and 1 Ready pod for `db`, `redis`, and `keycloak`.

```powershell
kubectl -n bizfinder get endpoints business review kong
```

Each of `business`, `review`, and `kong` shows two addresses.

Door URL (leave this running in another terminal if `minikube tunnel` is required by the driver):

```powershell
minikube addons enable ingress
kubectl -n ingress-nginx get svc ingress-nginx-controller
```

Set `$door` to `http://<ingress-ip>`. Calls below send `Connection: close` so the sample is not held on one connection. See [research decision 2](./research.md).

Keycloak, for the author check only:

```powershell
kubectl -n bizfinder port-forward svc/keycloak 8080:8080
```

Issuer stays `http://localhost:8080/realms/bizfinder`.

## 1. Catalog calls hit both business pods

```powershell
1..40 | ForEach-Object {
  curl.exe -sS -o NUL -D - --http1.1 -H "Connection: close" "$door/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app=business --prefix --since=2m | Select-String "request"
```

Expected: 40 responses are HTTP 200. The log lines name both business pods at least once. No review pod logs `request` for these calls.

## 2. Review reads hit both review pods

Take `id` from the first business in `GET $door/api/businesses`.

```powershell
1..40 | ForEach-Object {
  curl.exe -sS -o NUL -D - --http1.1 -H "Connection: close" "$door/api/businesses/$id/reviews"
}
kubectl -n bizfinder logs -l app=review --prefix --since=2m | Select-String "request"
```

Expected: 40 responses are HTTP 200, including an empty list. Both review pods appear. No business pod logs these paths. The response body has no pod name.

## 3. A stopped copy receives nothing

```powershell
kubectl -n bizfinder scale deploy/business --replicas=1
kubectl -n bizfinder rollout status deploy/business
1..20 | ForEach-Object {
  curl.exe -sS -o NUL -D - --http1.1 -H "Connection: close" "$door/api/businesses?page=1&size=1"
}
```

Expected: 20 times HTTP 200, all `request` lines on the remaining business pod.

```powershell
kubectl -n bizfinder scale deploy/review --replicas=0
curl.exe -sS -m 5 -D - --http1.1 -H "Connection: close" "$door/api/businesses/$id/reviews"
kubectl -n bizfinder logs -l app=business --prefix --since=1m | Select-String "/reviews"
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
  curl.exe -sS -o NUL --http1.1 -H "Connection: close" "$door/api/businesses?page=1&size=1"
}
```

Expected: the new pod name appears in at least one `request` line. `infra/kong/kong.yml` is unchanged.

Delete that pod (or scale back to 2) and send 20 more catalog reads. Expected: HTTP 200, and zero lines from the deleted pod name.

## 5. Both Kong pods serve, and they share one quota

```powershell
1..20 | ForEach-Object {
  curl.exe -sS -o NUL --http1.1 -H "Connection: close" "$door/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app=kong --prefix --since=2m | Select-String "GET /api/businesses"
```

Expected: both Kong pods logged at least one of those calls. One of the calls in a wider sample is a review read and is answered by a review pod.

Anonymous quota, from the workstation, until both Kong pods have logged at least one call and at most 29 of this window's calls. The next call:

```powershell
curl.exe -sS -D - --http1.1 -H "Connection: close" "$door/api/businesses?page=1&size=1"
```

Expected: HTTP 429 and a `Retry-After` header. If one pod logged all 30 before the other logged any, discard the window (wait for the next 60 seconds) and repeat.

Second address, from inside the cluster, while the workstation address is over its quota:

```powershell
kubectl -n bizfinder run quota-other --rm -it --restart=Never --image=curlimages/curl -- curl -sS -D - --http1.1 -H "Connection: close" "http://kong:8000/api/businesses?page=1&size=1"
```

Expected: HTTP 200. That source is still inside its own 30.

## 6. Author survives two review pods

With the port-forward running, request a token the same way as the public-entry quickstart (`ada@example.com` / `password`, issuer `http://localhost:8080/realms/bizfinder`).

```powershell
1..10 | ForEach-Object {
  curl.exe -sS -D - --http1.1 -H "Connection: close" -H "Authorization: Bearer $token" -H "Content-Type: application/json" -d "{\"rating\":5,\"comment\":\"pod-share\"}" "$door/api/businesses/$id/reviews"
}
```

Expected: the first response is HTTP 201 and the other nine are the existing HTTP 409. Read the stored review and confirm `user_id` is Ada's subject. The ten `request` lines are on review pods, both pod names appear at least once, and the response bodies do not contain a pod name. Repeat once with `grace@example.com` on a second seeded business if the first ten lines all landed on one pod; a 409 is still a review call and still counts.

## 7. Tear down

```powershell
make k8s/down
```

Compose `make deps/up` is unchanged and is not required to run two copies.
