# Research: Web Experience

## R1 — Product stack

**Decision**: The companion project is a Vite + React 18 + TypeScript single-page app. Routing is React Router. Catalog calls go through `ky`. Sign-in uses `keycloak-js`. Tests are Vitest and Testing Library. The cluster image is a multi-stage build: a Node LTS stage runs the production build, then `nginxinc/nginx-unprivileged` serves the files on port 8080. Nginx falls back to `index.html` for client routes.

**Rationale**: Story 11 and constitution principle II already name Vite, React, and TypeScript, and they forbid a Go auth service. `keycloak-js` is the adapter that keeps the access token in memory and sends the browser to the existing realm with authorization code. PKCE S256 is the adapter default and the realm already requires it. `ky` is the thin fetch wrapper the story prefers. The unprivileged nginx image matches the lab’s non-root containers and does not need a second process model. Vite’s default `appType: 'spa'` covers the dev server; the cluster image still needs its own fallback because nginx does not.

**Alternatives considered**:

- Fetch without `ky` — allowed by the story, but a wrapper keeps the base URL and the bearer header in one place.
- Axios — heavier than the story’s preference.
- A design-system or component library — the spec forbids a second product on the first view.
- Next.js or another server runtime — the story is a static client, and the cluster proof is a static image.
- Root nginx — the lab’s other containers are non-root.

## R2 — Where the product lives

**Decision**: Screens, the image, and a small Helm release live in `https://github.com/claudemirbezerra/personal-bizFinder-front`. This lab keeps `specs/009-web-experience` and the two allow-list edits in R7. This lab does not gain an `apps/web` tree. The companion chart’s release name is `bizfinder-web`, in the existing namespace `bizfinder`. It is not the `bizfinder` release.

**Rationale**: The spec splits the written plan from the product. A second Helm release can be removed without deleting Postgres, Kong, or Keycloak. Copying `infra/k8s/bizfinder` into the companion project would duplicate the lab. Folding the image into the `bizfinder` release would make every frontend change flow through this chart.

**Alternatives considered**:

- `apps/web` in this repo — rejected by the spec.
- One chart that owns both lab and web — couples the product to the lab release the cluster proofs already use.
- A full copy of the lab chart in the companion repo — two sources for Kong, Keycloak, and Postgres.

## R3 — Cluster address

**Decision**: The web product is opened at `http://web.local/` while `minikube tunnel` is running. The developer maps `web.local` to `127.0.0.1`. Its Ingress uses class `nginx`, host `web.local`, and path `/`. The lab Ingress stays a host-less path `/` to Kong. `http://127.0.0.1/api/businesses` remains the catalog door.

**Rationale**: The lab Ingress already claims every path on the main address. Taking that path would change the public-read proof from specs 007 and 008. An Ingress rule with a host is more specific than the host-less rule, so `Host: web.local` can reach the web Service while `Host: 127.0.0.1` still reaches Kong. The spec asked for the product’s own address on the same cluster.

**Alternatives considered**:

- Serve the app at `/` on `127.0.0.1` and move Kong to `/api` only — changes the door the existing proofs call.
- A path such as `/app` on the main host — the spec asks for an address, and it would still sit on the Ingress that owns `/`.
- NodePort or `kubectl port-forward` as the only door — works, but it is not the same Ingress path the rest of the lab uses.
- A second cluster — the spec forbids it.

## R4 — Build-time addresses

**Decision**: The browser reads four `VITE_` values: `VITE_API_BASE_URL`, `VITE_KEYCLOAK_URL`, `VITE_KEYCLOAK_REALM` (`bizfinder`), and `VITE_KEYCLOAK_CLIENT_ID` (`web`). Vite exposes only the `VITE_` prefix and bakes those strings into the bundle. The dev server uses `http://localhost:8000` and `http://localhost:8080`. The cluster image is built with `http://127.0.0.1` and `http://localhost:8080`. Realm and client id do not change between the two.

**Rationale**: The Compose proxy is published on port 8000. The cluster catalog is the tunnel address `127.0.0.1`, which is what specs 007 and 008 already curl. The issuer has to stay `http://localhost:8080/realms/bizfinder`, reached by the existing port-forward, because Kong already trusts that issuer. One image cannot serve both API addresses unless the values are chosen at build. A runtime config file would avoid the rebuild and is not needed for two fixed lab addresses.

**Alternatives considered**:

- One image that calls the in-cluster Service `kong:8000` — the browser cannot resolve that name, and the constitution sends the browser to the public door.
- Runtime injection from nginx — more moving parts for two known addresses.
- Point the cluster image at `localhost:8000` — that port is the Compose proxy, not the tunnel.

## R5 — Sign-in

