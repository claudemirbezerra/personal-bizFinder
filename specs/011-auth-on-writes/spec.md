# Feature Specification: Authenticate All Writes

**Feature Branch**: `011-auth-on-writes`

**Created**: 2026-12-18

**Status**: Draft

**Input**: User description: "Especificar a story `stories/13-auth-on-writes.md`: criar, atualizar ou apagar negócio ou review exige usuário autenticado no realm do produto; leituras permanecem públicas; validar o fluxo inteiro no laboratório local (Docker/Compose/minikube). Não levantar nada pago."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Create a business only when signed in (Priority: P1)

An operator who wants a new establishment in the catalog signs in to the product realm and submits the create through the public entry. The entry checks the sign-in and tells the catalog who the caller is. The catalog sees that person's subject identifier on the request, and the business is created exactly as it is today; no owner is stored with the business. A caller who is not signed in cannot create a business through the entry. A caller cannot make the catalog see a different person by forging an author header, and the business body has no field for naming an owner.

**Why this priority**: Story 08 already protects review create. Story 03 left business create open. Closing that hole is the main product outcome of story 13.

**Independent Test**: Sign in as a lab person, create a business through the public entry, and confirm the business is stored and the catalog saw that person's subject identifier on the request (observable in the catalog's request log). Repeat with no sign-in, with a bad sign-in, and with a forged author header on a valid sign-in.

**Acceptance Scenarios**:

1. **Given** Ada holds a current sign-in from the product realm, **When** she submits a valid business create through the public entry, **Then** the business is created and the catalog sees Ada's subject identifier as the caller on that request.
2. **Given** no sign-in, **When** a caller submits a business create through the public entry, **Then** the entry refuses the call as not signed in and no business is stored.
3. **Given** a sign-in that is expired, altered, or issued for another realm, **When** the caller submits a business create through the public entry, **Then** the entry refuses the call as not signed in and no business is stored.
4. **Given** Ada's current sign-in and a caller-supplied author that names Grace (in a header or in the body), **When** the business is submitted through the public entry, **Then** the catalog sees Ada's subject identifier as the caller, never Grace's.
5. **Given** a visitor who just registered and holds a current sign-in with no assigned role, **When** they submit a valid business create through the public entry, **Then** the business is created and the catalog sees their subject identifier as the caller on that request. The created business remains ownerless: no owner is stored or exposed in the business contract.

---

### User Story 2 - Keep every other write behind the same sign-in (Priority: P1)

Every HTTP call that changes a business or a review through the public entry requires a current product-realm sign-in. That includes review create (already proven in the gateway feature) and any update or delete of a business or review that exists today or is added later. The same refusal and trusted-author rules apply. Ranking recalculation that runs inside the review write, without leaving the review capability, does not require a second sign-in check at the entry.

**Why this priority**: The story's Definition of Done is that every mutating HTTP route for business and review is covered, not only business create.

**Independent Test**: Inventory every mutating business and review address exposed through the public entry. For each one, try without a sign-in (refused) and with a current lab sign-in (accepted under existing domain rules). Confirm review create still conflicts on a second review by the same person for the same business.

**Acceptance Scenarios**:

1. **Given** Ada holds a current sign-in, **When** she creates a review through the public entry for a business she has not reviewed, **Then** the review is stored under Ada's subject identifier, matching the gateway feature's behavior.
2. **Given** no sign-in, **When** a caller submits a review create through the public entry, **Then** the entry refuses the call as not signed in and no review is stored.
3. **Given** Ada already has a review for that business, **When** she submits another through the public entry with a current sign-in, **Then** the existing one-review rule answers with a conflict and no second review is stored.
4. **Given** an update or delete address for a business or a review exists on the public entry, **When** a caller uses it without a sign-in, **Then** the entry refuses the call as not signed in and nothing changes. **When** the same call carries a current sign-in, **Then** the existing domain rules for that address apply and the trusted author is Ada's subject when authorship is relevant.
5. **Given** a review create that triggers ranking recalculation inside the review capability, **When** that internal recalculation runs, **Then** it does not require a separate sign-in at the public entry and the stored aggregates stay consistent with the review write.

