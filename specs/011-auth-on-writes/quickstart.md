# Quickstart: Authenticate All Writes

Proves [spec.md](./spec.md) on a local machine. Addresses and status codes: [contracts/write-routes.md](./contracts/write-routes.md) and [contracts/capability-identity.md](./contracts/capability-identity.md). Data: [data-model.md](./data-model.md).

No step creates a cloud resource, a paid gateway, a paid identity service, or a paid limiter. Sections 1 to 9 run on Docker Compose (profile `gateway`). Section 10 repeats the edge and direct checks on the local minikube that is already running.

Commands are bash (the `Makefile` needs bash). On Windows use Git Bash, or call `curl.exe` from PowerShell.

## Prerequisites

- Docker Compose v2, `curl`, `python3` (to read the token payload)
- Repo `.env` from `.env.example`, including `KC_BOOTSTRAP_ADMIN_USERNAME` and `KC_BOOTSTRAP_ADMIN_PASSWORD`
- Ports free: Postgres `5432`, Redis `6379`, Elasticsearch `9200`, Keycloak `8080`, Kong `8000`, business debug `18080`, review debug `18081`
- Do not run `make run/business` or `make run/review` while this profile is up (host `8080` belongs to Keycloak)

## 1. Automated tests

Unit tests, no database:

```bash
cd business-bizfinder && go test ./cmd/ ./internal/common/ -count=1
cd ../review-bizfinder && go test ./cmd/ ./internal/common/ -count=1
```

Expected: pass. They show that `POST`, `PUT`, `PATCH` and `DELETE` without a UUID `X-User-Id` are `401` through `CreateApp()`, that `GET /health` is still `200`, and that a UUID header on a path with no route is not `401`.

End-to-end with disposable Postgres (Docker must be running):

```bash
make test/e2e
make test/e2e-review
```

Expected: pass. Business writes in the e2e tests send a UUID `X-User-Id`; a business `POST` without it is `401` and stores nothing. The review `401` and `409` cases are unchanged.

## 2. Start the lab

```bash
make gateway/up
```

After a change to `infra/kong/kong.yml` only, `docker compose -f infra/docker-compose.yml --env-file .env --profile gateway restart kong` is enough. After a change to the Go services, `make gateway/up` rebuilds the images.

Expected: `curl -sf -o /dev/null -w "%{http_code}\n" "http://localhost:8000/api/businesses?size=1"` prints `200`. Kong's admin port is not published.

## 3. Tokens

```bash
get_token() {
  curl -s -X POST http://localhost:8080/realms/bizfinder/protocol/openid-connect/token \
    -H 'Content-Type: application/x-www-form-urlencoded' \
    -d "grant_type=password&client_id=web&username=$1&password=password&scope=openid" \
  | python3 -c 'import sys,json; print(json.load(sys.stdin)["access_token"])'
}
sub_of() { python3 -c 'import sys,json,base64; p=sys.argv[1].split(".")[1]; p+="="*(-len(p)%4); print(json.loads(base64.urlsafe_b64decode(p))["sub"])' "$1"; }

ADA_TOKEN=$(get_token ada@example.com);  ADA_SUB=$(sub_of "$ADA_TOKEN")
GRACE_TOKEN=$(get_token grace@example.com); GRACE_SUB=$(sub_of "$GRACE_TOKEN")
echo "$ADA_SUB"; echo "$GRACE_SUB"
```

Expected: two different UUIDs. The token call goes to Keycloak, not through Kong, and does not use a quota.

The anonymous quota is 30 calls per 60 seconds per address. If a step returns `429`, wait for the next minute.

## 4. Business create at the edge (User Story 1)

```bash
BODY='{"name":"Padaria Lab 13","category":"padaria","city":"Sao Paulo","state":"SP","country":"BR"}'
```

No sign-in:

```bash
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:8000/api/businesses \
  -H 'Content-Type: application/json' -d "$BODY"
```

Expected: `401`.

Garbage token, and a forged author header with no token:

