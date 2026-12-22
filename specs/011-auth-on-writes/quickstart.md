# Quickstart: Authenticate All Writes

Proves [spec.md](./spec.md) on a local machine. Addresses and status codes: [contracts/write-routes.md](./contracts/write-routes.md) and [contracts/capability-identity.md](./contracts/capability-identity.md). Data: [data-model.md](./data-model.md).

No step creates a cloud resource, a paid gateway, a paid identity service, or a paid limiter. Sections 1 to 10 run on Docker Compose (profile `gateway`). Section 11 repeats the edge and direct checks on the local minikube that is already running.

Commands are bash (the `Makefile` needs bash) and assume the repository root as the working directory. On Windows use Git Bash. Any `cd` is wrapped in a subshell so the next command still starts from the root.

## Prerequisites

- Docker Compose v2, `curl`, `python3` (to read the token payload)
- Repo `.env` from `.env.example`, including `KC_BOOTSTRAP_ADMIN_USERNAME` and `KC_BOOTSTRAP_ADMIN_PASSWORD`
- Ports free: Postgres `5432`, Redis `6379`, Elasticsearch `9200`, Keycloak `8080`, Kong `8000`, business debug `18080`, review debug `18081`
- Do not run `make run/business` or `make run/review` while this profile is up (host `8080` belongs to Keycloak)
- On Windows put the Git Bash that ships with Git for Windows first in `PATH` (`bash --version` should say `msys`). The `bash.exe` in `System32` is WSL and cannot run the `Makefile`. Git Bash may have no `python3`; if only `python` exists, define `python3() { python "$@"; }` in the shell before section 3

## 1. Automated tests

Unit tests, no database:

Each module runs in a subshell so the shell stays in the repository root for the `make` commands that follow:

```bash
(cd business-bizfinder && go test ./cmd/ ./internal/common/ -count=1)
(cd review-bizfinder && go test ./cmd/ ./internal/common/ -count=1)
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

Use a name that is new on every run. `make gateway/down` keeps the database volume, so a fixed name from an earlier run would still be in the catalog and the "nothing was created" check below would be a false failure:

```bash
RUN=$(date +%s)
NAME="Padaria Lab 13 $RUN"
BODY=$(printf '{"name":"%s","category":"padaria","city":"Sao Paulo","state":"SP","country":"BR"}' "$NAME")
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
curl -s -o /dev/null -w "%{http_code}\n" -G "http://localhost:8000/api/businesses" --data-urlencode "q=$NAME"
```

Expected: `404` (the empty result of the business list): no row named like `$NAME`.

Current token, plus a forged header and a body field naming someone else:

```bash
curl -s -D - -X POST http://localhost:8000/api/businesses \
  -H "Authorization: Bearer $ADA_TOKEN" \
  -H 'X-User-Id: 00000000-0000-0000-0000-000000000099' \
  -H 'Content-Type: application/json' \
  -d "$(printf '{"name":"%s","category":"padaria","city":"Sao Paulo","state":"SP","country":"BR","user_id":"00000000-0000-0000-0000-000000000099"}' "$NAME")"
```

Expected: `201`, JSON as today, with no owner or `user_id` field. The business service saw Ada's identity, not the forged one:

```bash
docker logs personal-bizfinder-business --tail 5 2>&1 | grep '"method":"POST"'
```

Expected: the last `POST /businesses` line has `"status":201` and `"user_id":"<ADA_SUB>"`. It does not contain `...0099`.

Grace can create too (no roles): repeat with `$GRACE_TOKEN`; expected `201` and her `sub` in the log.

## 5. Review create is unchanged (User Story 2)

```bash
ID=$(curl -s -G "http://localhost:8000/api/businesses" --data-urlencode "q=$NAME" | python3 -c 'import sys,json; print(json.load(sys.stdin)[0]["id"])')

curl -s -o /dev/null -w "%{http_code}\n" -X POST "http://localhost:8000/api/businesses/$ID/reviews" \
  -H 'Content-Type: application/json' -d '{"rating":5,"comment":"sem token"}'
```

Expected: `401`.

```bash
curl -s -X POST "http://localhost:8000/api/businesses/$ID/reviews" \
  -H "Authorization: Bearer $ADA_TOKEN" -H 'Content-Type: application/json' \
  -d '{"rating":5,"comment":"com token"}'
```

Expected: `201` and `user_id` equal to `$ADA_SUB`. The same call a second time returns `409`. Grace's token on the same business returns `201`. `ID` is the business created in section 4 (it has a fresh $NAME), so Ada has not reviewed it yet. Run section 4 first in the same shell. A business from an earlier run may already have a review from Ada, and then the first call is `409`.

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
docker compose -f infra/docker-compose.yml --env-file .env exec db \
  sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\d business.businesses"'
```