---

### User Story 3 - Browse without signing in (Priority: P1)

Anyone can search for businesses, open a business, list businesses, and read reviews through the same public entry, with no sign-in. Adding sign-in on writes must not break those public reads.

**Why this priority**: The constitution and story 13 keep reads public. Auth on writes is only useful if browsing still works without a token.

**Independent Test**: With no sign-in, search, list businesses, open one business, and list its reviews through the public entry. Confirm success.

**Acceptance Scenarios**:

1. **Given** businesses the catalog already exposes, **When** a visitor lists or searches them through the public entry with no sign-in, **Then** both reads succeed.
2. **Given** a business with reviews, **When** a visitor lists those reviews or opens one review through the public entry with no sign-in, **Then** both reads succeed.
3. **Given** a public read that also carries an expired or altered sign-in, **When** the visitor reads through the public entry, **Then** the read still succeeds.
4. **Given** a public read that also carries a caller-supplied author, **When** the entry forwards the read, **Then** the capability receives the read without that author.

---

### User Story 4 - Refuse writes that skip the public entry (Priority: P1)

A caller who reaches the catalog or review capability directly, without the public entry, cannot create, update, or delete by omitting the trusted author. Mutating calls require a present, valid subject identifier on the trusted author channel. Reads on those capabilities still succeed without that author.

**Why this priority**: Story 13 explicitly closes bypass of the edge. Defense at the capability keeps anonymous writes from succeeding even when the entry is skipped in a lab or misconfigured path.

**Independent Test**: Call each mutating business and review address directly on the capability with no trusted author (refused), with an invalid author (refused), and with a valid subject identifier (accepted under existing domain rules). Call the public reads without that author and confirm success.

**Acceptance Scenarios**:

1. **Given** a direct call to business create with no trusted author, **When** the request is submitted, **Then** the catalog refuses it as not signed in and stores nothing.
2. **Given** a direct call to business create with a trusted author that is not a universal identifier, **When** the request is submitted, **Then** the catalog refuses it as not signed in and stores nothing.
3. **Given** a direct call to business create with a valid subject identifier as trusted author, **When** the body is otherwise valid, **Then** the business is created as it is today. The body does not supply an author or owner, and no owner is stored.
4. **Given** a direct call to review create with no trusted author or an invalid author, **When** the request is submitted, **Then** the review capability refuses it as not signed in and stores nothing.
5. **Given** a direct call to review create with a valid subject identifier as trusted author, **When** the body is otherwise valid, **Then** the existing review rules apply (including conflict on a second review).
6. **Given** a direct read of businesses or reviews, **When** no trusted author is sent, **Then** the read succeeds.

---

### User Story 5 - Prove the path in the local lab without paid services (Priority: P2)

An operator can demonstrate every write protected, every listed read still public, forged authors discarded, and direct capability refusal, using only the local lab (Compose and/or the local cluster already in use). Documentation states which addresses are public and which require a sign-in, and that mutating capabilities expect the trusted author only on writes. The proof asks for no paid gateway, paid identity host, or cloud account.

**Why this priority**: Acceptance for this lab product is a repeatable local proof. Paid cloud is out of scope by constitution and by the operator's constraint for this feature.

**Independent Test**: From a running local lab, obtain a lab sign-in, create a business and a review through the entry, refuse anonymous writes, keep public reads working, forge an author and confirm it is discarded, and refuse a direct write without trusted author. Confirm the guide names no paid service.

**Acceptance Scenarios**:

1. **Given** the local lab is running, **When** an operator follows the proof guide, **Then** they complete signed-in business create, signed-in review create, anonymous write refusal at the entry, public reads without a sign-in, forged-author discard, and direct-write refusal without trusted author, in one session.
2. **Given** the operator documentation for this feature, **When** an operator looks up the write contract, **Then** it lists each business and review HTTP method and path as public or authenticated, and states that mutating capabilities expect the trusted author (realm subject) only on writes.
3. **Given** the proof guide, **When** an operator reads the required environment, **Then** every step uses the local lab (everyday Compose stack and/or the local cluster). The guide does not ask for a paid entry, a paid identity service, or a cloud account.
4. **Given** login and registration, **When** a visitor needs an account, **Then** those remain on the product realm and are not served as authenticated business or review routes on the public entry.