```bash
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:8000/api/businesses \
  -H 'Authorization: Bearer not-a-token' -H 'Content-Type: application/json' -d "$BODY"
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:8000/api/businesses \
  -H 'X-User-Id: 00000000-0000-0000-0000-000000000099' -H 'Content-Type: application/json' -d "$BODY"
```

Expected: `401` and `401`. Then confirm nothing was created:

```bash
curl -s "http://localhost:8000/api/businesses?q=Padaria%20Lab%2013"
```

Expected: HTTP `404` (the empty result of the business list), no row named "Padaria Lab 13".

Current token, plus a forged header and a body field naming someone else:

```bash
curl -s -D - -X POST http://localhost:8000/api/businesses \
  -H "Authorization: Bearer $ADA_TOKEN" \
  -H 'X-User-Id: 00000000-0000-0000-0000-000000000099' \
  -H 'Content-Type: application/json' \
  -d '{"name":"Padaria Lab 13","category":"padaria","city":"Sao Paulo","state":"SP","country":"BR","user_id":"00000000-0000-0000-0000-000000000099"}'
```

Expected: `201`, JSON as today, with no owner or `user_id` field. The business service saw Ada's identity, not the forged one:

```bash
docker logs personal-bizfinder-business --tail 5 | grep '"method":"POST"'
```

Expected: the last `POST /businesses` line has `"status":201` and `"user_id":"<ADA_SUB>"`. It does not contain `...0099`.

Grace can create too (no roles): repeat with `$GRACE_TOKEN`; expected `201` and her `sub` in the log.

## 5. Review create is unchanged (User Story 2)

```bash
ID=$(curl -s "http://localhost:8000/api/businesses?size=1" | python3 -c 'import sys,json; print(json.load(sys.stdin)[0]["id"])')

curl -s -o /dev/null -w "%{http_code}\n" -X POST "http://localhost:8000/api/businesses/$ID/reviews" \
  -H 'Content-Type: application/json' -d '{"rating":5,"comment":"sem token"}'
```

Expected: `401`.

```bash
curl -s -X POST "http://localhost:8000/api/businesses/$ID/reviews" \
  -H "Authorization: Bearer $ADA_TOKEN" -H 'Content-Type: application/json' \
  -d '{"rating":5,"comment":"com token"}'
```

Expected: `201` and `user_id` equal to `$ADA_SUB`. The same call a second time returns `409`. Grace's token on the same business returns `201`. (If Ada already reviewed that business in an earlier run, the first call is `409`; pick another `ID`.)

## 6. Reads stay public (User Story 3)

```bash
for url in \
  "http://localhost:8000/api/businesses?size=1" \
  "http://localhost:8000/api/businesses/search?q=padaria" \
  "http://localhost:8000/api/businesses/$ID" \
  "http://localhost:8000/api/businesses/$ID/reviews"; do
  curl -s -o /dev/null -w "%{http_code} $url\n" -H 'Authorization: Bearer not-a-token' "$url"
  curl -s -o /dev/null -w "%{http_code} $url\n" -H 'X-User-Id: 1' "$url"
done
```

Expected: every line is `200` (a business list with no match would be `404` as today; these have data). Neither a garbage token nor a client `X-User-Id` breaks a read. `GET http://localhost:8000/api/reviews/<review id>` is `200` for an existing review.

## 7. Other write verbs (default deny at the edge)

No update or delete routes exist yet. The edge still refuses them anonymously, and does not mistake a signed-in call for anonymous:

```bash
for m in PUT PATCH DELETE; do
  for p in businesses/$ID reviews/1; do
    printf "%s /api/%s  anon=" "$m" "$p"
    curl -s -o /dev/null -w "%{http_code}  " -X "$m" "http://localhost:8000/api/$p"
    printf "ada="
    curl -s -o /dev/null -w "%{http_code}\n" -X "$m" -H "Authorization: Bearer $ADA_TOKEN" "http://localhost:8000/api/$p"
  done
done
curl -s -o /dev/null -w "POST /api/reviews anon=%{http_code}\n" -X POST http://localhost:8000/api/reviews
```

