# Feature Specification: Public API Entry and Sign-In

**Feature Branch**: `005-api-gateway`

**Created**: 2026-11-16

**Status**: Draft

**Input**: User description: "Especificar a story `stories/08-api-gateway.md`: um único ponto de entrada para as APIs de negócio e review, com login no realm local, limite de taxa e autoria da review igual ao sujeito do access token. Validar o fluxo inteiro no laboratório local. Se alguma parte exigisse um componente pago, usar o laboratório local no lugar."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Create a review through one public entry (Priority: P1)

A visitor who wants to evaluate a business signs in to the product realm and sends that sign-in, with the review, to one public entry. The entry checks the sign-in and tells the review capability who the visitor is. The review is stored under that person. A caller who is not signed in cannot create a review through the entry. A caller cannot take credit for someone else's review by naming another person on the request.

**Why this priority**: This is the visitor outcome of story 08. Search and reviews already exist; this feature is the door, the sign-in, and the trusted author.

**Independent Test**: Sign in as a lab person, create a review through the public entry, and confirm the stored author is that person's subject identifier. Repeat with no sign-in, with a bad sign-in, and with a second author name attached to a valid sign-in.

**Acceptance Scenarios**:

1. **Given** a business exists and Ada holds a current sign-in from the product realm, **When** she submits a valid review for that business through the public entry, **Then** the review is created and the author stored and shown on the review is Ada's subject identifier.
2. **Given** no sign-in, **When** a caller submits a review through the public entry, **Then** the entry refuses the call as not signed in and no review is stored.
3. **Given** a sign-in that is expired, altered, or issued for another realm, **When** the caller submits a review through the public entry, **Then** the entry refuses the call as not signed in and no review is stored.
4. **Given** Ada's current sign-in and a caller-supplied author that names Grace, **When** the review is submitted through the public entry, **Then** the stored author is Ada's subject identifier. The same result holds when the other author is placed in the review body.
5. **Given** Ada already has a review for that business, **When** she submits another through the public entry, **Then** the existing one-review rule answers with a conflict and no second review is stored.
6. **Given** Ada already reviewed a business, **When** Grace submits a valid review for the same business with her own current sign-in, **Then** Grace's review is stored under Grace's subject identifier.
7. **Given** a review create the entry has refused, **When** the review list for that business is read, **Then** the refused attempt does not appear.
8. **Given** a visitor who just registered and holds a current sign-in with no assigned role, **When** they submit a valid review through the public entry, **Then** the review is created under their subject identifier.
9. **Given** a sign-in requested for this product, **When** a checker reads it, **Then** its issuer is `http://localhost:8080/realms/bizfinder` and its audience includes `bizfinder-api`.
10. **Given** a current sign-in, **When** the caller submits a review whose rating is outside 1–5, **Then** the review rules already in place reject it and no review is stored.

---

### User Story 2 - Browse without signing in (Priority: P1)

Anyone can search for businesses, open a business, and read reviews through the same public entry, with no sign-in.

**Why this priority**: Story 08 keeps reads public. The entry is only useful if search and review reads work there before a visitor signs in.

**Independent Test**: With no sign-in, search, list businesses, open one business, list its reviews, and open one review, all through the public entry. Confirm a review address is answered by the review capability.

**Acceptance Scenarios**:

1. **Given** businesses the search can already find, **When** a visitor searches through the public entry with no sign-in, **Then** the answer matches the search the catalog already provides for those criteria.
2. **Given** the business list and an existing business, **When** a visitor requests them through the public entry with no sign-in, **Then** both reads succeed.
3. **Given** a business with reviews and a known review, **When** a visitor lists that business's reviews or opens that review through the public entry with no sign-in, **Then** both reads succeed.
4. **Given** a public read that also carries a caller-supplied author, **When** the entry forwards the read, **Then** the capability receives the read without that author, and the public result stays the result the capability already returns for that read.
5. **Given** a public read that also carries an expired or altered sign-in, **When** the visitor reads through the public entry, **Then** the read still succeeds.
6. **Given** a request whose address is a review list or a review create under a business, **When** it arrives at the public entry, **Then** the review capability handles it. The business capability does not answer that address.

---

### User Story 3 - Stop one caller from flooding the entry (Priority: P1)

The public entry counts calls and refuses the excess, so one caller cannot keep the catalog and the reviews busy. A caller who presents no sign-in shares a quota with their network address. A caller who presents a sign-in has a quota for that sign-in alone. A refusal tells the caller when another try is allowed.

