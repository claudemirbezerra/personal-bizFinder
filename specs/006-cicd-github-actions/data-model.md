# Data Model: Versioned Image Pipeline

No Postgres table and no migration. This feature’s entities are pipeline runs and published image tags. Tag rules and trigger rules are in [contracts/pipeline-images.md](./contracts/pipeline-images.md).

## Commit identifier

The revision label shared by every image produced for one git commit.

| Piece | Rule |
|-------|------|
| Value | Full git commit SHA (`github.sha` on Actions; the same hex string locally when rehearsing) |
| Scope | One value for `business`, `review`, and `migrate` of that revision |
| Consumers | Story 10 deploy points every component at this identifier |

Relationships:

- One commit identifier maps to at most one publish attempt per image name.
- A deployable revision is one where all three image records exist for that identifier.

## Domain image

A built package of one domain capability.

| Piece | Rule |
|-------|------|
| Names | `business` or `review` |
| Remote reference | `ghcr.io/<owner>/<name>:<commit-identifier>` |
| Local rehearsal reference | `localhost:5000/<name>:<commit-identifier>` (or `IMAGE_REGISTRY` override) |
| Build context | `business-bizfinder/` or `review-bizfinder/` with that folder’s Dockerfile |

State:

```text
absent --checks pass + build--> built --push on main (or local publish)--> published
absent --checks fail--> absent (no publish)
built --pull_request--> built (never published)
```

## Migration image

A built package of the shared SQL migrations.

| Piece | Rule |
|-------|------|
| Name | `migrate` |
| Remote reference | `ghcr.io/<owner>/migrate:<commit-identifier>` |
| Local rehearsal reference | `localhost:5000/migrate:<commit-identifier>` |
| Build context | `infra/migrate/` (`FROM migrate/migrate` + `COPY migrations /migrations`) |
| Owner workflow | `business-ci.yml` (build and remote publish) |

Relationships:

- Shares the commit identifier with the two domain images.
- Proven indirectly: both capabilities’ integration and e2e jobs apply every file under `infra/migrate/migrations` to a disposable database before this image may publish on `main`.

State: same as domain image (`absent` → `built` → `published` only on allowed publish events).

## Pipeline run

One execution of `business-ci` or `review-ci` for one commit and one event.

| Piece | Rule |
|-------|------|
| Event | `pull_request`, `push` to `main`, or `workflow_dispatch` |
| Jobs | `test`, `integration`, `e2e`, then `docker-build` (needs the three check jobs) |
| Result | pass only if every required job for that workflow passed |
| Publish side effect | On allowed `main` events, creates or updates the published image records this workflow owns |

Relationships:

- A migration-only pull request creates **two** pipeline runs (both workflows).
- A `main` push creates **two** pipeline runs; the revision is deployable only when both passed and all three images are published.

## Proposed change

A pull request that has not been accepted onto `main`.

| Piece | Rule |
|-------|------|
| May run | Path-filtered pipelines |
| May build | Images for the pipelines that ran |
| Must not | Publish to GHCR or any remote registry |

## What is not an entity here

- Kong, Keycloak, frontend, or observability images.
- ECR repositories or AWS roles from `publish-ecr.yml`.
- Application rows in Postgres (unchanged by this feature).
