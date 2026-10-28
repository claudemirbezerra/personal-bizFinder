# Feature Specification: Review Service

**Feature Branch**: `001-review-service`

**Created**: 2026-10-28

**Status**: Draft

**Input**: User description: "Adicionar o review service conforme story 04"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Create a review for a business (Priority: P1)

An authenticated visitor who already knows which business they are evaluating submits a rating (and optionally a short comment). The system records that evaluation as theirs for that business and confirms it was accepted.

**Why this priority**: Creating reviews is the core product value of this feature and unblocks ranking and social proof later.

**Independent Test**: With a known business and a trusted author identity present, submit one valid review and confirm it is stored and returned when listing that business's reviews.

**Acceptance Scenarios**:

1. **Given** a business that exists and an author identity provided by the trusted edge, **When** the author submits a rating between 1 and 5 (comment optional), **Then** the system creates the review attributed to that author for that business and returns the created review.
2. **Given** the same author already has a review for that business, **When** they submit another review for the same business, **Then** the system rejects the request as a conflict and does not create a duplicate.
3. **Given** a create request without a trusted author identity (or with an invalid identity), **When** the request is submitted, **Then** the system rejects it as unauthorized and does not create a review.
4. **Given** a create request that also tries to name the author in the payload, **When** the request is submitted, **Then** the system uses only the trusted edge identity and never trusts a client-supplied author.

---

### User Story 2 - Browse reviews for a business (Priority: P2)

Anyone exploring a business can see its existing reviews, newest first, in pages, so they can judge quality before engaging.

**Why this priority**: Listing is required to demonstrate and consume created reviews; it is public and independent of write auth.

**Independent Test**: Seed or create several reviews for one business, request the list with pagination, and verify order and page boundaries.

**Acceptance Scenarios**:

1. **Given** a business with multiple reviews, **When** a visitor requests that business's reviews, **Then** they receive a paginated list ordered from newest to oldest.
2. **Given** a business with no reviews, **When** a visitor requests its reviews, **Then** they receive an empty list (not an error).
3. **Given** more reviews than one page, **When** the visitor requests successive pages (limit/offset), **Then** each page returns the expected subset without duplicates across pages.

---

### User Story 3 - Check service readiness (Priority: P3)

Operators and automation can verify the review capability is alive before routing traffic or running dependent checks.

**Why this priority**: Needed for local Compose, CI, and later gateway health routing, but does not deliver user-facing review value alone.

**Independent Test**: Call the readiness/health check and receive a successful healthy response when dependencies required for the check are available.

**Acceptance Scenarios**:

1. **Given** the review capability is running, **When** a health check is requested, **Then** the system responds successfully indicating it is up.

---

### User Story 4 - Look up a single review by id (Priority: P3)

A visitor or integrator who already has a review identifier can open that specific review.

**Why this priority**: Useful for deep links and debugging; optional relative to create + list for MVP value.

**Independent Test**: Create a review, request it by id, confirm the payload matches; request an unknown id and get not found.

**Acceptance Scenarios**:

1. **Given** an existing review id, **When** it is requested, **Then** the system returns that review.
2. **Given** an unknown review id, **When** it is requested, **Then** the system responds with not found.

### Edge Cases

- Rating outside 1–5 (including non-integers if submitted) is rejected with a clear validation error.
- Create for a business that does not exist is rejected (no orphan review).
- Missing or blank required rating is rejected.
- Extremely long comments are rejected or truncated per a documented limit (default: reject above a reasonable max length).
- Concurrent duplicate creates for the same author+business still yield at most one stored review; losers receive conflict.
- List for an unknown business returns empty list or not found consistently (default: empty list if the path only scopes by business id without verifying existence — see Assumptions).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST allow creating a review for a specific business with a rating and optional comment.
- **FR-002**: System MUST accept rating values only in the inclusive range 1–5.
- **FR-003**: System MUST attribute each created review solely to the author identity supplied by the trusted edge; clients MUST NOT set the author via the request payload.
- **FR-004**: System MUST reject create requests that lack a valid trusted author identity.
- **FR-005**: System MUST enforce at most one review per author per business and MUST signal conflict when a second create is attempted.
- **FR-006**: System MUST list reviews for a given business, newest first, with pagination (page size and offset).
- **FR-007**: System MUST expose a health/readiness indicator so operators can confirm the capability is up.
- **FR-008**: System MUST support retrieving a single review by its identifier.
- **FR-009**: System MUST NOT implement login, password storage, or credential/token validation inside the review capability; identity trust is delegated to the edge (delivered in a later story).
- **FR-010**: After a successful review create, the system MUST provide a defined place for a later ranking feature to react so that business aggregates can be refreshed (full ranking calculation is out of scope here).
- **FR-011**: Update and delete of reviews are out of scope for this feature.
- **FR-012**: The review capability MUST be independently runnable in the local lab environment using the existing shared data store, with automated verification covering validation failure, missing identity, unique conflict, and list behavior.

### Key Entities

- **Review**: An evaluation of one business by one author; includes rating (1–5), optional comment, creation time, and stable identifier.
- **Author identity**: Opaque user identifier injected by the trusted edge; not managed by this feature.
- **Business reference**: Identifier of an existing business that the review targets; this feature does not own business master data.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An authenticated lab user can submit a valid review for a business and see it appear in that business's review list within 30 seconds (manual or automated check).
- **SC-002**: 100% of attempts to create a second review for the same author and business are rejected as conflicts with no duplicate row retained.
- **SC-003**: 100% of create attempts without trusted author identity are rejected without persisting data.
- **SC-004**: Visitors can retrieve at least the first page of a business's reviews (up to the requested page size) ordered newest-first in a single request.
- **SC-005**: Operators can confirm the review capability is healthy with a single readiness check while it is running.
- **SC-006**: Before Done, automated verification covers validation failure, missing identity on create, unique conflict, and listing, with all of those checks passing.

## Assumptions

- Story 04 (`stories/04-review-service.md`) is the product source for this feature; Spec Kit artifacts supersede the story where they intentionally refine scope.
- Until the gateway/identity story lands, lab callers (manual checks and automated tests) supply the trusted author identity directly; edge token injection is out of scope.
- Author identifiers for this feature match the current shared user identities already present in the lab data store (seed users). Migrating author ids to the identity provider subject remains in the gateway/auth story, not this feature.
- Comment is optional; empty/omitted comment is allowed.
- Default page size is small (e.g. 20) with a documented maximum limit to prevent abuse.
- Listing by business id returns an empty page when there are no reviews, even if the business id is unknown (existence check against business master data is not required for list in this MVP).
- Create MUST fail if the business reference does not exist (referential integrity).
- Ranking algorithm and aggregate updates belong to the ranking story; only the reaction/extension place is required now.
- Frontend and API gateway routing are out of scope; documenting the consumer-facing contract for later gateway/frontend work is part of Done.
- Delivery follows the project constitution: same domain boundaries and quality bar as the existing business capability, without inventing a separate auth service.
