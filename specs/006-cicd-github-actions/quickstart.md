# Quickstart: Versioned Image Pipeline

Proves [spec.md](./spec.md) on a local machine. Tag and trigger rules: [contracts/pipeline-images.md](./contracts/pipeline-images.md). Entities: [data-model.md](./data-model.md).

No step creates a cloud resource, logs in to GHCR, or uses ECR. Docker on the developer machine is enough.

## Prerequisites

- Docker Engine with permission to run containers
- Go 1.26.3 (same as `business-bizfinder/go.mod` / `review-bizfinder/go.mod`)
- Make
- Repo checkout on a branch that includes the finished workflows and Make targets from this feature
- Ports free for testcontainers (ephemeral) and local registry `5000`

## 1. Same checks the workflows run

From the repo root:

```bash
cd business-bizfinder && go test ./... && cd ..
make test/integration
make test/e2e

cd review-bizfinder && go test ./... && cd ..
make test/integration-review
make test/e2e-review
```

Expected: all commands exit 0. A broken file under `infra/migrate/migrations` fails the integration or e2e step that applies migrations.

## 2. Build the three images (PR-style: build, no publish)

```bash
export IMAGE_TAG=local-proof

make docker/build-business
make docker/build-review
make docker/build-migrate
```

Expected: local tags `business:local-proof`, `review:local-proof`, `migrate:local-proof` exist (`docker image ls`).

## 3. Failed check does not publish

Break a test temporarily, or skip step 1 on purpose after a known failure. Do **not** run the local publish targets.

Expected: the local registry (if already up from a previous run) has no new `local-proof` tags from this attempt. Restore the test before continuing.

## 4. Successful default-branch stand-in (local registry)

Start a disposable registry and publish all three under one identifier (targets added by this feature; names may match research R6):

```bash
make docker/registry-up
export IMAGE_REGISTRY=localhost:5000
export IMAGE_TAG=local-proof
make docker/publish-local
```

Expected:

- `curl -s http://localhost:5000/v2/_catalog` lists `business`, `review`, and `migrate` (names may appear as repository paths the Make targets define)
- Tags for `local-proof` exist for all three
- No login to `ghcr.io` and no AWS command ran

Tear down:

```bash
make docker/registry-down
```

## 5. README contract

Open the root `README.md` CI section.

Expected:

- Badges (or clear links) for Business CI and Review CI on `personal-bizFinder`
- Table stating PR path filters, `main` publishes all three SHA tags, and auth is only `GITHUB_TOKEN`
- Pointers to local `make docker/build-*` and the local publish rehearsal
- Note that `publish-ecr.yml` is legacy and not part of this gate

## 6. Optional: inspect workflow YAML

Open `.github/workflows/business-ci.yml` and `review-ci.yml`.

Expected (after implement):

- `pull_request` with the path filters from the contract
- `push` to `main` with no path filter
- `docker-build` needs the three check jobs
- `push: true` only on allowed `main` events
- `publish-ecr.yml` still `workflow_dispatch` only

A live run on GitHub Actions is optional and must stay inside the host’s free quota. It is not required to mark this quickstart done.