The single quotes make the variables expand inside the `db` container, where `POSTGRES_USER` and `POSTGRES_DB` are already set. `.env` is read by Compose, not exported into your shell, so do not expand them on the host.

Expected: the same columns as before (`id`, `name`, `description`, `category`, `city`, `state`, `country`, `lat`, `lng`, `avg_rating`, `review_count`, `ranking_score`, `created_at`, `updated_at`). No owner, author or `user_id` column.

## 10. Sampled proof of the success criteria

Sections 4 to 8 show each behavior once. This section repeats them in the sample sizes [spec.md](./spec.md) requires (SC-001 to SC-007), prints one `PASS` or `FAIL` line per criterion, and also covers the expired and foreign-issuer sign-ins that US1 scenario 3 names. Paste the output lines in the PR description as the recorded outcome. It needs a running lab, `$ID` from section 5 and the helpers from section 3, and takes about 6 minutes (one wait for a sign-in to expire).

Setup, with the defaults for the Compose lab. On minikube, override these as shown in section 11:

```bash
ENTRY=${ENTRY:-http://localhost:8000}
BIZ_DIRECT=${BIZ_DIRECT:-http://localhost:18080}
REV_DIRECT=${REV_DIRECT:-http://localhost:18081}
# Runs psql inside the db container (the variables expand there, see section 9).
psql_db() { docker compose -f infra/docker-compose.yml --env-file .env exec -T db sh -c "psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -tAc \"$1\""; }
# Business log lines since a UTC timestamp.
biz_logs() { docker logs --since "$1" personal-bizfinder-business 2>&1; }

rows() { psql_db "SELECT (SELECT count(*) FROM business.businesses) || ':' || (SELECT count(*) FROM review.reviews)"; }
body() { printf '{"name":"%s","category":"padaria","city":"Sao Paulo","state":"SP","country":"BR"%s}' "$1" "$2"; }
verdict() { if [ "$2" = "$3" ]; then echo "PASS $1: $2 of $3"; else echo "FAIL $1: $2 of $3"; fi; }
# sample <n> <expected status> <curl args...>: how many of n calls returned the expected status.
sample() { local n=$1 want=$2 ok=0 got; shift 2
  for _ in $(seq "$n"); do got=$(curl -s -o /dev/null -w "%{http_code}" "$@"); [ "$got" = "$want" ] && ok=$((ok+1)); done; echo "$ok"; }
# The quota windows are fixed 60-second slots of the clock, so waiting for the next slot resets the anonymous bucket.
wait_window() { sleep $((61 - $(date +%s) % 60)); }
tamper() { python3 - "$1" <<'PY'
import sys,json,base64
h,p,s=sys.argv[1].split(".")
p+="="*(-len(p)%4); d=json.loads(base64.urlsafe_b64decode(p)); d["sub"]="00000000-0000-0000-0000-000000000099"
print(h+"."+base64.urlsafe_b64encode(json.dumps(d).encode()).decode().rstrip("=")+"."+s)
PY
}
foreign() { python3 - <<'PY'
import json,base64,time
e=lambda o: base64.urlsafe_b64encode(json.dumps(o).encode()).decode().rstrip("=")
print(e({"alg":"RS256","typ":"JWT"})+"."+e({"iss":"http://evil.example/realms/other","sub":"00000000-0000-0000-0000-000000000099","exp":int(time.time())+300})+".AAAA")
PY
}
exp_of() { python3 -c 'import sys,json,base64; p=sys.argv[1].split(".")[1]; p+="="*(-len(p)%4); print(json.loads(base64.urlsafe_b64decode(p))["exp"])' "$1"; }
```

Start. `EXPIRED_TOKEN` is taken now and used last, once its `exp` has passed (the realm default lifetime is 5 minutes). Business and review totals are read before and after each group so "nothing stored" is a measured fact, not an assumption:

```bash
RUN=$(date +%s); EXPIRED_TOKEN=$(get_token ada@example.com)
ID=$(curl -s "$ENTRY/api/businesses?size=1" | python3 -c 'import sys,json; print(json.load(sys.stdin)[0]["id"])')
T0=$(rows); echo "totals (businesses:reviews) before: $T0"
```

**SC-007: every write address, anonymous, 10 trials each** (a `401` at the entry does not use a quota bucket, so this can run straight away):

