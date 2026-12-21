# Research: Authenticate All Writes

Resolves the open technical choices for [plan.md](./plan.md). No `NEEDS CLARIFICATION` was left in the plan. Every decision below is checked against the live files named in it.

## R1. Where Kong's `jwt` plugin attaches, and how "all writes" stays true later

**Decision**: Attach `jwt` per route, by method, and make the write routes default-deny on the two public prefixes.

| Route | Service | Match | Methods | `jwt` |
|-------|---------|-------|---------|-------|
| `business-public` | business | prefix `/api/businesses` | `GET`, `OPTIONS` | no |
| `business-write` (new) | business | prefix `/api/businesses` | `POST`, `PUT`, `PATCH`, `DELETE` | yes |
| `review-create` | review | regex `~/api/businesses/[^/]+/reviews$`, `regex_priority: 200` | `POST`, `OPTIONS` | yes (unchanged) |
| `review-list` | review | same regex | `GET`, `OPTIONS` | no (unchanged) |
| `review-read` | review | prefix `/api/reviews` | `GET`, `OPTIONS` | no (unchanged) |
| `review-write` (new) | review | prefix `/api/reviews` | `POST`, `PUT`, `PATCH`, `DELETE` | yes |

**Rationale**: Today `business-public` carries `GET`, `POST`, `OPTIONS` with no `jwt` (comment in `kong.yml`: "business create stays open until story 13"). Removing `POST` from it and adding a sibling route with the write verbs closes the hole without touching reads. Using all four write verbs on the prefix means a future `PUT /api/businesses/{id}` or `DELETE /api/reviews/{id}` is already behind the token before anyone writes the handler: an anonymous call gets `401` at the edge, never reaching the service. This is what makes FR-002 ("any update or delete address that exists or is added") true by construction. `POST /api/businesses/{id}/reviews` still matches `review-create` because regex routes with `regex_priority: 200` win over prefix routes (already relied on by the current file and proven in spec 005).

**Alternatives considered**:

- `jwt` at service level with an exception for `GET`: Kong plugins are not method-conditional, so reads would need a second service. More moving parts, and it would change the `quota-keys`/`stamp-author` plugin layout the current design depends on.
- Enumerate only `POST` on the business route: closes today's hole but leaves the next write route open until someone remembers. Rejected; that is the failure the story exists to prevent.
- Authorization-by-allowlist for GET (deny everything, allow named reads): flips the model for the whole gateway and risks breaking public reads. Out of scope.

**Notes**:

- The `jwt` plugin block (`key_claim_name: iss`, `claims_to_verify: [exp]`, `header_names: [authorization]`, `uri_param_names: []`, `cookie_names: []`, `run_on_preflight: false`) is copied verbatim from `review-create`. It is repeated per route, like the quota script already is. YAML anchors were considered; Kong's declarative loader parses them, but a copy keeps each route self-contained and matches the file's current style. Either is acceptable at implementation time; `kong config parse` / a Kong restart is the check.
- `OPTIONS` stays only on the read routes, so a browser preflight is answered by `cors` (priority 2000, `preflight_continue: false`) before `jwt` and before the quota counter, as today.
- A valid token whose `sub` is not a UUID still passes `jwt` but the existing `post-function` does not stamp `X-User-Id`; the service middleware (R2) then returns `401`. That is the intended defense in depth.
- `jwt` runs before `post-function`, so a `401` at the edge does not consume a quota bucket (existing comment in the file). Unchanged.

## R2. Capability check: method-based middleware, registered once

**Decision**: In each service add `RequireUserIDOnWrites` (Fiber middleware, `internal/common/identity.go`) and register it with `app.Use(...)` in `CreateApp`, after `requestLog`/`otelHTTP`/`httpMetrics`/`cors`/`compress`/`recover` and before the routes. Behavior:

- `GET`, `HEAD`, `OPTIONS`: pass through, no header required (this keeps `/health`, `/ready`, `/metrics`, `/swagger/*`, and every read open).
- `POST`, `PUT`, `PATCH`, `DELETE`: read `X-User-Id`, trim, `uuid.Parse`. Missing or unparsable: `common.Unauthorized(c, ...)` (`401`, body `{"message": ...}`), no handler runs, nothing is stored. Valid: store the canonical UUID in `c.Locals("user_id")` and continue.
- Handlers read the identity through `common.UserID(c)`; they never re-parse the header.

**Rationale**: The story says "middleware (or the same helper in both modules)". Method-based beats route-based because the spec's inventory is open-ended (FR-002). It also gives a uniform answer for a write to a route that does not exist yet: `401` without the header, `404`/`405` with it, never an anonymous success. Review already does this check inside `PostReview` via `requireUserID`; moving it up keeps the exact message and status, so the existing 401 tests keep their meaning. Registering after `requestLog` means refused calls are still logged with method, path and status, and `user_id` when the header was present (the existing `requestLog` already records it).

**Alternatives considered**:

- Wrap each write route (`app.Post(path, common.RequireUserID, handler)`): explicit, but a new route can forget it, which recreates the story's original gap at the capability layer.
- Keep a helper called inside each handler (what review does today): works for review, but business has no such helper and the handler-level approach scales worst of the three.
- Group routing (`app.Group("/businesses", ...)`): ties the guard to path layout; method-based is simpler and independent of layout.

**Notes**: `uuid.Parse` also accepts forms like `urn:uuid:...` and 32 hex digits without dashes. Review already accepts those and stores `id.String()`; the middleware keeps that rule and canonicalizes, rather than tightening behavior this feature is not asked to change. Kong only ever sends the canonical 36-character form.

## R3. Shared helper across two Go modules

