# Feature Specification: Versioned Image Pipeline

**Feature Branch**: `006-cicd-github-actions`

**Created**: 2026-11-19

**Status**: Draft

**Input**: User description: "Especificar a story 09 (CI/CD). Não subir nada que gere cobrança; se a prova do fluxo precisar de infraestrutura paga, validar com Docker (ou equivalente local). O review service e parte da esteira já existem e podem ser alterados."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Check a domain change before merge (Priority: P1)

A developer opens a proposed change that touches the business capability or the review capability. Before that change is accepted, the matching automated checks run and the result is visible. The change is not published as a deployable image.

**Why this priority**: This is the safety net that stops a broken service from landing, and it is the first slice of the pipeline the lab needs.

**Independent Test**: Open a proposed change that touches only one domain capability, confirm its unit, integration, and end-to-end checks run, and confirm no image is published whether they pass or fail.

**Acceptance Scenarios**:

1. **Given** a proposed change that touches the business capability and does not touch shared migrations, **When** the pipeline runs, **Then** the business unit, integration, and end-to-end checks run, the business image is built, and nothing is published.
2. **Given** a proposed change that touches the review capability and does not touch shared migrations, **When** the pipeline runs, **Then** the review unit, integration, and end-to-end checks run, the review image is built, and nothing is published.
3. **Given** a proposed change whose required check fails, **When** the pipeline finishes, **Then** the result is failed and no image for that change is published.
4. **Given** a proposed change that touches neither domain capability nor shared migrations, **When** the repository evaluates it, **Then** these domain pipelines do not need to run.

---

### User Story 2 - Catch a broken migration before merge (Priority: P1)

A developer changes only the shared database migrations. Both domain capabilities apply those migrations, so both are checked. A migration that cannot be applied fails the proposed change. The migration image is built and is not published.

**Why this priority**: Without this, a broken migration is invisible until a later deploy. The story calls that out as the reason this check exists.

**Independent Test**: Change only a shared migration so it cannot be applied, run the proposed-change checks, and confirm they fail and publish nothing. Repeat with a valid migration and confirm both capabilities' migration-backed checks pass and still publish nothing.

**Acceptance Scenarios**:

1. **Given** a proposed change that only alters shared migrations, **When** the pipeline runs, **Then** both capabilities run their integration and end-to-end checks against a disposable database that applies every shared migration.
2. **Given** that migration change cannot be applied, **When** the checks run, **Then** the pipeline fails and no image is published.
3. **Given** that migration change applies cleanly, **When** the checks pass, **Then** the business, review, and migration images are built and none of them are published.

---

### User Story 3 - Publish one complete revision from the default branch (Priority: P1)

A developer accepts a change onto the default branch. The pipeline runs the required checks with no "only if this folder changed" skip, then publishes the business image, the review image, and the migration image under the same commit identifier. A later deploy can point every component at that one identifier.

**Why this priority**: A partial set (for example a new business image without the matching review and migration images) breaks the next story, which upgrades the lab with a single revision.

**Independent Test**: Take a commit that changes only one capability, run the default-branch rules, and confirm all three images exist for that commit identifier only after every required check has passed.

**Acceptance Scenarios**:

1. **Given** a commit on the default branch whose required checks all pass, including a commit that does not touch every capability, **When** publication finishes, **Then** the business image, the review image, and the migration image are all available under that same commit identifier.
2. **Given** a commit on the default branch whose business or review checks fail, **When** the pipeline finishes, **Then** the pipeline is not successful and the image gated by the failed check is not published.
3. **Given** a commit that is not on the default branch, **When** images are built, **Then** they are not published.
4. **Given** the same default-branch commit is published again, **When** publication runs, **Then** the same three identifiers are produced again, with no extra registry and no extra credential.

---

### User Story 4 - Prove the whole flow locally without a paid account (Priority: P2)

A developer rehearses the flow on their own machine: disposable database, the same checks, image builds, and the rule that publication happens only for a successful default-branch-style run. Nothing in that rehearsal needs a paid cloud account, a paid cluster, or a paid registry.

**Why this priority**: The lab must be repeatable without a bill. Remote publication stays specified for a real default-branch update, using only the token the repository host already provides.

