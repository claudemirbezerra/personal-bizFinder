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

Log selectors use the chart label `app.kubernetes.io/name`. Read logs with `--since-time` set to the start of that sample, then keep only the sampled path. A `/health` line is a probe. Catalog and review keep separate anonymous buckets of 30 calls per 60 seconds, because the Redis key includes the Kong service id. Each catalog sample below is 20 calls and starts only after the previous catalog window can still accept all 20. A review read does not spend the catalog bucket. A `kubectl scale` lasts until the next `make k8s/deploy`, which restores the replica values.

## 1. Catalog calls hit both business pods

```powershell
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..20 | ForEach-Object {
  curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since-time=$start | Select-String 'path=/businesses '
kubectl -n bizfinder logs -l app.kubernetes.io/name=review --prefix --since-time=$start | Select-String 'path=/businesses '
```

Expected: 20 responses are HTTP 200. The business lines name both business pods at least once. The review command prints nothing. The response body has no pod name. The log field is the path Kong forwarded (`/businesses`); the query string is not part of that field.

## 2. Review reads hit both review pods

Take `id` from the first business in `GET http://127.0.0.1/api/businesses`. This sample uses the review bucket, so it can start without waiting out the catalog window from section 1.

```powershell
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..20 | ForEach-Object {
  curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses/$id/reviews"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=review --prefix --since-time=$start | Select-String 'path=.*/reviews '
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since-time=$start | Select-String 'path=.*/reviews '
```

Expected: 20 responses are HTTP 200, including an empty list. Both review pods appear. The business command prints nothing.

## 3. A stopped copy receives nothing

Wait until the catalog bucket from section 1 can accept another 20 calls.

```powershell
kubectl -n bizfinder scale deploy/business --replicas=1
kubectl -n bizfinder rollout status deploy/business
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..20 | ForEach-Object {
  curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since-time=$start | Select-String 'path=/businesses '
```

Expected: 20 times HTTP 200, all of those lines on the remaining business pod.

```powershell
kubectl -n bizfinder scale deploy/review --replicas=0
kubectl -n bizfinder rollout status deploy/review
kubectl -n bizfinder get endpoints review -o jsonpath="{.subsets}"
```

Expected: `rollout status` finishes and the endpoints command prints no addresses. Only then:

```powershell
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
curl.exe -sS -m 5 -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses/$id/reviews"
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since-time=$start | Select-String 'path=.*/reviews '
```

Expected: HTTP 504 within 5 seconds (`The upstream server is timing out`). The business command prints nothing.

```powershell
kubectl -n bizfinder scale deploy/review --replicas=2
kubectl -n bizfinder rollout status deploy/review
```

## 4. A new pod joins and leaves without editing Kong

Wait until the catalog bucket can accept 20 calls. Record the business pods, then add one.

```powershell
$before = (kubectl -n bizfinder get pods -l app.kubernetes.io/name=business -o jsonpath="{.items[*].metadata.name}").Split(" ")
kubectl -n bizfinder scale deploy/business --replicas=3
kubectl -n bizfinder rollout status deploy/business
$after = (kubectl -n bizfinder get pods -l app.kubernetes.io/name=business -o jsonpath="{.items[*].metadata.name}").Split(" ")
$newPod = @($after | Where-Object { $before -notcontains $_ })[0]
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..20 | ForEach-Object {
  curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since-time=$start | Select-String 'path=/businesses '
```

Expected: 20 responses are HTTP 200, and `$newPod` appears in at least one of those lines. `infra/kong/kong.yml` has no new host and no pod IP. The only fields this feature adds there are the timeouts and `retries: 0`.

Wait until the catalog bucket can accept another 20 calls. Delete that pod by name. Scaling back to 2 can remove a different pod, so it does not prove this one left.

```powershell
kubectl -n bizfinder delete pod $newPod --wait=true
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..20 | ForEach-Object {
  curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --since-time=$start | Select-String $newPod
```

Expected: 20 responses are HTTP 200, and the log command prints nothing for `$newPod`. The Deployment still wants 3 pods, so a replacement may start. That replacement is a different name.

```powershell
kubectl -n bizfinder scale deploy/business --replicas=2
kubectl -n bizfinder rollout status deploy/business
```

## 5. Both Kong pods serve, and they share one quota

Wait for a catalog window that has not been used yet. Sections 1, 3, and 4 spend that bucket. The review read below spends the review bucket, not the catalog one.

