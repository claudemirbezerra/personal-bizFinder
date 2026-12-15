# Quickstart: Web Experience

Proves [visitor-web.md](./contracts/visitor-web.md) and [cluster-web.md](./contracts/cluster-web.md). The lab is already installed (`make k8s/deploy` from spec 008) and this repo is on the plan branch. The product repo is `https://github.com/claudemirbezerra/personal-bizFinder-front`. Do not delete minikube.

## 1. Dev server against Compose

From this lab, the Compose proxy and Keycloak are up (`localhost:8000` and `localhost:8080`).

In the companion project, install dependencies and run the smoke tests:

```powershell
npm test
```

Expected: the three cases in the visitor contract pass (two rendered names, no POST while signed out, the 409 sentence).

Create a local env file (do not commit it):

```text
VITE_API_BASE_URL=http://localhost:8000
VITE_KEYCLOAK_URL=http://localhost:8080
VITE_KEYCLOAK_REALM=bizfinder
VITE_KEYCLOAK_CLIENT_ID=web
```

```powershell
npm run dev
```

Open `http://localhost:5173`.

1. The first view is the name, one line, and the search. A search with an empty result shows an empty state.
2. Open a business. Reviews are readable while signed out.
3. Sign in as `ada@example.com` / `password`. The page returns signed in.
4. Submit a rating. It appears on the business. Submit again. The page says “You already reviewed this business.”
5. Sign out. The review action no longer submits.

## 2. Allow the cluster origin

In this lab, `infra/kong/kong.yml` and `infra/keycloak/bizfinder-realm.json` already include `http://web.local` as in [cluster-web.md](./contracts/cluster-web.md).

Roll Kong with the existing command (this also upgrades the lab release in place):

```powershell
make k8s/deploy
```

Point the realm client at the new origin. Import will not do this if the realm is already there. Port-forward first, in its own terminal:

```powershell
kubectl -n bizfinder port-forward svc/keycloak 8080:8080
```

With `KC_BOOTSTRAP_ADMIN_USERNAME` and `KC_BOOTSTRAP_ADMIN_PASSWORD` from `.env`, request an admin token from `http://localhost:8080/realms/master` for client `admin-cli`, GET client `00000000-0000-4000-8000-0000000000c1` on realm `bizfinder`, add redirect `http://localhost/*` and web origin `http://localhost` if they are missing, and also add `http://web.local/*` and `http://web.local` if they are missing, then PUT the client. Leave `http://localhost:5173/*` and `http://localhost:5173` in place.

Check CORS without a browser:

```powershell
curl.exe -sS -D - -o NUL -H "Origin: http://localhost" "http://127.0.0.1/api/businesses?page=1&size=1"
curl.exe -sS -D - -o NUL -H "Origin: http://web.local" "http://127.0.0.1/api/businesses?page=1&size=1"
curl.exe -sS -D - -o NUL -H "Origin: http://evil.example" "http://127.0.0.1/api/businesses?page=1&size=1"
```

Expected: the first response allows `http://localhost` and the second allows `http://web.local`. The third does not allow `http://evil.example`. `GET http://127.0.0.1/api/businesses` with no origin still returns HTTP 200. `minikube tunnel` is running for those calls. On this Windows Docker driver the ingress controller service has to be a LoadBalancer or the tunnel never binds port 80.

## 3. Load the web image

In the companion project, build with the cluster addresses baked in:

```powershell
docker build -t bizfinder-web:local .
minikube image load bizfinder-web:local
helm upgrade --install bizfinder-web deploy/helm/bizfinder-web --namespace bizfinder
```

The Dockerfile passes the four `VITE_` values from [cluster-web.md](./contracts/cluster-web.md) into `npm run build`. The chart host is `localhost`, not `web.local`. A browser treats `http://localhost` as a secure context, so PKCE (`crypto.subtle`) works. `http://web.local` stays allowed for a host override, but it is not the default proof.

Open `http://localhost/`.

1. Search, open a business, sign in, and submit one review, the same way as section 1. Sign-in comes back to `http://localhost/`.
2. Repeat the review. The same sentence appears.
3. `curl.exe -fsS http://127.0.0.1/api/businesses` still returns HTTP 200.
4. At a 390-pixel width and at a 1280-pixel width, search, the business page, and the form do not scroll sideways.

## 4. Remove only the web release

```powershell
helm uninstall bizfinder-web -n bizfinder
```

Expected: `http://localhost/` stops serving the product. `GET http://127.0.0.1/api/businesses` still returns HTTP 200. Namespace `bizfinder` and release `bizfinder` remain.