**Why this priority**: The story promises the entry protects the services from overload, beside the sign-in promise. Browsing remains useful while the quota is in place.

**Independent Test**: From one network address, exceed the anonymous quota and confirm the next call is refused with a retry hint, while a second address still succeeds. Exhaust one sign-in and confirm a second sign-in still has its own quota.

**Acceptance Scenarios**:

1. **Given** an anonymous caller who has made fewer than 30 calls in the current 60-second window from one network address, **When** they call the public entry, **Then** the call is handled under the rules for that route.
2. **Given** an anonymous caller who has already made 30 calls in the current 60-second window from one network address, **When** they call again from that address, **Then** the entry refuses the call as too many requests and tells the caller when a retry is allowed. The catalog and the review capability do not answer that extra call.
3. **Given** one network address is over the anonymous quota, **When** a caller from a different network address makes a call that is still inside the anonymous quota, **Then** the entry handles that call.
4. **Given** a caller presents a non-empty sign-in, **When** the entry counts the call, **Then** the call consumes that sign-in's quota and does not consume the anonymous address quota.
5. **Given** one sign-in has already been used for 120 calls in the current 60-second window, **When** that same sign-in is used again, **Then** the entry refuses the call as too many requests and tells the caller when a retry is allowed.
6. **Given** one sign-in is over its quota, **When** a different sign-in is used and that second sign-in is still inside 120 calls, **Then** the entry handles the call. Each sign-in has its own quota, including two sign-ins that belong to the same person.
7. **Given** a caller was refused for quota and the 60-second window has ended, **When** they call again within the new quota, **Then** the entry handles the call.
8. **Given** a public read carries a non-empty sign-in, **When** the entry counts it, **Then** it consumes that sign-in's quota. A call with no sign-in consumes the address quota.

---

### User Story 4 - Passwords leave the application database (Priority: P1)

A person's password and login live in the product realm. A review remembers the person by the same subject identifier the realm puts on the sign-in. The application database keeps businesses and reviews, and it no longer keeps login accounts or password hashes. The two lab people used for checks already exist in the realm.

**Why this priority**: The author header is only trustworthy if the stored author is the realm subject. Leaving passwords in the application database would keep a second login system beside the realm.

**Independent Test**: Create a review through the public entry and compare its author to the sign-in subject. Inspect the application database for a local account table and for password hashes. Sign in as both lab people without inserting them into the application database.

**Acceptance Scenarios**:

1. **Given** a review created through the public entry, **When** it is read back, **Then** the author is the sign-in subject, a universal identifier, and it matches the subject of the sign-in used to create it.
2. **Given** the identity move has been applied, **When** an operator inspects the application database, **Then** login accounts and password hashes are absent. Businesses remain. A review still belongs to one author and one business, and a second review for that same pair is still a conflict.
3. **Given** a fresh lab, **When** an operator signs in as `ada@example.com` or `grace@example.com` with the lab password, **Then** the realm accepts the sign-in. Those people were not inserted as accounts in the application database.
4. **Given** reviews that pointed at numeric local accounts, **When** the identity move is applied, **Then** those reviews are removed. They are not given an invented subject. Businesses stay.
5. **Given** the previous demo review that depended on a local account, **When** the lab is moved, **Then** that demo review is gone. A review for that business appears again only after a realm sign-in creates it.
6. **Given** a caller reaches the review capability directly and presents a numeric author, **When** they try to create a review, **Then** the capability refuses the author as invalid and stores nothing. **Given** the same direct call presents the realm subject identifier, **When** the review is valid, **Then** the capability stores it under that subject.

---

### User Story 5 - Sign in from the browser and prove the path in the local lab (Priority: P2)

A later web app can send a visitor to the realm to register or sign in, then call the public entry from the local web origin. An operator can restart the realm without changing who issued existing sign-ins or which key the entry trusts. The realm definition ships with the project. The whole path is proven in the local lab, with no paid account.

**Why this priority**: Story 08 is done when the frontend contract exists and an operator can show the path. The web screens themselves stay a later story. This slice is still required before that frontend work.

**Independent Test**: From the local lab, complete browser-style sign-in settings, obtain a lab token, create a review, search without a token, exceed a quota, restart the realm, and repeat with the same unexpired sign-in. Confirm the guide asks for no paid service.

**Acceptance Scenarios**:

1. **Given** the local lab realm, **When** a visitor starts sign-in in a browser, **Then** the realm uses a browser redirect with a one-time proof, and a new visitor can register an account in that realm.
2. **Given** the documented local web origin, **When** a browser on that origin calls the public entry and the realm, **Then** both allow the call. **Given** a browser on an origin that was not configured, **When** it calls them, **Then** the call is not offered that permission.
3. **Given** a sign-in issued by this lab, **When** its issuer is read, **Then** the issuer is `http://localhost:8080/realms/bizfinder`, and the public entry trusts that issuer.
4. **Given** a current sign-in issued before a restart of the realm, **When** the realm has restarted and the visitor creates a review with that sign-in, **Then** the entry accepts it. A sign-in issued after the restart names the same issuer.
5. **Given** the project, **When** an operator looks up the realm, **Then** the realm definition is in the project and a fresh lab imports it. The realm admin username and password are supplied by the environment and are absent from the project.
6. **Given** the operator guide, **When** an operator runs sign-in, a protected review create, a public search, and an over-quota refusal, **Then** every step uses the local lab. The guide does not ask for a paid entry, a paid identity service, a paid limiter, or a cloud account.
7. **Given** the public entry is running, **When** an operator looks for its administration interface on the workstation, **Then** that interface is not published on the workstation. Administration stays inside the lab network.
8. **Given** a caller uses the public entry, **When** they request sign-in, registration, or realm administration, **Then** the entry does not serve those. The browser talks to the realm for them.
9. **Given** the operator documentation, **When** an operator looks up how to prove this feature, **Then** it states the issuer, the lab people and lab password, both quotas and the 60-second window, which routes require a sign-in, the default web origin, how a caller-supplied author is replaced, and that sign-in for business writes is the later story.

### Edge Cases