**Independent Test**: On a machine with local containers and no cloud credentials, run the migration-backed checks and build the three images. Rehearse a failing check and confirm publication does not happen. Rehearse a successful default-branch-style run and confirm all three images are tagged with the same identifier in a local registry (or equivalent local stand-in).

**Acceptance Scenarios**:

1. **Given** no paid cloud account and no paid registry credentials, **When** the developer follows the documented local proof, **Then** the migration-backed checks run on a disposable database and the business, review, and migration images build.
2. **Given** a rehearsed run whose checks fail, **When** the rehearsal finishes, **Then** no image is published to any registry.
3. **Given** a rehearsed run that stands in for a successful default-branch update, **When** the rehearsal finishes, **Then** all three images share one identifier and the rehearsal did not contact a paid registry.
4. **Given** the repository front page, **When** a developer reads it, **Then** they see the status of each domain pipeline, the rule that publication uses only the built-in repository token, and how to build the same three images locally.

---

### Edge Cases

- A proposed change touches both domain capabilities: both check suites run, both service images are built, and nothing is published.
- A proposed change touches one capability and shared migrations: that capability's full checks run, the other capability's migration-backed checks run, the affected images are built, and nothing is published.
- The disposable database does not start or a migration fails halfway: the pipeline fails and publishes nothing.
- Checks for one capability pass and checks for the other fail on the default branch: the pipeline is not successful. The failed capability's image is not published. A commit counts as deployable only when the pipeline is successful and all three images exist for that identifier.
- A default-branch commit changes only docs outside the two capabilities and the shared migrations: publication of the full image set still happens after the required checks pass, so the single revision identifier stays complete.
- Kong configuration, the identity realm, the frontend, and observability assets do not enter this pipeline and do not produce images here.
- The legacy paid-cloud publish path is not started by proposed changes or by default-branch updates, and it is not a required check.
- No cloud password, registry password, or token is stored in the repository. The pipeline uses only the token the host injects at runtime.
- Rehearsal and real publication must not log in to a paid registry. If a step would require a paid account, the local proof builds the image and stops there.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A proposed change that touches the business capability MUST run that capability's unit checks, migration-backed integration checks, and end-to-end checks, and MUST show a pass or fail result.
- **FR-002**: A proposed change that touches the review capability MUST run that capability's unit checks, migration-backed integration checks, and end-to-end checks, and MUST show a pass or fail result.
- **FR-003**: A proposed change that touches shared migrations MUST run the migration-backed integration and end-to-end checks of both domain capabilities, including when no service file changed.
- **FR-004**: Migration-backed checks MUST start a disposable database for that run, apply every shared migration, and MUST fail when a migration cannot be applied.
- **FR-005**: A proposed change MUST build the images for every capability pipeline it triggers, and MUST build the migration image when shared migrations change. A proposed change MUST NOT publish any image.
- **FR-006**: A successful update of the default branch MUST publish the business image, the review image, and the migration image under the same commit identifier, including capabilities that did not change in that commit.
- **FR-007**: Publication MUST NOT happen for a commit that is not on the default branch.
- **FR-008**: A failed required check MUST fail the pipeline and MUST prevent publication of the image that check gates. A default-branch commit is successful only when all three images for that commit identifier were published.
- **FR-009**: Image build and publication MUST wait until the required checks for that image have passed.
- **FR-010**: A developer MUST be able to rehearse the whole flow with local containers and no paid cloud account: disposable database, the same checks, builds of all three images, no publication when checks fail, and a local stand-in that shows all three images under one identifier when the default-branch rules succeed.
- **FR-011**: Real publication, when a default-branch commit is published on the repository host, MUST use only the token that host provides to the pipeline. The repository MUST NOT contain credentials.
- **FR-012**: The repository front page MUST show the status of the business pipeline and the review pipeline, MUST state the built-in-token rule, and MUST explain how to build the same three images locally.
- **FR-013**: The identity entry, the identity realm, the frontend, and observability MUST NOT be built or published by this pipeline.
- **FR-014**: The legacy paid-cloud publish path MUST stay out of this feature: it MUST NOT become a required check and MUST NOT gain triggers on proposed changes or on the default branch.
- **FR-015**: Proposed changes that touch neither domain capability nor shared migrations MUST NOT be required to run these pipelines.