### Edge Cases

- If no update or delete address exists yet for business or review, this feature does not invent those product behaviors. It only requires that any mutating address that does exist, or is added while this feature is delivered, follows the same sign-in and trusted-author rules.
- Ranking recalculation that stays inside the review write transaction does not pass through the public entry and does not gain a separate token check.
- A public read with a bad sign-in still succeeds. A write with that same bad sign-in is refused at the entry.
- Health checks on each capability stay reachable without a sign-in and without a trusted author.
- There are no roles in this MVP: any current sign-in from the product realm may perform any authenticated write covered here.
- Caller-supplied trusted-author headers are removed on every catalog or review request the entry forwards, including public reads. Only the entry may stamp the trusted author after a successful sign-in check on a protected write.
- Sign-in, registration, and realm administration stay on the realm. The public entry does not host them and does not require the JWT write rule on realm paths.
- Quota, CORS, search matching, rating limits, and the one-review conflict stay as the gateway and domain features already define them, except where this feature newly requires sign-in on a write that was open.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Every HTTP address that creates, updates, or deletes a business or a review through the public entry requires a current sign-in issued by the product realm. A missing, expired, altered, or foreign-issuer sign-in is refused as not signed in, and no mutation is stored.
- **FR-002**: The inventory of mutating addresses includes at least business create and review create. Any update or delete address for business or review that exists when this feature is delivered is included. Addresses that only read (search, list, detail, review list, single review) and health checks are not in that inventory.
- **FR-003**: On every catalog or review request the public entry forwards, the entry removes a caller-supplied trusted author. On a protected write with a current sign-in, the entry sets the trusted author to that sign-in's subject before the capability sees the request.
- **FR-004**: Business create does not accept an owner or author from the request body, and this feature adds no owner to the stored business or to its JSON; business data and contract stay as they are today. The trusted author is required on the request and is the only caller identity the catalog uses (for example in its request log). Review create continues to take the author only from the trusted author, not from the body, and keeps storing it as the review author.
- **FR-005**: The catalog and review capabilities do not validate sign-ins. On mutating addresses they require a present trusted author that is a universal identifier (realm subject). Absent or invalid trusted author → refused as not signed in, nothing stored. Read addresses on those capabilities do not require the trusted author.
- **FR-006**: Public reads through the public entry succeed with no sign-in: business list, business search, business detail, review list, and single review, as already exposed.
- **FR-007**: There are no roles for this feature: any current sign-in from the product realm authorizes any authenticated write covered here.
- **FR-008**: Login and registration remain on the product realm. They are not mutating business or review routes on the public entry and are not covered by this feature's write sign-in rule on those realm paths.
- **FR-009**: Internal ranking recalculation that runs as part of a review write inside the review capability does not require a separate sign-in check at the public entry.
- **FR-010**: Operator documentation lists each business and review method and path as public or authenticated, and states that mutating capabilities expect the trusted author (realm subject UUID) only on writes.
- **FR-011**: An operator can prove FR-001 through FR-006 in the local lab using the everyday local stack and/or the local Kubernetes lab already available. The proof does not require a paid gateway, a paid identity host, a paid limiter, or a cloud account.
- **FR-012**: Domain behaviors already delivered stay in force on successful authenticated writes: review rating limits, one review per author per business with conflict on a second create, and ranking side effects of a stored review.

### Key Entities