```bash
for m in POST PUT PATCH DELETE; do for p in businesses businesses/$ID reviews reviews/1 businesses/$ID/reviews; do
  verdict "SC-007 $m /api/$p" "$(sample 10 401 -X "$m" -H 'Content-Type: application/json' -d '{}' "$ENTRY/api/$p")" 10
done; done
```

Expected: all `PASS`. (`/api/businesses/{id}/reviews` has only `POST` today; the other verbs are refused anyway by the `/api/businesses` prefix route.)

**SC-002 (no, altered and foreign-issuer sign-in) and SC-004 (anonymous review create), 20 trials each:**

```bash
ADA_TOKEN=$(get_token ada@example.com)
ALTERED=$(tamper "$ADA_TOKEN"); FOREIGN=$(foreign)
J='Content-Type: application/json'
verdict "SC-002 no sign-in"      "$(sample 20 401 -X POST -H "$J" -d "$(body "S13 none $RUN" '')" "$ENTRY/api/businesses")" 20
verdict "SC-002 altered token"   "$(sample 20 401 -X POST -H "$J" -H "Authorization: Bearer $ALTERED" -d "$(body "S13 altered $RUN" '')" "$ENTRY/api/businesses")" 20
verdict "SC-002 foreign issuer"  "$(sample 20 401 -X POST -H "$J" -H "Authorization: Bearer $FOREIGN" -d "$(body "S13 foreign $RUN" '')" "$ENTRY/api/businesses")" 20
verdict "SC-004 anonymous review" "$(sample 20 401 -X POST -H "$J" -d '{"rating":5}' "$ENTRY/api/businesses/$ID/reviews")" 20
```

**SC-006: direct calls to each capability without a trusted author (no header, then `X-User-Id: 1`), 20 trials each** (no Kong, so no quota):

```bash
verdict "SC-006 business, no header"  "$(sample 20 401 -X POST -H "$J" -d "$(body "S13 direct $RUN" '')" "$BIZ_DIRECT/businesses")" 20
verdict "SC-006 business, bad header" "$(sample 20 401 -X POST -H "$J" -H 'X-User-Id: 1' -d "$(body "S13 direct $RUN" '')" "$BIZ_DIRECT/businesses")" 20
verdict "SC-006 review, no header"    "$(sample 20 401 -X POST -H "$J" -d '{"rating":4}' "$REV_DIRECT/businesses/$ID/reviews")" 20
verdict "SC-006 review, bad header"   "$(sample 20 401 -X POST -H "$J" -H 'X-User-Id: 1' -d '{"rating":4}' "$REV_DIRECT/businesses/$ID/reviews")" 20
verdict "nothing stored by the refusals above" "$(rows)" "$T0"
```

**SC-005: 20 anonymous public reads.** Anonymous reads use the 30-per-minute address bucket, so start in a fresh window and finish inside it (20 calls take a few seconds). A `429` here is a `FAIL` caused by a shared window: wait and run it again.

```bash
wait_window
n=0; for _ in 1 2 3 4 5; do for u in "$ENTRY/api/businesses?size=1" "$ENTRY/api/businesses/search?q=padaria" "$ENTRY/api/businesses/$ID" "$ENTRY/api/businesses/$ID/reviews"; do
  [ "$(curl -s -o /dev/null -w '%{http_code}' "$u")" = 200 ] && n=$((n+1)); done; done
verdict "SC-005 public reads" "$n" 20
```

**SC-001 and SC-003: 20 signed-in creates, then 20 with a forged header and body author.** Access tokens live 5 minutes, so a fresh one is taken first. Each create has its own name, and the business log is read for the identity the service saw. A signed-in call uses the per-`Authorization` bucket (120 per minute), so 20 calls do not hit it:

```bash
ADA_TOKEN=$(get_token ada@example.com); ADA_SUB=$(sub_of "$ADA_TOKEN"); S1=$(date -u +%Y-%m-%dT%H:%M:%SZ)
n=0; for i in $(seq 20); do
  [ "$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "$J" -H "Authorization: Bearer $ADA_TOKEN" -d "$(body "S13 ok $RUN $i" '')" "$ENTRY/api/businesses")" = 201 ] && n=$((n+1)); done
verdict "SC-001 signed-in creates" "$n" 20
verdict "SC-001 service saw Ada" "$(biz_logs "$S1" | grep '"method":"POST"' | grep -c "\"user_id\":\"$ADA_SUB\"")" 20

S3=$(date -u +%Y-%m-%dT%H:%M:%SZ); F='00000000-0000-0000-0000-000000000099'
n=0; for i in $(seq 20); do
  [ "$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "$J" -H "Authorization: Bearer $ADA_TOKEN" -H "X-User-Id: $F" -d "$(body "S13 forged $RUN $i" ",\"user_id\":\"$F\"")" "$ENTRY/api/businesses")" = 201 ] && n=$((n+1)); done
verdict "SC-003 forged-author creates" "$n" 20
verdict "SC-003 service saw Ada"       "$(biz_logs "$S3" | grep '"method":"POST"' | grep -c "\"user_id\":\"$ADA_SUB\"")" 20
verdict "SC-003 service never saw the forged author" "$(biz_logs "$S3" | grep -c "$F")" 0
verdict "SC-001/003 stored exactly 40 new businesses" "$(rows)" "$(echo "$T0" | awk -F: '{print $1+40 ":" $2}')"
```

