# Implementation Plan: Versioned Image Pipeline

**Branch**: `006-cicd-github-actions` | **Date**: 2026-11-19 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/006-cicd-github-actions/spec.md`

## Summary

Finish the GitHub Actions pipelines so a pull request that touches `business-bizfinder`, `review-bizfinder`, or `infra/migrate` runs that capability’s unit, integration, and end-to-end checks and builds images without publishing. Every green push to `main` publishes `business`, `review`, and `migrate` to GHCR under the same commit SHA, using only `GITHUB_TOKEN`. Acceptance is a local Docker rehearsal (checks + builds + local registry) so nothing paid is required. The legacy ECR workflow stays manual-only.

## Technical Context

**Language/Version**: Workflow YAML for GitHub Actions. Go 1.26.3 as already pinned in `business-bizfinder/go.mod` and `review-bizfinder/go.mod` (consumed via `actions/setup-go` `go-version-file`). No new Go module.

**Primary Dependencies**: Existing Actions pins in the two CI files (`actions/checkout@v7.0.1`, `actions/setup-go@v7.0.0`, `docker/setup-buildx-action@v3.11.1`, `docker/login-action@v3.4.0`, `docker/build-push-action@v6.18.0`). Local proof: Docker Engine, `registry:2`, Make targets already used for tests and image builds.

**Storage**: No application database change. GHCR holds published images for real `main` runs. Local proof uses a disposable registry on `localhost:5000`. Integration/e2e continue to use testcontainers Postgres and apply all files under `infra/migrate/migrations`.

**Testing**: Gate = existing Make targets (`go test ./...` in each module, `make test/integration`, `test/integration-review`, `test/e2e`, `test/e2e-review`). Feature proof = [quickstart.md](./quickstart.md) against local containers. A live Actions run on GitHub is optional and must stay inside free quota; it is not the Done gate if it would bill.

**Target Platform**: GitHub-hosted `ubuntu-latest` runners for remote CI; developer machine with Docker for the unpaid rehearsal.

**Project Type**: Delivery / DevOps. Touches `.github/workflows/`, root `Makefile`, and root `README.md`. Does not add a domain service, Kong route, or migration.

**Performance Goals**: Lab scale. PR feedback is “checks finished on the runner”; no SLA beyond “failed test blocks publish”. Module cache via setup-go is enough.

**Constraints**: No AWS account, no ECR trigger expansion, no paid registry in the acceptance path. No secrets committed. Path filters on `pull_request` only. Push to `main` has no path filter. Kong, Keycloak, frontend, and observability are out of this pipeline. Optional golangci-lint is out of scope.

**Scale/Scope**: Two workflow files, three image names (`business`, `review`, `migrate`), one commit SHA tag scheme, README badges/docs, and a small set of Make targets for local registry publish.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Gate | Status | Notes |
|------|--------|--------|
| I Lab / local-first | PASS | Acceptance is local Docker + local registry. No EKS, no paid runner required, no Terraform AWS |
| II Architecture boundaries | PASS | No new Go service. Kong and Keycloak stay out of the image pipeline. Only business, review, and migrate images |
| III Trust edge / writes | PASS (N/A) | This feature does not change HTTP auth or write gates |
| IV Match existing service patterns | PASS | No handler/service/repository rewrite. Dockerfiles and test tags stay as today unless a build break forces a fix |
| V Tests and incremental delivery | PASS | CI enters with unit + integration + e2e; GHCR by SHA; ECR legacy left alone; Compose day-to-day unchanged |
| Stories / Spec Kit | PASS | Spec 006 refines story 09; plan implements that spec. Existing workflows are the baseline and may change |

**Post–Phase 1 re-check**: PASS. Contracts name triggers, image tags, and the deployable rule (all three tags) without inventing a fourth domain service or a paid registry. Quickstart never pushes to GHCR. Complexity Tracking empty — no constitution violation to justify.

## Project Structure

### Documentation (this feature)

```text
specs/006-cicd-github-actions/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── pipeline-images.md   # triggers, tags, publish rules, deployable set
└── tasks.md                 # /speckit-tasks (not this command)
```

### Source Code (repository root)

```text
.github/workflows/
├── business-ci.yml          # PR paths + push main; test/integration/e2e; build/push business + migrate
├── review-ci.yml            # PR paths + push main; test/integration/e2e; build/push review
└── publish-ecr.yml          # unchanged; workflow_dispatch only; not a required check

Makefile                     # existing test + docker/build-*; add local registry up/down + publish-local
README.md                    # badges for both workflows; GHCR tags; local proof pointers

business-bizfinder/Dockerfile          # input; change only if build breaks
review-bizfinder/Dockerfile            # input; change only if build breaks
infra/migrate/Dockerfile               # input; FROM migrate/migrate + COPY migrations
```

**Structure Decision**: Keep two workflow files (research R1) and teach them the trigger/publish rules the README already describes. Local Make targets mirror the remote publish shape against `localhost:5000` so story 10 can later swap the registry host without changing tag names. No new package under `business-bizfinder` or `review-bizfinder`.

## Complexity Tracking

> No constitution violations require justification for this feature.