```powershell
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..19 | ForEach-Object {
  curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
}
curl.exe -sS -D - -o NUL --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses/$id/reviews"
kubectl -n bizfinder logs -l app.kubernetes.io/name=kong --prefix --since-time=$start | Select-String "GET /api/businesses"
kubectl -n bizfinder logs -l app.kubernetes.io/name=review --prefix --since-time=$start | Select-String 'path=.*/reviews '
```

Expected: both Kong pods logged at least one line from this sample. The review command shows a review pod, not a business pod. If one Kong pod logged every catalog call before the other logged any, stop, wait for the next window, and repeat this block.

If both pods have served and the catalog count in this window is still under 30, keep sending catalog reads until that count is 29. The next catalog call:

```powershell
curl.exe -sS -D - --http1.1 -H "Connection: close" "http://127.0.0.1/api/businesses?page=1&size=1"
```

Expected: HTTP 429 and a `Retry-After` header. That 429 is the catalog bucket. It is not a second count on each Kong pod.

Second address, from inside the cluster, while the workstation catalog bucket is over its quota. Do not set `X-Forwarded-For`.

```powershell
kubectl -n bizfinder delete pod quota-other --ignore-not-found
kubectl -n bizfinder run quota-other --restart=Never --image=curlimages/curl --command -- curl -sS -D - --http1.1 -H "Connection: close" "http://kong:8000/api/businesses?page=1&size=1"
kubectl -n bizfinder wait --for=jsonpath='{.status.phase}'=Succeeded pod/quota-other --timeout=180s
kubectl -n bizfinder logs quota-other
kubectl -n bizfinder delete pod quota-other --ignore-not-found
```

Expected: HTTP 200. That source is still inside its own 30 on the catalog bucket. `curlimages/curl` is a public image used only for this one pod. Read the logs only after the pod is `Succeeded`.

## 6. Author survives two review pods

With the port-forward running, request a token the same way as step 3 of the public-entry quickstart (`ada@example.com` / `password`, issuer `http://localhost:8080/realms/bizfinder`).

```powershell
$start = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")
1..10 | ForEach-Object {
  curl.exe -sS -D - --http1.1 -H "Connection: close" -H "Authorization: Bearer $token" -H "Content-Type: application/json" -d "{\"rating\":5,\"comment\":\"pod-share\"}" "http://127.0.0.1/api/businesses/$id/reviews"
}
kubectl -n bizfinder logs -l app.kubernetes.io/name=review --prefix --since-time=$start | Select-String "POST"
```

Expected: the first response is HTTP 201 and the other nine are the existing HTTP 409, unless that visitor already reviewed this business, in which case all ten are HTTP 409. Read the stored review and confirm `user_id` is Ada's subject. Those POST lines name both review pods at least once, and the response bodies do not contain a pod name. Repeat once with `grace@example.com` on a second seeded business if the first ten lines all landed on one pod. A 409 is still a review call and still counts.

## 7. Tear down

```text
kubectl delete namespace bizfinder
```

Leave minikube running. Compose `make deps/up` is unchanged and is not required to run two copies.

## Proof record

Observed on `make k8s/deploy TAG=local` against the running minikube, door `http://127.0.0.1` with `minikube tunnel`, then `kubectl delete namespace bizfinder`.

| Section | Result | Pods named in the sample |
|---------|--------|--------------------------|
| 1 Catalog share | 20× HTTP 200 on both business pods; review had no catalog line | `business-79d6c79798-bkst9`, `business-79d6c79798-p2g7k` |
| 2 Review share | 20× HTTP 200 on both review pods; business had no review line | `review-6f97d88974-68lr5`, `review-6f97d88974-bvdvw` |
| 3 Not ready / empty | 20× HTTP 200 on the remaining business pod; empty review Endpoints answered HTTP 504 in 1029 ms; business had no review line | remaining `business-79d6c79798-bkst9` |
| 4 Join / leave | New business pod served 6 of 20; after delete, 0 lines from that name | joined `business-79d6c79798-r42sb` |
| 5 Shared Kong quota | Both Kong pods served; 31st catalog call HTTP 429 with `Retry-After`; in-cluster second address HTTP 200 | `kong-868745c599-cqtxv`, `kong-868745c599-md42m` |
| 6 Author | First create HTTP 201, then HTTP 409; stored `user_id` = Ada `sub`; both review pods; body had no pod name | `review-6f97d88974-j99lk`, `review-6f97d88974-xnkvf` |

No LocalStack pod, no new workflow under `.github/workflows/`, and `make deps/up` / `make gateway/down` stayed the Compose single-copy path.
