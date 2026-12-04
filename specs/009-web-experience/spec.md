# Feature Specification: Web Experience

**Feature Branch**: `009-web-experience`

**Created**: 2026-12-04

**Status**: Draft

**Input**: User description: "Especificar a story `stories/11-frontend-react.md`. O plano e as tasks ficam neste laboratório, no mesmo fluxo das outras specs. O produto web em si fica no projeto já criado em https://github.com/claudemirbezerra/personal-bizFinder-front. A subida segue o cluster local gratuito do restante do lab. O comportamento das telas segue o catálogo e as reviews que o lab já expõe. O layout é responsivo e sem poluição visual."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Find a business (Priority: P1)

A visitor opens the product and searches by words, category, and place. The first view is the search. Results show the name, what the place is, where it is, and how it is rated. An empty match is a calm empty state, not a failure.

**Why this priority**: Finding a business is the reason the product exists. Sign-in and reviews have nothing to attach to until this works.

**Independent Test**: With the lab catalog already serving, open the product signed out, search with a word, a category, and a place that the catalog already knows, and confirm the list matches that search. Repeat with a search that matches nothing and confirm an empty state.

**Acceptance Scenarios**:

1. **Given** the visitor is signed out, **When** they open the product, **Then** they see the product name, one short line of what it does, and a search they can use without signing in.
2. **Given** a search with words, a category, a place, or any combination of those, **When** the visitor searches, **Then** the list shows only businesses that match, ordered the way the catalog already ranks them, with name, description, category, city, state, average rating, and review count.
3. **Given** more matches than one page, **When** the visitor asks for the next page, **Then** they see the next page and can return to the earlier one.
4. **Given** a search that matches nothing, **When** the results arrive, **Then** the visitor sees an empty state and can change the search. They do not see a failure.
5. **Given** the catalog is slow or unreachable, **When** the visitor searches, **Then** they see a loading state and then a plain-language failure with a way to try again.

---

### User Story 2 - Read a business and its reviews (Priority: P1)

A visitor opens one business from the results and reads its details and what other people wrote, newest first. They can do this without signing in.

**Why this priority**: The search is only useful if the visitor can open a place and read its reviews.

**Independent Test**: From a search result, open one business and confirm the details and the review list. Open a business that has no reviews and confirm an empty review list, not a failure.

**Acceptance Scenarios**:

1. **Given** a business from the search, **When** the visitor opens it, **Then** they see that business alone: name, description, category, city, state, average rating, and review count, plus its reviews.
2. **Given** the business has reviews, **When** the visitor reads them, **Then** the reviews are newest first and each review shows its rating and comment. Further reviews are available when the list is longer than one page.
3. **Given** the business has no reviews, **When** the visitor opens it, **Then** they see the business and an empty review state.
4. **Given** the business does not exist, **When** the visitor opens that address, **Then** they see a not-found state and a way back to search.
5. **Given** the visitor is signed out, **When** they only read, **Then** they are not asked to sign in.

---

### User Story 3 - Sign in or create an account (Priority: P1)

A visitor signs in or creates an account with the lab's existing identity service. The product does not ask for a password of its own. Afterward they return to the product and can tell they are signed in. They can sign out.

**Why this priority**: Writing a review depends on a signed-in person. Browsing does not.

**Independent Test**: From the product, create an account and land back signed in. Separately, sign in with a person who already exists, then sign out and confirm the product returns to the visitor state.

**Acceptance Scenarios**:

1. **Given** a visitor, **When** they choose to create an account, **Then** they finish account creation on the lab's identity service and return to the product signed in.
2. **Given** a person who already has an account, **When** they choose to sign in, **Then** they finish sign-in on the lab's identity service and return to the product signed in.
3. **Given** a signed-in person, **When** they look at the product, **Then** they can tell they are signed in and can sign out.
4. **Given** a visitor, **When** they search or open a business, **Then** they are not forced to sign in.
5. **Given** sign-in cannot be completed, **When** the visitor comes back, **Then** they stay signed out and see a plain-language explanation, not a broken page.

---

### User Story 4 - Leave one review (Priority: P1)

A signed-in person rates a business from 1 to 5 and may add a comment. A visitor who is not signed in is sent to sign in instead. A second review of the same business by the same person is refused in plain language. The new review appears on that business.

**Why this priority**: This is the only write the story asks for, and it is the end-to-end proof that identity and the catalog work together.

**Independent Test**: Sign in, open a business, submit a valid review, and see it on that business. Submit a second review for the same business and see a friendly refusal. Sign out and confirm the review cannot be submitted.

**Acceptance Scenarios**:

1. **Given** a signed-in person on a business they have not reviewed, **When** they submit a rating from 1 to 5 with or without a comment, **Then** the review is saved and appears on that business, and the business rating summary updates.
2. **Given** a visitor who is not signed in, **When** they try to review, **Then** the product asks them to sign in and does not submit the review.
3. **Given** a signed-in person who already reviewed that business, **When** they submit another review, **Then** the product tells them in plain language that they already reviewed it, and the first review stays.
4. **Given** a rating outside 1 to 5, or a missing rating, **When** they try to submit, **Then** the product explains what to fix and does not submit.
5. **Given** the session is no longer accepted, **When** they try to review, **Then** the product asks them to sign in again and does not pretend the review was saved.