Expected: every `anon=` is `401`. Every `ada=` is not `401` (`404` or `405`, because no such capability route exists). Nothing changes in the data.

## 8. Direct to the capabilities (User Story 4)

Business, Compose debug port, no Kong:

```bash
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:18080/businesses \
  -H 'Content-Type: application/json' -d "$BODY"
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:18080/businesses \
  -H 'X-User-Id: 1' -H 'Content-Type: application/json' -d "$BODY"
curl -s -o /dev/null -w "%{http_code}\n" -X PUT http://localhost:18080/businesses/$ID
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:18080/businesses \
  -H "X-User-Id: $GRACE_SUB" -H 'Content-Type: application/json' \
  -d '{"name":"Direto Lab 13","category":"padaria","city":"Sao Paulo","state":"SP","country":"BR"}'
```

Expected: `401`, `401`, `401`, `201`.

Review, same idea on `18081`:

```bash
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:18081/businesses/$ID/reviews \
  -H 'Content-Type: application/json' -d '{"rating":4}'
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:18081/businesses/$ID/reviews \
  -H 'X-User-Id: 1' -H 'Content-Type: application/json' -d '{"rating":4}'
curl -s -o /dev/null -w "%{http_code}\n" -X POST http://localhost:18081/businesses/$ID/reviews \
  -H "X-User-Id: $(python3 -c 'import uuid;print(uuid.uuid4())')" -H 'Content-Type: application/json' -d '{"rating":4}'
```

Expected: `401`, `401`, `201` (a new UUID has no review yet).

Capability reads need no header:

```bash
for u in http://localhost:18080/health http://localhost:18080/businesses http://localhost:18081/health \
         "http://localhost:18081/businesses/$ID/reviews"; do
  curl -s -o /dev/null -w "%{http_code} $u\n" "$u"
done
```

Expected: `200` on each (the business list may be `404` only if the catalog is empty).

## 9. Data shape did not change

```bash
docker compose -f infra/docker-compose.yml exec db \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c '\d business.businesses'
```

Expected: the same columns as before (`id`, `name`, `description`, `category`, `city`, `state`, `country`, `lat`, `lng`, `avg_rating`, `review_count`, `ranking_score`, `created_at`, `updated_at`). No owner, author or `user_id` column.

## 10. Same checks on the local minikube

The lab is already deployed (`make k8s/deploy`, spec 008). Do not delete minikube. Stop the Compose gateway first so port `8080` is free:

```bash
make gateway/down
```

Roll the new Kong config and the new service images in place. This builds the images, `minikube image load`s them, re-applies the `kong-declarative` ConfigMap, and restarts Kong because the file checksum changed:

```bash
make k8s/deploy
kubectl -n bizfinder rollout status deploy/kong deploy/business deploy/review
```

Open each of these in its own terminal and leave it running:

```bash
minikube tunnel
kubectl -n bizfinder port-forward svc/keycloak 8080:8080
kubectl -n bizfinder port-forward svc/business 18080:8080
kubectl -n bizfinder port-forward svc/review 18081:8081
```

`minikube tunnel` may ask for elevated permission; it is only exposing port `80` of the ingress to `127.0.0.1`. The Keycloak forward keeps the token issuer at `http://localhost:8080/realms/bizfinder`, which Kong trusts.

Repeat sections 3 to 8 with two changes: the visitor door is `http://127.0.0.1` instead of `http://localhost:8000` (same `/api/...` paths), and the business log check is:

```bash
kubectl -n bizfinder logs deploy/business --tail=20 | grep '"method":"POST"'
```

The debug ports `18080` and `18081` are the `kubectl port-forward` ones, so the section 8 commands run unchanged. Expected: the same status codes and the same `user_id` in the log. The section 9 query runs as `kubectl -n bizfinder exec statefulset/db -- psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c '\d business.businesses'`.

## 11. Stop

```bash
make gateway/down
```

The cluster stays up. Remove only what you created for the proof if you want a clean catalog (for example the two "Lab 13" businesses); this feature adds no data to clean up beyond rows you posted.