**SC-002, expired sign-in, 20 trials.** Wait until `EXPIRED_TOKEN` has really expired, then try it:

```bash
now=$(date +%s); e=$(exp_of "$EXPIRED_TOKEN"); [ "$e" -ge "$now" ] && sleep $((e - now + 2))
T1=$(rows)
verdict "SC-002 expired token" "$(sample 20 401 -X POST -H "$J" -H "Authorization: Bearer $EXPIRED_TOKEN" -d "$(body "S13 expired $RUN" '')" "$ENTRY/api/businesses")" 20
verdict "nothing stored by the expired token" "$(rows)" "$T1"
```

Expected: every line is `PASS`. If a line is `FAIL` because of a `429`, wait for the next minute and rerun only that block. The rows created here are named `S13 ...`; section 12 says how to remove them.

## 11. Same checks on the local minikube

The lab is already deployed (`make k8s/deploy`, spec 008). Do not delete minikube. If `minikube status` says `Stopped` (after a reboot, for example), `minikube start` brings the same cluster back without deleting anything; wait until `kubectl -n bizfinder get pods` shows every Pod `Running` and ready. Stop the Compose gateway first so port `8080` is free:

```bash
make gateway/down
```

Roll the new Kong config and the new service images in place. This builds the images, `minikube image load`s them, re-applies the `kong-declarative` ConfigMap, and restarts Kong because the file checksum changed.

Use a tag that is new on every run. The Deployments only roll when the Pod template changes, and with the default `TAG=local` on an existing release the template is identical to the one already running. `rollout status` would then report success while the old business and review processes keep serving, and the middleware proof would test code that is not the new code:

```bash
DEPLOY_TAG="auth13-$(date +%s)"
make k8s/deploy TAG="$DEPLOY_TAG"
kubectl -n bizfinder rollout status deploy/kong deploy/business deploy/review
kubectl -n bizfinder get deploy business review -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.spec.template.spec.containers[0].image}{"\n"}{end}'
```

Expected: both images end in `:$DEPLOY_TAG`.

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
kubectl -n bizfinder logs -l app.kubernetes.io/name=business --prefix --tail=50 | grep '"method":"POST"'
```

The chart runs two business replicas and `logs deploy/business` reads only one of them, which may not be the Pod that served the create. The label selector reads every business Pod (`--prefix` shows which one).

Then repeat section 10 with these overrides in place of the Compose defaults (the rest of that section runs unchanged):

```bash
ENTRY=http://127.0.0.1
psql_db() { kubectl -n bizfinder exec statefulset/db -- sh -c "psql -U \"\$POSTGRES_USER\" -d \"\$POSTGRES_DB\" -tAc \"$1\""; }
biz_logs() { kubectl -n bizfinder logs -l app.kubernetes.io/name=business --since-time="$1" --prefix --tail=-1; }
```

The debug ports `18080` and `18081` are the `kubectl port-forward` ones, so the section 8 commands run unchanged. Expected: the same status codes and the same `user_id` in the log. The section 9 query runs as `kubectl -n bizfinder exec statefulset/db -- sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\d business.businesses"'` (same quoting: the variables are expanded inside the `db` Pod, which has them from the `bizfinder-env` secret).

## 12. Stop

```bash
make gateway/down
```

The cluster stays up. `make gateway/down` keeps the database volume, so the rows you posted stay. To get a clean catalog, delete only what this guide created (the sections 4 and 10 names start with `Padaria Lab 13` or `S13 `, and section 8 uses `Direto Lab 13`). `psql_db` is defined in section 10 (or section 11 for minikube):

```bash
psql_db "DELETE FROM business.businesses WHERE name LIKE 'Padaria Lab 13 %' OR name LIKE 'S13 %' OR name LIKE 'Direto Lab 13%'"
```

This feature adds no data to clean up beyond rows you posted.