---

### User Story 5 - Use it on a phone and on a wide screen (Priority: P2)

The same tasks work on a narrow phone and on a wide screen. Each view has one job. The first view is not a dashboard.

**Why this priority**: The product is unusable if the search, the business, or the review form only work at one width, or if the first view is crowded with secondary content.

**Independent Test**: At a phone width and at a desktop width, complete search, open a business, and open the review form. Confirm the main task needs no horizontal scrolling and the first view contains only the brand, one supporting line, and the search.

**Acceptance Scenarios**:

1. **Given** a phone-width window, **When** the visitor searches, opens a business, and reaches the review form, **Then** each step is readable and usable without horizontal scrolling.
2. **Given** a wide window, **When** they do the same steps, **Then** the layout stays one composition per view and does not stretch into a dashboard.
3. **Given** the first view, **When** the visitor looks at it, **Then** they see the product name, one short supporting line, and the search. They do not see stat strips, promo blocks, or a second competing task.
4. **Given** any primary view, **When** content is loading, missing, or failed, **Then** that state is visible in the same view and does not add a second layout.

---

### User Story 6 - Open the product on the local cluster (Priority: P2)

A developer installs the web product onto the lab's already running free local cluster and opens it from their machine. Search, business detail, sign-in, and a review work there. The catalog door the lab already publishes keeps working and is not replaced.

**Why this priority**: The lab's proof of deploy is the local cluster. This story is that proof for the web product. Daily editing on the developer machine is not a substitute for it.

**Independent Test**: With the lab already installed on the free local cluster, install only the web product, open its address, and complete search, sign-in, and one review. Confirm the catalog address the lab already publishes still answers a public read.

**Acceptance Scenarios**:

1. **Given** the lab is already running on the free local cluster, **When** the developer installs the web product, **Then** the product is reachable from their machine and the install does not create a second cluster, a paid account, or a copy of the catalog, identity, or database.
2. **Given** that install, **When** the developer searches, opens a business, signs in, and submits a review, **Then** those steps succeed against the catalog and identity the lab is already serving.
3. **Given** that install, **When** the developer requests a public read from the catalog address the lab already publishes, **Then** that read still succeeds.
4. **Given** the developer is editing on their own machine, **When** they run the product locally, **Then** search and sign-in still use the lab's catalog and identity. This path does not replace the cluster proof.

---

### Edge Cases

- The visitor submits a search with the fields empty: the product shows the catalog's first page, not an error.
- Category and place match exactly, as the catalog already does. A near miss shows the empty state, not a guessed match.
- Words match the catalog's current search rules. The product does not invent a second search.
- A page number or page size the catalog rejects is shown as a plain-language failure, not a raw payload.
- The faster search index is unavailable: the product still shows whatever list the catalog returns. It does not special-case the index.
- A business id that is not a real business shows the not-found state.
- Reviews for an unknown business show an empty list, which is what the catalog already returns.
- The review list is longer than one page: the visitor can move forward without losing the business they opened.
- A comment may be left blank. A rating may not.
- The person already reviewed that business: the refusal names that fact. It does not offer a second review, an edit, or a delete.
- The catalog refuses the review because the person sent too many requests: the product says to wait and try again.
- Identity is unreachable: sign-in fails in plain language and browsing still works.
- The session expires while the person is writing: the draft is not described as saved, and they are asked to sign in again.
- The cluster address is opened directly on a business or a review form: a signed-out visitor can read, and a write still requires sign-in.
- The web product is not installed: the catalog address keeps serving. This feature does not make the catalog depend on the web product.
- The machine cannot reach the cluster: the runbook states the address and the fact that the lab must already be up. A missing lab is not a successful install of the web product.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A visitor MUST be able to search businesses by words, category, and place, including any combination, without signing in.
- **FR-002**: Search results MUST show name, description, category, city, state, average rating, and review count, in the order the catalog already ranks them.
- **FR-003**: The visitor MUST be able to move through further pages when a search or a review list has more than one page.
- **FR-004**: An empty search match MUST be an empty state. A missing business MUST be a not-found state. A business with no reviews MUST be an empty review state. None of these are failures.
- **FR-005**: A visitor MUST be able to open one business and read its reviews, newest first, without signing in. Each review shows its rating and comment.
- **FR-006**: The product MUST let a person create an account or sign in through the lab's existing identity service, then return to the product signed in. The product MUST NOT collect or store a password itself.
- **FR-007**: A signed-in person MUST be able to see that they are signed in and MUST be able to sign out.
- **FR-008**: A signed-in person MUST be able to submit one review for a business with a rating from 1 to 5 and an optional comment, and then see that review on the business.
- **FR-009**: A visitor who is not signed in MUST NOT be able to submit a review. The product MUST ask them to sign in instead of submitting.
- **FR-010**: A second review of the same business by the same person MUST be refused with a plain-language message that they already reviewed it. The product MUST NOT offer editing or deleting a review.
- **FR-011**: A rating outside 1 to 5, or a missing rating, MUST be explained on the form and MUST NOT be submitted.
- **FR-012**: Loading, empty, not-found, and failure states MUST use plain language. A failure MUST offer a way to try again or go back to search. The product MUST NOT show a raw failure payload as the only explanation.
- **FR-013**: The first view MUST be one composition: the product name, one short supporting line, and the search. It MUST NOT be a dashboard and MUST NOT include a second task, a stat strip, or promo blocks.
- **FR-014**: Search, business detail, and the review form MUST be usable at phone width and at desktop width without horizontal scrolling for the main task.
- **FR-015**: The product MUST be installable on the lab's already running free local cluster as its own workload, reachable from the developer machine, without a paid account and without a second cluster.
- **FR-016**: That install MUST NOT replace, copy, or take over the catalog, identity, or database the lab already runs. A public read on the catalog address the lab already publishes MUST still succeed after the web product is installed.
- **FR-017**: On the cluster, sign-in MUST return the person to the web product. Browsing and a review MUST use the catalog and identity the lab is already serving.
- **FR-018**: The product MUST NOT add business creation, review editing, review deletion, roles, or a second identity service.
- **FR-019**: Specification, plan, and task list for this feature MUST stay in this lab. The web product itself MUST be delivered from the companion project named in Assumptions.

