# Research: 006-cicd-github-actions

## R1 — Two workflows, not one matrix

**Decision**: Keep and finish `.github/workflows/business-ci.yml` and `.github/workflows/review-ci.yml`. Do not merge them into one matrix file in this feature.

**Rationale**: Both files already exist with the right job shapes (unit → integration → e2e → docker-build). Story 09 allows “matrix or separate”. Separate files keep path filters readable, keep one badge per capability, and match the README that already links Business CI. A single matrix would rewrite both files for no outcome gain.

**Alternatives considered**:

- One `ci.yml` with a matrix of `business` / `review` — fewer files, harder path filters, and a bigger rewrite of working job lists.
- Reusable workflow called twice — extra indirection for a lab with two services. Defer until a third domain service appears.

## R2 — Triggers and path filters

**Decision**:

| Event | Paths | Behavior |
|-------|-------|----------|
| `pull_request` on `business-ci.yml` | `business-bizfinder/**`, `infra/migrate/**`, `.github/workflows/business-ci.yml` | Run business checks; build business (+ migrate when migrate paths or every business PR build — see R3); never push |
| `pull_request` on `review-ci.yml` | `review-bizfinder/**`, `infra/migrate/**`, `.github/workflows/review-ci.yml` | Run review checks; build review; never push |
| `push` to `main` | no path filter | Both workflows always run; after green checks, push the images each owns |
| `workflow_dispatch` | n/a | Same jobs; push only when the ref is `main` (re-publish the same SHA) |

**Rationale**: Spec FR-015 and story 09 put path filters on pull requests only. A push to `main` with no path filter is what keeps `business:<sha>`, `review:<sha>`, and `migrate:<sha>` available together for story 10. Including the workflow file itself in the PR paths catches a broken pipeline edit before merge. `workflow_dispatch` on `main` covers acceptance scenario “publish the same three identifiers again” without a new commit.

**Alternatives considered**:

- Path filters on `main` — story 09 rejects this: a business-only commit would leave `review:<sha>` and `migrate:<sha>` missing.
- Drop `workflow_dispatch` — loses manual re-publish and the current recovery path the files already use.
- `dorny/paths-filter` inside one workflow — useful for a monolith matrix; unnecessary with two files.

## R3 — Which workflow owns which image

**Decision**:

| Image | Built on PR when | Published on green `main` by |
|-------|------------------|------------------------------|
| `business` | `business-ci` runs | `business-ci` → `ghcr.io/<owner>/business:<sha>` |
| `migrate` | `business-ci` runs (always when that workflow runs, including migration-only PRs) | `business-ci` → `ghcr.io/<owner>/migrate:<sha>` |
| `review` | `review-ci` runs | `review-ci` → `ghcr.io/<owner>/review:<sha>` |

A migration-only PR triggers **both** workflows (shared `infra/migrate/**` path). Business CI builds business + migrate; review CI builds review; none push.

**Rationale**: Today business-ci already builds migrate. Putting migrate only there avoids double-push races on the same tag. On every `main` push both workflows run, so all three tags appear for that SHA when both succeed.

**Alternatives considered**:

- Also push migrate from review-ci — duplicate work and possible tag overwrite races.
- A third `migrate-ci.yml` — extra file for an image that has no unit tests of its own; migrations are already proven by both services’ integration/e2e jobs.

## R4 — Publish gate and “deployable” meaning

**Decision**:

- `docker-build` `needs: [test, integration, e2e]`.
- `push: true` only when `(github.event_name == 'push' || github.event_name == 'workflow_dispatch') && github.ref == 'refs/heads/main'`.
- On pull_request: always `push: false` (build still runs).
- Login to GHCR only when that push expression is true, with `permissions.packages: write` on the job and `password: ${{ secrets.GITHUB_TOKEN }}`.
- A revision is **deployable** only when all three tags exist for that SHA. If one workflow fails on `main`, the other may still publish its image; story 10 must require all three before `helm upgrade`. Document that in the contract and README.

**Rationale**: Spec edge case allows one capability to pass while the other fails: the failed side does not publish; the commit is not a successful pipeline result until all three images exist. Independent workflows cannot atomically withhold the green side without a custom coordinator. The deployable rule is the coordinator story 10 already needs.

**Alternatives considered**:

- One workflow so a single red job blocks every push — stronger atomicity, larger rewrite (see R1).
- Soft fail on PR builds — would publish broken images; rejected by FR-008 / FR-009.

## R5 — Actions and cache (keep current pins)

**Decision**: Keep the actions already pinned in the two workflow files:

- `actions/checkout@v7.0.1`
- `actions/setup-go@v7.0.0` with `go-version-file` + `cache-dependency-path` on each module’s `go.sum`
- `docker/setup-buildx-action@v3.11.1`
- `docker/login-action@v3.4.0`
- `docker/build-push-action@v6.18.0`

Do not add `golangci-lint` in this feature.

**Rationale**: Spec marks optional lint out of scope. setup-go’s built-in module cache covers story 09’s cache ask without a separate `actions/cache` step. Pinning stays as today unless a pin breaks during implement.

**Alternatives considered**:

- Add golangci-lint now — nice, not required, can fail the lab on style unrelated to story 09 DoD.
- Separate `actions/cache` for Go — redundant with setup-go cache.

## R6 — Local unpaid proof

**Decision**: Acceptance proof is local and does not push to GHCR or ECR.

1. Run the same Make targets the workflows call: `go test ./...` in each module, `make test/integration`, `make test/integration-review`, `make test/e2e`, `make test/e2e-review`.
2. Build with existing `make docker/build-business`, `docker/build-review`, `docker/build-migrate` (tag `IMAGE_TAG=<sha-or-local>`).
3. Stand-in for “publish on main”: start a disposable local registry (`registry:2` on `localhost:5000`), then Make targets that tag and push `localhost:5000/business:<id>`, `localhost:5000/review:<id>`, `localhost:5000/migrate:<id>` only after a gate script confirms the checks passed (or the quickstart runs checks first by hand).
4. Stand-in for “failed check does not publish”: skip or refuse the local push step when a check failed; confirm the local registry has no new tags for that id.

Add Makefile targets such as `docker/registry-up`, `docker/registry-down`, `docker/publish-local` (or three publish targets sharing `IMAGE_REGISTRY ?= localhost:5000` and `IMAGE_TAG`). Document the sequence in [quickstart.md](./quickstart.md). Do not require a live Actions run that creates a bill.

**Rationale**: Spec FR-010 and the user’s cost constraint. A local registry proves tag shape and “three images, one id” without GHCR permissions or network charges. testcontainers already supply the disposable Postgres the integration/e2e jobs use on the runner.

**Alternatives considered**:

- Only `docker build` without a registry — proves build, not “published under one identifier”.
- Push to GHCR from a laptop — needs package permissions and is a remote publish, which acceptance must not require.
- Minikube image load — belongs to story 10, not this pipeline feature.

## R7 — README and badges

**Decision**: Update the root README CI section to:

- Badge + link for Business CI and Review CI, using the current repo name `personal-bizFinder` (today the badge still says `personal-yelp`).
- Table covering PR path rules, `main` publish of all three images, `GITHUB_TOKEN` only, and local Make build/publish-local pointers.
- Explicit note that `.github/workflows/publish-ecr.yml` is legacy, manual-only, and not part of the MVP gate.

**Rationale**: Spec FR-012 and SC-006. The front page already claims PR + `main` behavior the YAML does not implement; the plan makes docs and files match.

**Alternatives considered**:

- Badge only in `stories/` — weaker discoverability than the root README the lab already uses.

## R8 — Legacy ECR workflow

**Decision**: Leave `.github/workflows/publish-ecr.yml` unchanged (`workflow_dispatch` only). Do not add `pull_request` or `push` triggers. Do not make it a required check.

**Rationale**: Spec FR-014 and constitution V. Touching it risks someone enabling AWS credentials and a bill.

**Alternatives considered**:

- Delete the file — out of scope; story says leave ECR out until a cloud phase.
- Convert it to GHCR — duplicates business-ci.

## R9 — No domain code changes unless the image build breaks

**Decision**: Do not change Go handlers, tests, or Dockerfiles unless implement finds a build break. Pipeline work is workflows, Makefile local-publish helpers, and README.

**Rationale**: Spec assumption: health and existing images are inputs. Constitution IV is about service patterns; this feature is delivery, not a new domain service.

**Alternatives considered**:

- Refactor Dockerfiles for cache mounts now — optimization, not required for DoD.
