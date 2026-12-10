# Contract: Cluster web

Installs beside the lab. Does not replace release `bizfinder`.

## Companion release

| Item | Value |
|------|-------|
| Chart | `deploy/helm/bizfinder-web` in `personal-bizFinder-front` |
| Release | `bizfinder-web` |
| Namespace | `bizfinder` (already created by the lab) |
| Image | `bizfinder-web:local` |
| Pull | `IfNotPresent`. The proof loads the image with `minikube image load`. No registry login |
| Container port | 8080 |
| Ingress class | `nginx` |
| Ingress host | `web.local` |
| Ingress path | `/` |
| Probes | HTTP GET `/` on 8080 |
| Replicas | 1 |

The image is built with `VITE_API_BASE_URL=http://127.0.0.1`, `VITE_KEYCLOAK_URL=http://localhost:8080`, `VITE_KEYCLOAK_REALM=bizfinder`, and `VITE_KEYCLOAK_CLIENT_ID=web`. Those values are present at `npm run build`. The nginx config serves the built files and falls back to `index.html`.

`helm uninstall bizfinder-web -n bizfinder` removes only this release.

## Lab allow-list

This lab changes two files and nothing else in the running chart templates.

`infra/kong/kong.yml`, both `cors` plugins:

- Keep `^^http://localhost:5173$`.
- Add `^^http://web.local$`.
- Leave methods, headers, `Retry-After`, `credentials: false`, and `preflight_continue: false` as they are.

`infra/keycloak/bizfinder-realm.json`, client `web` (`00000000-0000-4000-8000-0000000000c1`):

- Redirects: `http://localhost:5173/*` and `http://web.local/*`.
- Web origins: `http://localhost:5173` and `http://web.local`.

Applying the files:

- `make k8s/deploy` from this lab rolls Kong, because the chart sets `kong.configChecksum` from `infra/kong/kong.yml`. The public door stays path `/` on the host-less Ingress to Service `kong` port 8000.
- A realm that already exists is not replaced by `--import-realm`. The operator updates that client in place: read it, add any missing redirect and web origin, write it back, and do not remove the Vite entries. A new cluster imports the edited file.

Issuer, realm keys, JWT consumer, and route paths stay as spec 005 left them.

## Proof calls

With `minikube tunnel` up, `127.0.0.1 web.local` in the hosts file, and `kubectl -n bizfinder port-forward svc/keycloak 8080:8080`:

| Call | Expected |
|------|----------|
| `GET http://web.local/` | The product’s first view |
| `GET http://127.0.0.1/api/businesses` | HTTP 200, same door as spec 008 |
| Browser search on `http://web.local/` | Results from `http://127.0.0.1/api/businesses/search` |
| Sign-in | Realm page, then back to `http://web.local/` signed in |
| Second review | The sentence from [visitor-web.md](./visitor-web.md) |
| `Origin: http://evil.example` on the catalog | No `Access-Control-Allow-Origin` for that origin |
| `Origin: http://web.local` on the catalog | `Access-Control-Allow-Origin: http://web.local` |

No paid account, no second cluster, and no copy of Postgres, Redis, Kong, or Keycloak in the companion chart.