- Creating, updating, or deleting a business, and any later review update or delete, stay on the rules they have today. Requiring a sign-in for every write, and refusing a write that skips the public entry, is the later write-authentication story. This feature still removes a caller-supplied author on every catalog or review request it forwards, including those writes.
- A public read with a bad sign-in still succeeds. A review create with that same bad sign-in is refused.
- The entry accepts a current sign-in from this realm after checking the signature and the expiry. It does not add a paid check that would also refuse a sign-in for its audience. Sign-ins minted for the product are still requested for the API audience, so the later web app can ask for that audience.
- Two sign-ins for one person have two quotas. A quota shared by the person, and a sliding window, stay outside this feature.
- Health, metrics, and the capability documentation stay on each capability. This feature does not publish them on the public entry.
- The web screens, cluster deploy, and dashboards stay in their own stories. This feature prepares the entry, the realm, and the author contract those stories already expect.
- Search matching, ranking, the search cache, review rating limits, and the one-review conflict stay as they are today.
- The quota counter is the one the everyday local lab already runs. Acceptance is judged while that counter is available. A fallback for a stopped counter is outside this feature.
- Replacing the realm signing key is an operator action. Tokens signed with the new key succeed after the entry is updated to trust that key. This feature does not rotate keys on its own.
- A review create whose subject is not a universal identifier is refused, and nothing is stored. Subjects issued by this realm are universal identifiers.
- Two creates from the same subject for the same business, sent together, still leave one stored review. The loser receives the existing conflict result.
- Only the public entry may stamp the author on a request it forwards. The catalog and review capabilities do not inspect the sign-in.
- The anonymous quota and the sign-in quota are fixed windows of 60 seconds. When a window ends, the count for that bucket starts again.
- Calls to the realm, including obtaining a token for a lab check, do not pass through the public entry and do not consume these quotas.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Visitors reach business search, the business list, a business detail, a business's reviews, a single review, and review create through one public entry.
- **FR-002**: The public addresses are `GET /api/businesses`, `GET /api/businesses/search`, `GET /api/businesses/{id}`, `GET /api/businesses/{id}/reviews`, `GET /api/reviews/{id}`, and `POST /api/businesses/{id}/reviews`. The entry removes the `/api` prefix before the capability sees the path. A review list or review create under a business is delivered to the review capability.
- **FR-003**: A review create through the public entry requires a current sign-in issued by the product realm for the issuer `http://localhost:8080/realms/bizfinder`. A missing sign-in, an expired sign-in, an altered sign-in, and a sign-in from another issuer are refused as not signed in, and no review is stored.
- **FR-004**: On every catalog or review request the entry forwards, the entry removes a caller-supplied author. On a review create with a current sign-in, the entry sets the author to that sign-in's subject before the review capability sees the request. The review capability takes the author from that trusted author and ignores an author placed in the body.
- **FR-005**: The stored and displayed author of a review is the sign-in subject. That subject is a universal identifier. A numeric local account id is not a valid author.
- **FR-006**: The application database keeps the one-review rule per author and business, using the subject identifier. Login accounts and password hashes are absent from the application database.
- **FR-007**: The identity move removes reviews that pointed at numeric local accounts and leaves businesses in place. The lab seed no longer inserts login accounts or a review that depends on a login account.
- **FR-008**: The realm includes `ada@example.com` and `grace@example.com`, both with the lab password `password`. A checker can obtain a sign-in for either person from the realm's token endpoint, without sending that request through the public entry.
- **FR-009**: Browser sign-in uses an authorization-code redirect with a one-time proof. A visitor can register in the realm. The entry checks the sign-in's signature with the realm public key and checks that the sign-in is unexpired. There are no roles: any current sign-in from this realm may create a review.
- **FR-010**: Sign-ins requested for the product name the API audience `bizfinder-api`. The entry's acceptance rule remains the issuer, the signature, and the expiry.
- **FR-011**: The reads in FR-002 succeed with no sign-in.
- **FR-012**: Every request to the public addresses in FR-002 consumes one quota. A request with a non-empty sign-in consumes a quota of 120 requests per 60-second window for that sign-in. A request with no sign-in consumes a quota of 30 requests per 60-second window for the caller network address. A signed-in request does not also consume the address quota. Each sign-in has its own quota. Each network address has its own anonymous quota.
- **FR-013**: A request over its quota is refused as too many requests, includes a hint of when the caller may retry, and is not answered by the catalog or the review capability. After that window ends, a call inside the new quota is handled normally.
- **FR-014**: The configured browser origin may call the public entry and the realm. The default local origin is `http://localhost:5173`. An origin that was not configured does not receive that permission. The entry does not serve sign-in, registration, or realm administration.
- **FR-015**: The realm definition is part of the project and is imported when the lab starts. The realm admin username and password come from the environment and are absent from the project. Realm data and the signing key survive a restart, so the issuer stays `http://localhost:8080/realms/bizfinder` and a sign-in that was unexpired before the restart remains acceptable. After an operator replaces the signing key, the entry accepts tokens signed with the key it has been given to trust.
- **FR-016**: The entry's administration interface stays inside the lab network and is not published on the workstation. The visitor-facing entry is published for the local lab.
- **FR-017**: The catalog and review capabilities do not issue sign-ins, do not store passwords, and do not validate sign-ins. This product has no separate authentication application. Only the realm issues sign-ins, and only the public entry stamps the trusted author on requests it forwards.
- **FR-018**: An operator can prove this feature in the local lab: realm sign-in, review create through the entry, a public search, a caller-supplied author discarded, and an over-quota refusal. The proof uses the lab's existing counter store. It does not require a paid entry, a paid identity service, a paid limiter, or a cloud account.
- **FR-019**: Operator documentation states the issuer, the lab people and lab password, both quotas and the 60-second window, which of these routes require a sign-in, the default web origin, how a caller-supplied author is replaced, and how to run the proof in the local lab. It also points to the later story for sign-in on business writes and for writes that skip the entry.
- **FR-020**: Search results, business reads, review validation, ranking, and the one-review conflict keep their current behavior, aside from the author identifier defined here.

### Key Entities

- **Sign-in**: A current access token from the product realm. It carries the issuer, the subject identifier, and an expiry. The realm keeps the password behind it.
- **Author identity**: The subject identifier stored on a review and returned when that review is read. One author and one business still admit one review.
- **Public entry**: The single visitor door for the catalog and review addresses in this feature. It applies origin permission, quotas, sign-in checks on review create, and the trusted author.
- **Product realm**: Where accounts, passwords, registration, and browser sign-in live. It is imported from the project and is separate from the application database.
- **Quota bucket**: The count for one network address, or the count for one sign-in, over a fixed 60-second window.
- **Business**: An establishment in the catalog. This feature does not change business records. It does change which door a visitor uses to read them.
- **Review**: An evaluation of one business by one author. The author is the realm subject. Rating limits and the conflict on a second review stay as they are.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In a sample of at least 20 review creates through the public entry with a current lab sign-in, 100% store and display an author equal to that sign-in's subject. A checker can complete one such create in under 2 minutes from a running lab.
- **SC-002**: In a sample of at least 20 review creates that lack a sign-in, use an expired sign-in, or use an altered sign-in, 100% are refused as not signed in and 0 reviews are stored.
- **SC-003**: In a sample of at least 20 review creates that send a current sign-in and a different caller-supplied author, 100% store the sign-in subject and 0 store the caller-supplied author.
- **SC-004**: In a sample of at least 20 business searches through the public entry with no sign-in, 100% succeed and match the search answer the catalog already returns for the same criteria.
- **SC-005**: In a sample of at least 20 public business reads and review reads through the entry with no sign-in, 100% succeed.
- **SC-006**: In at least 10 trials, the 31st anonymous call from one network address inside one 60-second window is refused with a retry hint, and a call from a second network address in that same window is handled.
- **SC-007**: In at least 10 trials, the 121st call with one sign-in inside one 60-second window is refused with a retry hint, and a call with a second sign-in in that same window is handled while that second sign-in is inside its own quota.
- **SC-008**: After the identity move, an inspection of the application database finds no login-account table and no password hash.
- **SC-009**: An operator following the local guide finishes sign-in, a protected review create, a public search, and an over-quota refusal in one lab session, without a paid service and without a cloud account.
- **SC-010**: Across 5 restarts of the realm, an unexpired sign-in from before each restart is still accepted, and a sign-in issued after the restart still names `http://localhost:8080/realms/bizfinder`.
- **SC-011**: A call from `http://localhost:5173` receives browser permission from both the public entry and the realm. A call from an origin that was not configured does not.