**Decision**: Duplicate the ~30-line middleware in each module's `internal/common`, identical in shape and tests. Do not create a shared module.

**Rationale**: `business-bizfinder` and `review-bizfinder` are separate Go modules (different `go.mod`, different module paths, already duplicated `internal/common/response.go`). A shared module means a third `go.mod`, `replace` directives or publishing, Dockerfile build-context changes for both images, and CI path-filter changes. That is far more machinery than the code it would share, and the repo already accepts this duplication for `response.go`, `requestLog` and `requestStatus`. The story explicitly allows "the same helper in both modules".

**Alternatives considered**: shared internal module with `go.work`/`replace` (build and image complexity, rejected); copy via `go generate` (extra tooling, rejected).

## R4. Business owner stays out

**Decision**: Business create requires the trusted author but does not store it. `business.businesses` and the business JSON are unchanged.

**Rationale**: Spec FR-004, and `specs/005-api-gateway/data-model.md` fixes the business record as unchanged. Story 13 only asks the service to see `X-User-Id` and not to accept an owner from the body. Observability is already in place: `requestLog` writes `user_id` for any request that carries the header, so "the service sees `X-User-Id` = `sub`" is provable from the container log (quickstart). Persisting ownership would need a column, a migration, an API contract change, and CDC/search implications; it is a separate feature if wanted.

**Side observation, out of scope**: `domain.BusinessDTO` accepts `avg_rating`, `review_count` and `ranking_score` in the body of `POST /businesses`, and the business e2e tests use that. That is existing behavior and not part of this feature; sign-in now limits who can send it. It is recorded here so a later ranking-integrity story can pick it up.

## R5. Tests

**Decision**:

- `internal/common/identity_test.go` (both modules): table test of method x header (absent, blank, `1`, garbage, valid UUID, uppercase UUID) -> status and whether the next handler ran; `GET` never requires the header; `c.Locals` carries the canonical value.
- `cmd/api_test.go` (both modules): through `CreateApp()`, `POST`/`PUT`/`PATCH`/`DELETE` on a business and a review path without header -> `401`; with a UUID header on a path with no route -> not `401` (`404`/`405`); `GET /health` still `200`. These need no database.
- `internal/business/handler_test.go` (e2e tag): `newBusinessApp` mounts the middleware like `CreateApp`; `postBusiness` and the invalid-body test send a UUID `X-User-Id`; add one case "no header -> `401` and `GET /businesses` still `404` (empty)" and one "body with extra author field is ignored".
- `internal/review/handler_test.go` (e2e tag): `newReviewApp` mounts the middleware; existing missing/invalid-header and `409` cases must pass unchanged.
- Edge is proven by the quickstart, not by Go tests.

**Rationale**: Matches constitution V and the existing `e2e`/`integration` tag split. Keeping the app construction in tests aligned with `CreateApp` avoids a test mounting handlers without the guard and passing for the wrong reason.

## R6. Local proof without paid services (Compose, then minikube)

**Decision**: Prove on Compose profile `gateway` first (fast loop, same as spec 005), then repeat the edge and direct checks on the already-running minikube.

- Compose: `make gateway/up`. Kong reads `infra/kong/kong.yml` through a read-only bind mount; after editing it, `docker compose ... restart kong`. The services need a rebuild (`make gateway/up` rebuilds, or `docker compose ... up -d --build business review`).
- minikube: `make k8s/deploy` already (a) builds and `minikube image load`s the three images for `TAG`, (b) re-applies the `kong-declarative` ConfigMap from `infra/kong/kong.yml`, and (c) passes a `kong.configChecksum` so the Kong pod restarts when the file changes. No chart edit is needed. Token and issuer: port-forward Keycloak to `localhost:8080` so the token's `iss` stays `http://localhost:8080/realms/bizfinder`; visitor calls go through the ingress on `127.0.0.1` with `minikube tunnel` running (same recipe as `specs/009-web-experience/quickstart.md`). Direct-to-service checks use `kubectl port-forward` to `svc/business` (8080) and `svc/review` (8081).

**Rationale**: Reuses what already works and costs nothing. Nothing in this feature needs a paid component, so no substitute is needed; Docker/Compose/minikube are only the environment the proof runs in.

**What the operator may need to run**: the Docker/Compose commands and `make k8s/deploy` need Docker running (and the minikube context selected for the cluster pass). `minikube tunnel` and two `kubectl port-forward` processes run in their own terminals. Exact commands are in [quickstart.md](./quickstart.md).

## R7. Documentation

**Decision**:

- Root `README.md` "Entrada pública": replace the sentence that says only review create needs a sign-in with the method + path table from [contracts/write-routes.md](./contracts/write-routes.md), and state that the capabilities expect `X-User-Id` (Keycloak `sub`) only on non-safe methods.
- `stories/03-business-service.md` line 34: remove "até lá, interno/dev".
- `business-bizfinder` and `review-bizfinder` Swagger: `POST /businesses` gains the `X-User-Id` header parameter and a `401` response; review annotations are already correct. Regenerate with `make docs/business` and `make docs/review`.
- `specs/005-api-gateway` is history and stays as written. Its "Out of this contract" list is closed by this feature's contracts.

**Rationale**: Satisfies spec FR-010 and SC-009 and constitution Delivery rule 3 (do not leave a story or doc contradicting live behavior).

## R8. Out of scope (kept explicit)

- New update/delete product behavior for businesses or reviews. Only the guard that covers them when they appear.
- Roles, per-owner authorization ("only the author may delete their review"), audience enforcement, quota changes, CORS origins, realm changes, key rotation.
- Persisting a business owner (R4).
- Checking the token inside the services. They keep trusting `X-User-Id` from the edge, as the constitution requires.