**Decision**: `keycloak-js` starts with `onLoad: 'check-sso'`, `pkceMethod: 'S256'`, and `checkLoginIframe: false`. There is no silent-check iframe. Sign-in and account creation are `login()` and `register()`. The access token stays on the adapter. A catalog read sends no `Authorization`. The review create sends `Authorization: Bearer` from `keycloak.token` after `updateToken`. The product never stores a password and never sends `X-User-Id`.

**Rationale**: `check-sso` restores a realm session by redirecting to the issuer and back, without forcing a visitor to sign in and without writing the token to `localStorage`. The login iframe polls a third-party cookie; `web.local` and `localhost:8080` are different sites, so that iframe would drop a session the redirect had just established. PKCE S256 is what client `web` already requires. Kong already strips `X-User-Id` and stamps `sub` on the protected route. The audience `bizfinder-api` is added by the realm mapper, so the adapter does not request an extra audience.

**Alternatives considered**:

- `login-required` — blocks the public search the spec requires.
- Silent `check-sso` — another redirect URI and another iframe across two sites.
- `localStorage` for the token — the story keeps it in adapter memory.
- Password grant in the browser — that grant is for the lab’s curl smoke, not the product.

## R6 — Catalog calls the product actually makes

**Decision**: Search is `GET {base}/api/businesses/search` with optional `q`, `category`, `location`, `page`, and `size`. The body is a JSON array. An empty match is `200` and `[]`. Detail is `GET {base}/api/businesses/{id}`. Reviews are `GET {base}/api/businesses/{id}/reviews` with `limit` and `offset`, body `{ items, limit, offset }`, newest first. Create is `POST` of `{ "rating": 1-5, "comment"?: string }` to the same reviews path, with the bearer token. The product does not call `GET /api/businesses` (an empty list there is 404) and does not create businesses.

**Rationale**: The search route is the one whose empty result matches the spec’s empty state. List and search are different contracts. Review create is the only write, and it is already the JWT route. The card shows the fields the spec names and hides `ranking_score`. Comment is optional and at most 2000 characters. A second review is HTTP 409 with message `review already exists for this user and business`; the screen still shows its own sentence, “You already reviewed this business.”

**Alternatives considered**:

- `GET /api/businesses` for search — a miss is 404, which the spec says is not an empty state.
- A review form on the search page — the spec’s first view is only the brand, one line, and the search.
- Showing the 409 JSON as the page — the spec wants a plain sentence, not the payload as the only explanation.

## R7 — Allow-list for the second origin

**Decision**: Keep `http://localhost:5173` and add `http://web.local` in both places that already gate the browser. In `infra/kong/kong.yml`, both `cors` plugins gain a second origin written like the first: `^^http://web.local$`. Do not replace those entries with plain origins. In `infra/keycloak/bizfinder-realm.json`, client `web` gains redirect `http://web.local/*` and web origin `http://web.local`, and keeps the Vite pair. `make k8s/deploy` rolls Kong because the chart checksums `kong.yml`. It does not update a realm that already exists: Keycloak’s `--import-realm` skips a realm that is present. The quickstart therefore reads client `00000000-0000-4000-8000-0000000000c1` and adds the missing redirect and web origin without removing `http://localhost:5173`. A fresh cluster picks the edited realm file up on first import.

**Rationale**: Spec 005 made the Vite origin the only allowed browser origin, and Kong 3.9 echoes a single plain origin on every response. The extra `^` is what makes the match real, so `http://evil.example` still gets no allow-origin. The cluster page is a different origin from both the catalog (`127.0.0.1`) and the issuer (`localhost:8080`), so both Kong and the realm must name `http://web.local`. Editing only the realm file would leave a running lab on the old client.

**Alternatives considered**:

- One plain origin in Kong — the defect spec 005’s deployed file already works around.
- Putting the web page on `http://localhost:5173` inside the cluster — that port is the dev server, and it would hide the cluster proof.
- Deleting the Keycloak database so import runs again — throws away the running realm. The spec 008 runbook does not ask for that.
- Proxying Keycloak through Kong — story 08 keeps the issuer off the public door.

## R8 — What proves it

**Decision**: Vitest covers three smoke cases with the catalog and the adapter mocked: a search renders the returned businesses, a signed-out review action does not POST, and a 409 renders the plain sentence. The cluster proof is [quickstart.md](./quickstart.md): `web.local` serves the app, `127.0.0.1` still serves a public read, sign-in returns to `web.local`, and a second review shows the sentence. No new GitHub Actions workflow and no image registry are required.

**Rationale**: The story asks for smoke tests, not a browser farm. The spec’s deploy acceptance is the free cluster. Publishing the image would be a second pipeline and is not needed when `minikube image load` already matches spec 008.

**Alternatives considered**:

- Playwright against minikube in CI — needs a cluster the PR runner does not have.
- A GHCR workflow in the companion repo — paid-quota risk the spec does not ask for, and the loaded image is enough.