## Assumptions

- Story 08 (`stories/08-api-gateway.md`) is the backlog source. This spec governs Spec Kit delivery for that story. Stories 03 and 04 provide the catalog and review capabilities. Story 02 provides the application database this feature changes. Story 01 provides the local lab, including the counter store the quotas use. Story 07's search cache and story 05's ranking stay in front of the visitor only as they already behave.
- The lab constitution already fixes the boundaries this feature must keep: one public entry at the edge, the realm as the only issuer of sign-ins, no separate authentication application, public reads, a trusted author stamped by the entry, and the local lab as the place to run the path. The constitution names that entry as Kong Gateway OSS and that realm as Keycloak. Client libraries, declarative route files, and container image tags belong to planning.
- The signed-in proof uses the realm public key and checks expiry. The story rejects a paid entry feature that would also enforce audience by itself, so FR-010 keeps audience as a property of the tokens the product requests. Planning uses the local OSS entry and the local realm. It does not add a paid gateway, a paid identity host, or a paid advanced limiter.
- The issuer host and port are part of the lab contract because the browser and the entry must trust the same issuer. The realm is `bizfinder`. The browser client is the public client `web`. The API audience name is `bizfinder-api`. The one-time proof on browser sign-in is PKCE S256. Those names are fixed so the later web story can call them.
- Lab checks obtain a token from the realm token endpoint, as story 08 requires. The two lab people and the password `password` are local fixtures in the realm definition. They are distinct from the realm admin username and password, which stay in the environment and out of the project.
- Quotas were not given as numbers in story 08. This spec fixes a lab default so the refusal is testable: 30 calls per 60 seconds per network address when no sign-in is presented, and 120 calls per 60 seconds per sign-in when a sign-in is presented. The window is fixed, matching the backlog's fixed-window rule. A retry hint is the refusal's wait signal. Two sign-ins for one person stay two buckets, because a per-person bucket is the paid or custom limiter the story leaves out.
- The counter behind those quotas is the cache store the everyday local lab already starts. Acceptance runs while it is up. This feature does not add another store and does not define the behavior when that store is stopped.
- The default browser origin is the local web app origin story 11 already points at, `http://localhost:5173`. Another origin is allowed only when an operator configures it for both the entry and the realm.
- Reviews that cited a numeric account cannot be matched to realm subjects, because those subjects do not exist until the realm issues them. Removing those reviews is the migration rule. The previous seed review for Ada on one demo business is among them. Business seed data stays. A reversible migration can restore the previous table shape; it cannot recreate those old authors as realm subjects.
- The subject identifier is the UUID in the sign-in subject. The review capability today treats the author as a positive integer. Meeting FR-005 means that UUID is the valid author, on the public entry and on a direct call. A numeric author is refused and stores nothing.
- Story 13 (`stories/13-auth-on-writes.md`) is the follow-on. It requires a sign-in for every write, including business create, and it refuses writes that reach a capability while skipping the entry. Story 08's acceptance proves the review create. This spec stops at that proof, at author stamping on every forwarded catalog and review request, and at the identity move. Story 03 still treats business create as open until story 13.
- The web application, cluster hosting, and dashboards stay in stories 11, 10, and 12. This feature's operator note is the documentation in FR-019, not a dashboard.
- Delivery follows the constitution: local lab first, reversible data changes, and no cloud account as a condition of acceptance.
