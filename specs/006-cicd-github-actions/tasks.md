---
description: "Task list for the versioned image pipeline (story 09 CI/CD)"
---

# Tasks: Versioned Image Pipeline

**Input**: Design documents from `/specs/006-cicd-github-actions/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/pipeline-images.md, quickstart.md

**Tests**: No new unit/contract test suites. Spec and plan use the existing Make check targets as the gate, and [quickstart.md](./quickstart.md) as the unpaid end-to-end proof. Do not add golangci-lint. Do not require a live GHCR push to call a story done.

**Organization**: Phases follow spec.md US1→US4. Paths are relative to the repo root. `.github/workflows/business-ci.yml` and `.github/workflows/review-ci.yml` are shared across US1–US3 — edit them in story order (PR checks → migrate paths → main publish). Leave `.github/workflows/publish-ecr.yml` alone.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no incomplete dependencies)
- **[Story]**: US1…US4 from spec.md

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm the living baseline and the out-of-scope paid path before changing triggers

- [X] T001 Confirm `.github/workflows/publish-ecr.yml` stays `workflow_dispatch` only with no `pull_request` or `push` triggers, and do not edit that file in this feature (spec FR-014, research R8)
- [X] T002 [P] Confirm baseline inputs exist and stay the default check/build commands: `.github/workflows/business-ci.yml`, `.github/workflows/review-ci.yml`, `business-bizfinder/Dockerfile`, `review-bizfinder/Dockerfile`, `infra/migrate/Dockerfile`, and Makefile targets `test/integration`, `test/integration-review`, `test/e2e`, `test/e2e-review`, `docker/build-business`, `docker/build-review`, `docker/build-migrate`

**Checkpoint**: ECR workflow untouched. Existing job commands and Dockerfiles are the ones the plan will wire to PR/`main` events

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared Make variables and the publish predicate both workflows will use. No PR or `main` trigger change yet

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

- [X] T003 In `Makefile`, keep `IMAGE_TAG ?= local` and add `IMAGE_REGISTRY ?= localhost:5000` for the local rehearsal (research R6). Do not add registry up/down/publish targets yet (those are US4)
- [X] T004 Document the shared publish predicate that both CI files will use: push is allowed only when `(github.event_name == 'push' || github.event_name == 'workflow_dispatch') && github.ref == 'refs/heads/main'`; every other event builds with `push: false`. Put a one-line comment above the existing `docker-build` job in `.github/workflows/business-ci.yml` and `.github/workflows/review-ci.yml` stating that rule (research R4, contracts/pipeline-images.md). Do not change `on:` triggers yet

**Checkpoint**: Makefile has `IMAGE_REGISTRY`. Both workflow files still run only on `workflow_dispatch`, but the publish rule is written where implementers will apply it

---

## Phase 3: User Story 1 — Check a domain change before merge (Priority: P1) 🎯 MVP

**Goal**: A pull request that touches business or review runs that capability’s unit, integration, and e2e checks, builds the matching image(s), and never publishes

**Independent Test**: Open (or simulate via workflow YAML review) a PR touching only `business-bizfinder/**` — Business CI runs `go test ./...`, `make test/integration`, `make test/e2e`, builds business (and migrate), `push: false`. Same for `review-bizfinder/**` with Review CI. A failing check leaves `docker-build` unrun or failed with no GHCR push

### Implementation for User Story 1

- [X] T005 [US1] Update `.github/workflows/business-ci.yml` `on:` to add `pull_request` with paths `business-bizfinder/**`, `infra/migrate/**`, and `.github/workflows/business-ci.yml`, and keep `workflow_dispatch`. Keep jobs `test` (`go test ./...` in `business-bizfinder`), `integration` (`make test/integration`), `e2e` (`make test/e2e`), and `docker-build` with `needs: [test, integration, e2e]`. On `pull_request`, build `business` and `migrate` with `push: false` (do not log in to GHCR on PR). Keep existing action pins (`actions/checkout@v7.0.1`, `actions/setup-go@v7.0.0`, `docker/setup-buildx-action@v3.11.1`, `docker/build-push-action@v6.18.0`)
- [X] T006 [P] [US1] Update `.github/workflows/review-ci.yml` `on:` to add `pull_request` with paths `review-bizfinder/**`, `infra/migrate/**`, and `.github/workflows/review-ci.yml`, and keep `workflow_dispatch`. Keep jobs `test` (`go test ./...` in `review-bizfinder`), `integration` (`make test/integration-review`), `e2e` (`make test/e2e-review`), and `docker-build` with `needs: [test, integration, e2e]`. On `pull_request`, build `review` with `push: false` (no GHCR login on PR). Keep the same action pin versions as business-ci

**Checkpoint**: PR path filters exist on both files. Failed checks block `docker-build`. No image is published from a pull_request event

---

## Phase 4: User Story 2 — Catch a broken migration before merge (Priority: P1)

**Goal**: A PR that changes only `infra/migrate/**` runs both capabilities’ migration-backed checks, builds business + review + migrate images, publishes nothing, and fails if a migration cannot be applied

**Independent Test**: A PR that only edits `infra/migrate/**` starts both workflows. Integration/e2e apply every file under `infra/migrate/migrations`. A deliberately broken migration fails the run. Green run still has `push: false` for all three images

### Implementation for User Story 2

- [ ] T007 [US2] In `.github/workflows/business-ci.yml`, confirm `infra/migrate/**` is in the `pull_request` paths (from T005) and that every Business CI run that reaches `docker-build` builds both `ghcr.io/${{ github.repository_owner }}/business:${{ github.sha }}` and `ghcr.io/${{ github.repository_owner }}/migrate:${{ github.sha }}` with context `business-bizfinder` / `infra/migrate` respectively, still `push: false` on pull_request (contracts/pipeline-images.md, research R3)
- [ ] T008 [P] [US2] In `.github/workflows/review-ci.yml`, confirm `infra/migrate/**` is in the `pull_request` paths (from T006) and that a migration-only PR builds `ghcr.io/${{ github.repository_owner }}/review:${{ github.sha }}` with `push: false`. Do not add a second migrate push from review-ci (research R3)

**Checkpoint**: Migration-only PRs exercise both workflows. Broken migrations fail before any publish. Three images can be built; zero are pushed

---

## Phase 5: User Story 3 — Publish one complete revision from the default branch (Priority: P1)

**Goal**: Every green push to `main` (no path filter) publishes `business`, `review`, and `migrate` under the same commit SHA using only `GITHUB_TOKEN`. A failed check does not publish the images that job gates. Non-`main` refs never publish

**Independent Test**: After YAML is correct, a `main` push with all checks green would push three tags `:<sha>`. A failed business check skips business/migrate push. `workflow_dispatch` on `main` may re-publish the same SHA; other branches never push

### Implementation for User Story 3

- [ ] T009 [US3] Update `.github/workflows/business-ci.yml` to add `push: branches: [main]` with **no** path filter. In `docker-build`, set `permissions: { contents: read, packages: write }`. Log in to GHCR with `docker/login-action@v3.4.0` only when the T004 publish predicate is true (`registry: ghcr.io`, `username: ${{ github.actor }}`, `password: ${{ secrets.GITHUB_TOKEN }}`). Set `push` on both business and migrate `docker/build-push-action` steps to that same predicate. Tags remain `ghcr.io/${{ github.repository_owner }}/business:${{ github.sha }}` and `.../migrate:${{ github.sha }}`
- [ ] T010 [P] [US3] Update `.github/workflows/review-ci.yml` the same way: `push: branches: [main]` with no path filter; `docker-build` gets `packages: write`; GHCR login and `push` only when the T004 predicate is true; tag `ghcr.io/${{ github.repository_owner }}/review:${{ github.sha }}`
- [ ] T011 [US3] In both workflow files, ensure `docker-build` still `needs: [test, integration, e2e]` so a failed required check prevents that workflow’s publish (spec FR-008/FR-009). Add a short comment in each `docker-build` job (or keep the T004 comment) that a revision is **deployable** only when Business CI and Review CI both passed and all three tags exist for that SHA (contracts/pipeline-images.md)

**Checkpoint**: `main` publishes the full trio under one SHA when both workflows are green. PRs still never push. ECR file still untouched

---

## Phase 6: User Story 4 — Prove the whole flow locally without a paid account (Priority: P2)

**Goal**: A developer can rehearse checks, builds, failed-check non-publish, and a successful three-image publish against a local registry, and the root README shows both pipeline badges plus the `GITHUB_TOKEN` / local build rules

**Independent Test**: Follow [quickstart.md](./quickstart.md) sections 1–5 with no cloud credentials. Local registry shows three repositories under one `IMAGE_TAG`. README lists both badges on `personal-bizFinder` and does not require ECR

### Implementation for User Story 4

- [ ] T012 [US4] In `Makefile`, add `.PHONY` targets `docker/registry-up`, `docker/registry-down`, and `docker/publish-local` (research R6, quickstart.md). `docker/registry-up` starts a disposable `registry:2` publishing host port `5000` (name it so `docker/registry-down` can stop/remove it). `docker/publish-local` depends on building all three images with `IMAGE_TAG`, then tags and pushes `$(IMAGE_REGISTRY)/business:$(IMAGE_TAG)`, `$(IMAGE_REGISTRY)/review:$(IMAGE_TAG)`, and `$(IMAGE_REGISTRY)/migrate:$(IMAGE_TAG)`. Do not log in to `ghcr.io` or call AWS. Document that publish-local is the successful default-branch stand-in and must be skipped when checks failed
- [ ] T013 [P] [US4] Update the CI/CD section of `README.md`: badges and links for Business CI and Review CI using repo `claudemirbezerra/personal-bizFinder` (replace any `personal-yelp` badge URL); table for PR path filters vs `main` publish of all three SHA tags; list `ghcr.io/<owner>/business|review|migrate:<sha>`; state auth is only `GITHUB_TOKEN` with `packages: write`; document `make docker/build-*`, `IMAGE_TAG`, `IMAGE_REGISTRY`, `make docker/registry-up`, `make docker/publish-local`, `make docker/registry-down`; note `.github/workflows/publish-ecr.yml` is legacy, manual-only, not part of the MVP gate (spec FR-012, research R7)
- [ ] T014 [US4] Run the unpaid proof in [quickstart.md](./quickstart.md) sections 1–5 (or record that they were run): existing Make checks, three local builds, skip publish after a failed check, then `docker/registry-up` + `docker/publish-local` with one `IMAGE_TAG`, confirm three tags on `localhost:5000`, then `docker/registry-down`. Do not push to GHCR or ECR

**Checkpoint**: Local rehearsal matches the contract without a paid account. README matches the workflows

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Align docs with the finished YAML and close the feature checklist

- [ ] T015 [P] Re-read `.github/workflows/business-ci.yml`, `.github/workflows/review-ci.yml`, and `.github/workflows/publish-ecr.yml` against [contracts/pipeline-images.md](./contracts/pipeline-images.md): PR paths, no path filter on `main`, three image ownership rules, ECR still dispatch-only
- [ ] T016 [P] Update `stories/09-cicd-github-actions.md` acceptance checkboxes or a short note only if they still contradict the living workflows (Spec Kit artifacts remain source of truth; do not rewrite the whole story)
- [ ] T017 Mark completed items in `specs/006-cicd-github-actions/checklists/requirements.md` notes if implement changed any assumption, and confirm no secrets were committed

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: Immediate
- **Foundational (Phase 2)**: After Setup — BLOCKS US1–US4
- **US1 (Phase 3)**: After Foundational — MVP
- **US2 (Phase 4)**: After US1 (same workflow files; migrate-path behavior builds on PR triggers)
- **US3 (Phase 5)**: After US1 (and practically after US2 so migrate ownership is settled) — adds `main` publish
- **US4 (Phase 6)**: Can start Makefile/README work after Foundational T003; full quickstart proof needs US1–US3 YAML done
- **Polish (Phase 7)**: After the stories you intend to ship

### User Story Dependencies

- **US1 (P1)**: No dependency on US2–US4
- **US2 (P1)**: Depends on US1 PR triggers existing on both workflows
- **US3 (P1)**: Depends on US1 job graph (`needs` + build steps); complements US2 migrate ownership
- **US4 (P2)**: README/Make can proceed early; quickstart T014 waits until US3 publish predicate exists in YAML

### Parallel Opportunities

- T001 ∥ T002
- T005 and T006 after T004 (different workflow files)
- T007 ∥ T008
- T009 ∥ T010 after US2 checkpoint
- T012 and T013 in parallel once T003 exists; T014 after both
- T015 ∥ T016

---

## Parallel Example: User Story 1

```bash
# After Foundational, two developers (or agents) can edit different workflow files:
Task: "T005 [US1] Update .github/workflows/business-ci.yml pull_request paths and push:false builds"
Task: "T006 [US1] Update .github/workflows/review-ci.yml pull_request paths and push:false builds"
```

## Parallel Example: User Story 3

```bash
Task: "T009 [US3] business-ci.yml main push + GHCR publish for business and migrate"
Task: "T010 [US3] review-ci.yml main push + GHCR publish for review"
```

## Parallel Example: User Story 4

```bash
Task: "T012 [US4] Makefile docker/registry-up, docker/registry-down, docker/publish-local"
Task: "T013 [US4] README.md CI/CD badges and local proof docs"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Phase 1 Setup
2. Phase 2 Foundational
3. Phase 3 US1 (PR checks + build without publish)
4. **STOP**: Validate US1 independent test
5. Demo: path-filtered PR safety net

### Incremental Delivery

1. Setup + Foundational → conventions ready
2. US1 → PR checks for each domain capability
3. US2 → migration-only PRs exercise both capabilities
4. US3 → `main` publishes the complete SHA trio to GHCR
5. US4 → local unpaid rehearsal + README
6. Polish → contract re-read and story note

### Parallel Team Strategy

1. One person: Setup + Foundational
2. After T004: Agent A on `business-ci.yml` (T005→T007→T009), Agent B on `review-ci.yml` (T006→T008→T010)
3. After publish jobs exist: Agent C on Makefile + README (T012–T014)

---

## Notes

- [P] = different files, no incomplete dependencies
- Do not expand ECR, add paid runners, or push to GHCR from the local quickstart
- Do not add golangci-lint in this feature
- Kong, Keycloak, frontend, and observability stay out of these workflows
- A commit is deployable only when both workflows passed and all three tags exist for that SHA (story 10 consumes that rule)
