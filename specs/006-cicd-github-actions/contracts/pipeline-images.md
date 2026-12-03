# Contract: Pipeline triggers and image tags

Caller-visible rules for the versioned image pipeline. Entity shapes: [data-model.md](../data-model.md). Decisions: [research.md](../research.md).

## Workflows

| File | Owns checks for | Owns images |
|------|-----------------|-------------|
| `.github/workflows/business-ci.yml` | `business-bizfinder` | `business`, `migrate` |
| `.github/workflows/review-ci.yml` | `review-bizfinder` | `review` |
| `.github/workflows/publish-ecr.yml` | (legacy) | none for this feature |

## When a workflow runs

### Pull request

| Workflow | Paths that start it |
|----------|---------------------|
| Business CI | `business-bizfinder/**`, `infra/migrate/**`, `.github/workflows/business-ci.yml` |
| Review CI | `review-bizfinder/**`, `infra/migrate/**`, `.github/workflows/review-ci.yml` |

A PR that touches only docs outside those paths does not need these workflows.

### Push to `main`

Both workflows run on every push. **No path filter.**

### Manual dispatch

Both workflows keep `workflow_dispatch`. Publish is allowed only when the ref is `main`.

## Checks (required before build/publish)

| Workflow | Unit | Integration | End-to-end |
|----------|------|-------------|------------|
| Business CI | `go test ./...` in `business-bizfinder` | `make test/integration` | `make test/e2e` |
| Review CI | `go test ./...` in `review-bizfinder` | `make test/integration-review` | `make test/e2e-review` |

Integration and e2e apply every migration under `infra/migrate/migrations` to a disposable Postgres. A migration that cannot be applied fails the job.

`docker-build` runs only after `test`, `integration`, and `e2e` succeed (`needs`).

## Build vs publish

| Event | Build | Push to GHCR |
|-------|-------|--------------|
| `pull_request` | yes (images the workflow owns) | never |
| `push` to `main` (checks green) | yes | yes |
| `workflow_dispatch` on `main` (checks green) | yes | yes |
| any other ref | yes when the workflow runs | never |

GHCR login uses only `GITHUB_TOKEN` with `packages: write` on the publish job. No repository secret is required for this feature.

## Image references

Remote (real `main` publish):

```text
ghcr.io/<owner>/business:<sha>
ghcr.io/<owner>/review:<sha>
ghcr.io/<owner>/migrate:<sha>
```

`<sha>` is the full commit SHA. `<owner>` is `github.repository_owner`.

Local rehearsal (never GHCR):

```text
localhost:5000/business:<id>
localhost:5000/review:<id>
localhost:5000/migrate:<id>
```

`<id>` is the same string for all three (a commit SHA or a lab label such as `local-proof`).

## Deployable revision

A commit is **deployable** for story 10 when all of the following are true:

1. Business CI for that commit passed.
2. Review CI for that commit passed.
3. These three tags exist for that commit’s SHA: `business`, `review`, `migrate`.

If one workflow fails on `main`, that workflow must not push its images. The other workflow may still push. The commit remains non-deployable until all three tags exist from green runs.

## Out of contract

- Building or publishing Kong, Keycloak, frontend, or observability images.
- Starting or requiring `publish-ecr.yml`.
- Pushing from the local quickstart to GHCR or ECR.