- **Sign-in**: A current access credential from the product realm. It carries the issuer, the subject identifier, and an expiry.
- **Trusted author**: The subject identifier the public entry stamps after a successful sign-in check, and that mutating capabilities require. Callers cannot set it themselves through the entry.
- **Mutating address**: An HTTP method and path that creates, updates, or deletes a business or a review.
- **Public entry**: The single visitor door that checks sign-in on mutating addresses, strips caller-supplied authors, and stamps the trusted author.
- **Product realm**: Where accounts and sign-ins live. Unchanged by this feature except as already used for sign-in proofs.
- **Business**: An establishment in the catalog. Create (and any update/delete that exists) becomes authenticated. The business record is unchanged: it has no owner, and the caller identity comes only from the trusted author on the request.
- **Review**: An evaluation of one business by one author. Create (and any update/delete that exists) remains or becomes authenticated; author identity comes from the trusted author.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In a sample of at least 20 business creates through the public entry with a current lab sign-in, 100% are stored with the catalog seeing that sign-in's subject as the caller. A checker can complete one such create in under 2 minutes from a running lab.
- **SC-002**: In a sample of at least 20 business creates that lack a sign-in, use an expired sign-in, or use an altered sign-in, 100% are refused as not signed in and 0 businesses are stored.
- **SC-003**: In a sample of at least 20 business creates that send a current sign-in and a different caller-supplied author, 100% reach the catalog with the sign-in subject as the caller and 0 reach it with the caller-supplied author.
- **SC-004**: In a sample of at least 20 review creates through the public entry without a sign-in, 100% are refused as not signed in. With a current sign-in, review create and conflict behavior match the gateway feature.
- **SC-005**: In a sample of at least 20 public business and review reads through the entry with no sign-in, 100% succeed.
- **SC-006**: In a sample of at least 20 direct mutating calls to each capability without a trusted author, 100% are refused as not signed in and 0 mutations are stored.
- **SC-007**: For every mutating business or review address present at delivery, anonymous calls through the public entry are refused as not signed in in 100% of at least 10 trials per address.
- **SC-008**: An operator following the local guide finishes signed-in business create, signed-in review create, anonymous write refusal, public reads, forged-author discard, and direct-write refusal in one lab session, without a paid service and without a cloud account.
- **SC-009**: Operator documentation lists every inventoried mutating and public business/review address with its public-or-authenticated rule, and a checker can map each address in under 5 minutes.

## Assumptions

- Story 13 (`stories/13-auth-on-writes.md`) is the backlog source. This spec governs Spec Kit delivery for that story. It builds on the public entry, product realm, and trusted-author contract from the gateway feature (`specs/005-api-gateway`, story 08) and on the catalog and review capabilities from stories 03 and 04.
- The lab constitution already fixes the boundaries: public reads, authenticated writes at the edge, capabilities that do not parse sign-ins and require the trusted author on mutations, and the local lab as the acceptance environment. Client libraries, declarative route files, middleware package names, and container tags belong to planning.
- Today the mutating HTTP surface is business create and review create. Update and delete for business or review are not required product features of this story; if they exist at delivery they inherit FR-001 through FR-005. Planning invents neither new update/delete product behavior nor new paid infrastructure.
- The trusted author is the realm subject UUID already used for review authorship after the identity move. Businesses do not gain an owner: `specs/005-api-gateway/data-model.md` fixes the business record as unchanged, and story 13 asks only that the catalog require and see the caller identity on writes. Persisting business ownership would be a separate, later feature.
- Lab proofs reuse the existing realm fixtures (`ada@example.com`, `grace@example.com`, lab password) and the issuer already documented for the gateway feature. Obtaining a sign-in for checks uses the realm token endpoint, not the public entry.
- “Local lab” means the project's everyday Compose stack and, when the operator chooses, the local Kubernetes lab (minikube) already used for cluster stories. Neither path is a paid cloud account. Acceptance does not depend on EKS, a managed identity host, or a commercial gateway tier.
- Quota, CORS, and origin rules from the gateway feature remain as already specified. This feature does not change quota numbers.
- Ranking side effects stay inside the review write as already specified by the ranking feature; this feature only clarifies they are not a separate edge check.
- Delivery follows the constitution: local lab first, no cloud account as a condition of acceptance, and stories/`specs` alignment when implementation would otherwise diverge.