### Key Entities

- **Domain image**: A built package of the business capability or the review capability, identified by the commit that produced it.
- **Migration image**: A built package of the shared database migrations, identified by the same commit as the domain images it belongs with.
- **Commit identifier**: The single revision label shared by the business, review, and migration images of one default-branch commit. The next deploy story uses this label for every component.
- **Proposed change**: A reviewable change that has not been accepted onto the default branch. It may build images and MUST NOT publish them.
- **Pipeline result**: Pass or fail for a run. Success on the default branch means all three images for that commit identifier were published.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Every proposed change that touches the business capability or the review capability finishes with a visible pass or fail of that capability's unit, integration, and end-to-end checks, and publishes zero images.
- **SC-002**: A proposed change that only breaks a shared migration fails the checks of both domain capabilities in that run and publishes zero images.
- **SC-003**: 100% of successful default-branch updates produce all three images (business, review, and migration) under that commit's identifier, including updates that change only one capability.
- **SC-004**: 100% of runs with a failing required check publish zero images for the check that failed, and that commit is not a successful pipeline result.
- **SC-005**: A developer with local containers and no paid cloud credentials can complete the local rehearsal (checks on a disposable database, three image builds, failed-check does not publish, successful default-branch stand-in yields three images with one identifier) without contacting a paid registry.
- **SC-006**: From the repository front page, a developer can see both domain pipeline statuses and can find the local build steps and the built-in-token rule in under one minute.

## Assumptions

- Story 09 (`stories/09-cicd-github-actions.md`) is the product source. This spec refines it where the living code and the cost constraint are more specific. Spec Kit artifacts supersede the story where they intentionally refine scope.
- Constitution principle V binds the remote target: the pipeline is GitHub Actions, and real publication goes to GHCR (`ghcr.io/<owner>/business`, `ghcr.io/<owner>/review`, `ghcr.io/<owner>/migrate`) tagged with the commit SHA, using `GITHUB_TOKEN` and package write permission. No AWS account and no ECR. Those names stay here so planning does not reopen a paid registry; the requirements above stay in outcome language.
- The business capability already exists with a health check, a container build, and unit, integration, and end-to-end checks. The review capability already exists with the same kind of build and checks. "Replicate when review exists" is therefore in scope now, not deferred. Existing workflow files, container builds, and docs may be changed to meet this spec.
- Today `.github/workflows/business-ci.yml` and `.github/workflows/review-ci.yml` run only on manual dispatch. The repository front page already describes pull-request checks and default-branch publication for business and migration, and that description does not match the files. This feature makes the files match the rules above and adds the review image to the published set. Separate workflow files or one coordinated workflow are both acceptable if the outcomes hold.
- End-to-end checks stay in the gate. Story 09 names unit and integration only; both capabilities already have end-to-end checks, the front page already promises them, and the constitution requires them when the service has HTTP end-to-end coverage. Dropping them would weaken the current bar.
- Optional lint from story 09 is out of scope. A failing test is the blocking quality gate. Module download reuse across runs is allowed and is not a success criterion.
- Kong, Keycloak, the frontend, and observability stay out of this pipeline. They keep their official or later images and config files.
- `.github/workflows/publish-ecr.yml` is the legacy paid-cloud path. This feature does not extend it, does not require it to pass, and does not add pull-request or default-branch triggers to it.
- Acceptance of this feature MUST NOT require a paid runner, a paid registry, ECR, or any billed cloud resource. The required proof is the local container rehearsal in FR-010. A live run on the repository host is in scope only when it stays inside the host's included free quota and uses the built-in token; it is not required to call the feature done if it would create a charge. The rehearsal must not push to GHCR or ECR.
- Default branch means `main`. "Proposed change" means a pull request. Path filters apply to pull requests only; pushes to `main` have no path filter, as story 09 requires so one SHA can deploy every image.
- Integration and end-to-end checks are the ones developers already run locally for each capability (disposable Postgres via containers, all migrations under `infra/migrate`). Planning may keep those commands.
- No new domain behavior is required. Health and the existing container builds are inputs. Adjusting a container build is allowed when the pipeline cannot produce the image otherwise.