### Key Entities

- **Business**: A place the visitor can find and open. Shows name, description, category, city, state, average rating, and review count. The catalog remains the source of those facts.
- **Review**: One person's rating (1 to 5) and optional comment on one business. A person has at most one review per business. Reviews are read newest first.
- **Session**: The signed-in state of a person, issued by the lab's existing identity service. Browsing does not need one. Submitting a review does. The product does not keep a password.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A first-time visitor can search, open a business, and read its reviews in under 1 minute, without signing in.
- **SC-002**: A person who already has an account can sign in and return to the product in under 2 minutes. Creating an account and returning signed in also completes in under 2 minutes.
- **SC-003**: A signed-in person can submit a valid review and see it on that business in under 1 minute.
- **SC-004**: In a trial of 10 people who already reviewed a business, all 10 see a plain-language refusal on the second attempt, and none of the first reviews are replaced.
- **SC-005**: In a trial of 10 signed-out attempts to submit a review, all 10 are asked to sign in and none of the reviews are stored.
- **SC-006**: The same three tasks (search, open a business, reach the review form) are completable at a 390-pixel-wide window and at a 1280-pixel-wide window, with no horizontal scrolling for the main task.
- **SC-007**: On the lab's already running free local cluster, a developer installs only the web product and completes search, sign-in, and one review. The catalog address the lab already publishes still returns a public read. The proof creates zero paid resources.

## Assumptions

- Story 11 (`stories/11-frontend-react.md`) is the product source. This spec refines it for the companion project, the cluster install, and a calm layout. Where this spec and the story disagree on purpose, this spec wins.
- The written specification, the later plan, and the task list stay in this lab, in `specs/009-web-experience`, and follow the same Spec Kit flow as the other features. They are not copied into the companion project.
- The web product itself is built in the companion project that already exists at https://github.com/claudemirbezerra/personal-bizFinder-front. When implementation starts, that project is where the product code, its branch, and its pull request live. This lab does not become the home of the product code.
- Day-to-day editing may run on the developer machine against the lab's catalog and identity. Acceptance of the deploy story is the cluster proof, not the local editor.
- The cluster is the free local cluster from spec 008, already running the lab. This feature does not add a paid cloud, a second cluster, or a copy of the lab install inside the companion project.
- The catalog door already owns the main address on that cluster and sends every path there to the catalog. The web product therefore opens at its own address on the same cluster and calls the catalog at the address the lab already publishes. Taking over the main address, or folding the product into the lab's existing install, would put the existing public-read proofs at risk and is out of scope.
- The companion project installs only the web workload into the lab's existing space. It does not install the catalog, identity, the database, or the cache.
- Sign-in and account creation stay on the identity service the lab already ships for this product. For the cluster address, and for the day-to-day address, identity must allow the person to return to the web product. If that return is not allowed yet, the change stays in this lab. The screens stay in the companion project.
- Reads stay public. Writes go through the lab's public entry, which already identifies the person. The product does not invent a second way to say who the author is.
- Search uses the catalog's search: words, exact category, and exact city or state. An empty match is an empty list. Page size follows the catalog default unless the visitor moves to another page.
- A review is rating 1 to 5 plus an optional comment. One review per person per business. The catalog's refusal of a duplicate is shown as plain language. There is no edit and no delete in this feature.
- Sample people already in the lab (`ada@example.com` and `grace@example.com`) are enough for the sign-in proof. Creating a new account is also in scope because the identity service already allows it.
- The layout is one job per view, responsive, and quiet. It is not a design system, a component library, or a marketing site. Visual craft is decided at implementation time inside that boundary.
- Business creation, moderation, password reset, roles, and a native mobile app are out of scope.
