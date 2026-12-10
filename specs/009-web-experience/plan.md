# Implementation Plan: Web Experience

**Branch**: `cursor/web-experience-plan` | **Date**: 2026-12-10 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/009-web-experience/spec.md`

## Summary

Ship the visitor product from `personal-bizFinder-front` and leave this lab as the place for the spec, the plan, and the two browser allow-list edits. The app is Vite, React 18, and TypeScript. Visitors search and read without an account. Sign-in and registration stay on the existing realm through `keycloak-js` (authorization code, PKCE S256, token in the adapter). Review create is the only write, sent to Kong with the bearer token. On minikube the product is its own Helm release, `bizfinder-web`, opened at `http://web.local/`. The host-less Ingress that already sends `/` to Kong is not retaken, so `http://127.0.0.1/api/businesses` stays the catalog door.

## Technical Context

**Language/Version**: TypeScript on React 18, built by Vite. Node LTS only in the image build stage. Runtime is `nginxinc/nginx-unprivileged` on port 8080. This lab’s edits are YAML and JSON only. No new Go.

**Primary Dependencies**: React Router, `ky`, `keycloak-js`, Vitest, Testing Library. Helm 3 for the companion chart. The lab’s existing minikube, ingress-nginx, Kong 3.9, and Keycloak stay as specs 005 and 008 left them.

**Storage**: None in the product. Businesses and reviews stay in the lab. The access token stays in the Keycloak adapter for the page lifetime. A realm session is what `check-sso` restores. No password is stored.

**Testing**: `npm test` in the companion project for the three smoke cases in [contracts/visitor-web.md](./contracts/visitor-web.md). The deploy proof is [quickstart.md](./quickstart.md) on the running minikube: `web.local` serves the app, the old catalog URL still returns 200, sign-in returns to `web.local`, and a second review shows the plain sentence. No new GitHub Actions workflow.

**Target Platform**: The developer machine. Daily use is the Vite server at `http://localhost:5173` against Compose (`localhost:8000` and `localhost:8080`). Acceptance of the cluster story is minikube with `minikube tunnel` and a hosts entry for `web.local`.

**Project Type**: Static web client in a second repository, plus a one-workload Helm chart. This repository only widens the browser allow-list.

**Performance Goals**: Lab scale. Search, open, and a review each finish in the time the spec already sets (under one minute for a person, not a latency budget). No new rate limit.

**Constraints**: The browser calls Kong and the realm, never `business` or `review` by cluster DNS. Issuer stays `http://localhost:8080/realms/bizfinder`. Kong CORS keeps the regex form already in `kong.yml`. A running realm is updated in place because `--import-realm` skips it. No paid account, no second cluster, no business-create screen, no review edit or delete.

**Scale/Scope**: Four routes worth of UI (`/`, `/businesses/{id}`, not-found, and the sign-in redirect). One Deployment. Two files in this lab (`infra/kong/kong.yml`, `infra/keycloak/bizfinder-realm.json`).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Proof is the running minikube plus the local Vite server. Image load needs no registry. No paid cloud |
| II Architecture boundaries | PASS | No new Go service. Catalog traffic stays on Kong. Identity stays Keycloak. The browser already talks to Keycloak for sign-in (story 08); it still does not talk to the domain services |
| III Trust edge / writes | PASS | Reads stay public. The only write sends the realm token to the existing review route. The product does not set `X-User-Id`. Rating stays 1–5. Duplicate stays the catalog’s 409 |
| IV Match existing service patterns | PASS | No handler, repository, or migration change. The new container is the unprivileged nginx image, not a Go service |
| V Tests and incremental delivery | PASS | Smoke tests ship with the client. Cluster install is the next step after spec 008, not a rewrite of it. CI workflows in this lab stay as they are |
| Stories / Spec Kit | PASS | Spec 009 refines story 11. Research R2 and R3 record the companion repo and `web.local` so the existing Ingress proof stays intact |

**Post–Phase 1 re-check**: PASS. Contracts keep the catalog paths, the issuer, the host-less Kong Ingress, and a separate Helm release. The quickstart still curls `http://127.0.0.1/api/businesses` after the web release is installed and after it is removed. Complexity Tracking is empty.

## Project Structure

### Documentation (this feature)

```text
specs/009-web-experience/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── visitor-web.md     # routes, catalog calls, smoke tests
│   └── cluster-web.md     # release, allow-list, proof calls
└── tasks.md               # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
infra/kong/kong.yml                    # second CORS origin ^^http://web.local$ on both services
infra/keycloak/bizfinder-realm.json    # client web also allows http://web.local
```

Companion project `personal-bizFinder-front` (not a tree in this lab):

```text
index.html
package.json
vite.config.ts
Dockerfile                             # Node build, then nginxinc/nginx-unprivileged
nginx.conf                             # SPA fallback
.env.example
src/
├── main.tsx
├── app.tsx                            # routes
├── auth/session.tsx                   # keycloak-js
├── api/client.ts                      # ky, base URL, bearer only on the write
├── pages/search-page.tsx
├── pages/business-page.tsx
└── pages/not-found.tsx
deploy/helm/bizfinder-web/
├── Chart.yaml
├── values.yaml
└── templates/                         # Deployment, Service, Ingress host web.local
```

**Structure Decision**: Product code and its chart stay in the companion project (research R2). This lab only widens Kong and the realm client (research R7). The chart is a second Helm release in namespace `bizfinder`, so `helm uninstall bizfinder-web` cannot take the catalog with it. Vite bakes one API address per build: port 8000 for dev, `127.0.0.1` for the cluster image (research R4).

## Complexity Tracking

None. The second repository and the second Helm release are the spec’s delivery boundary (research R2, R3), not a break of a constitution gate. The in-place realm update exists because Keycloak will not reimport a realm that is already there (research R7).
