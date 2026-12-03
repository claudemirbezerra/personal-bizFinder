# Feature Specification: Balanced Calls Across Ready Copies

**Feature Branch**: `007-gateway-pod-balancing`

**Created**: 2026-11-19

**Status**: Draft

**Input**: User description: "Com o papel de arquiteto de software especializado em sistemas distribuídos, quero uma story (se ainda não estiver sendo atendida) que faça a implementação de um load balancer para que funcione junto com o API gateway e faça o roteamento correto para os pods de cada serviço. A infra sobe no minikube para evitar gastos. LocalStack no minikube só se for necessário um recurso da AWS, e só se esse recurso também não cobrar no LocalStack. Neste passo, apenas a story; a implementação fica para outro agente."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Share a visit across the ready copies of the right capability (Priority: P1)

A visitor reaches the catalog and the reviews through the one public entry. The catalog has at least two copies ready to accept work, and so do the reviews. A catalog call is answered by the catalog, never by the reviews. A review call is answered by the reviews, never by the catalog. Each call is answered by exactly one ready copy. Across a short sample, the calls are not all stuck on a single copy.

**Why this priority**: This is the visitor outcome. The entry already chooses the capability. This feature makes that choice land on a ready copy and proves the work is shared when more than one copy is ready.

**Independent Test**: With two ready catalog copies and two ready review copies, send a catalog search and a review read through the public entry. Confirm each answer comes from the matching capability and from exactly one copy. Repeat the catalog search and the review read until both copies of each capability have answered at least once.

**Acceptance Scenarios**:

1. **Given** two ready copies of the catalog and two ready copies of the reviews, **When** a visitor searches the catalog through the public entry with no sign-in, **Then** the catalog answers, the reviews do not, and exactly one ready catalog copy handled that call.
2. **Given** the same ready copies, **When** a visitor reads a review through the public entry with no sign-in, **Then** the reviews answer, the catalog does not, and exactly one ready review copy handled that call.
3. **Given** two ready catalog copies, **When** a visitor repeats a catalog read through the public entry for a sample of 20 calls inside one anonymous quota window, and no caller is held on one copy for the whole sample, **Then** both copies answer at least one call and every call is still a successful catalog answer.
4. **Given** two ready review copies, **When** a visitor repeats a review read through the public entry for a sample of 20 calls inside one anonymous quota window, and no caller is held on one copy for the whole sample, **Then** both copies answer at least one call and every call is still a successful review answer.
5. **Given** two ready review copies and a current sign-in, **When** the visitor creates a valid review through the public entry, **Then** the stored author is that sign-in's subject. **Given** ten such creates in one sample, **When** no caller is held on one copy for the whole sample, **Then** both review copies handle at least one create and every stored author is the sign-in subject.
6. **Given** a finished sample of catalog and review calls, **When** the operator inspects the record of which copy handled each call, **Then** each call maps to exactly one copy and the answer the visitor received does not name that copy.

---

### User Story 2 - Keep a copy that is not ready out of the visit (Priority: P1)

A copy that is starting, failing its ready check, or stopped does not receive new visitor calls. The remaining ready copy still answers. If the capability has no ready copy, the visitor gets an unavailable answer from the entry path, and the other capability does not answer that call.

**Why this priority**: Sharing traffic is only safe if a copy that cannot serve is skipped. Otherwise the entry looks balanced and still fails calls that a healthy copy could have answered.

**Independent Test**: With two catalog copies, make one not ready and send 20 catalog reads. Confirm all 20 succeed on the remaining copy and the not-ready copy handles none. Then make every review copy not ready and confirm a review read is unavailable and is not answered by the catalog.

**Acceptance Scenarios**:

1. **Given** two catalog copies and one of them is not ready, **When** a visitor sends 20 catalog reads through the public entry, **Then** all 20 succeed on the remaining ready copy and the copy that is not ready handles none of them.
2. **Given** only one ready copy of a capability, **When** a visitor calls that capability through the public entry, **Then** that copy answers and the call is still the right capability.
3. **Given** no ready copy of the reviews, **When** a visitor reads a review through the public entry, **Then** the call is refused as unavailable within 5 seconds and the catalog does not answer it.
4. **Given** no ready copy of the catalog, **When** a visitor searches the catalog through the public entry, **Then** the call is refused as unavailable within 5 seconds and the reviews do not answer it.
5. **Given** a call the entry already handed to a ready copy, **When** that copy stops before the answer is finished, **Then** that call may fail. **Given** another copy of the same capability is ready, **When** the visitor repeats the call, **Then** the repeat succeeds on a ready copy.

---

### User Story 3 - Add and remove a copy without editing the entry (Priority: P1)

The public entry keeps one stable address per capability. An operator does not keep a list of copy addresses on the entry. When a new copy becomes ready, new calls can land on it. When a copy leaves the ready set, new calls stop landing on it. During a replacement, both the retiring copy and the new copy may answer, and both answers belong to the same capability.

**Why this priority**: A balancer that only works after someone rewrites the route list is not routing to the copies. The entry must follow the ready set.

**Independent Test**: Start from two ready catalog copies. Add a third, send 20 catalog reads inside one anonymous quota window with no caller held on one copy for the sample, and confirm the new copy answers at least one without any edit to the entry. Delete that copy and confirm the next 20 catalog reads do not use it.

**Acceptance Scenarios**:

1. **Given** the entry's routes and two ready catalog copies, **When** a third catalog copy becomes ready and the operator does not edit the entry, **Then** within the next 20 catalog reads inside one anonymous quota window at least one is handled by the new copy, and every read is still a successful catalog answer.
2. **Given** that third copy was receiving calls, **When** that copy is deleted and the operator does not edit the entry, **Then** the next 20 catalog reads succeed on the copies that remain and the deleted copy handles none of them.
3. **Given** a catalog copy is being replaced by a newer copy and both are ready, **When** a visitor reads the catalog through the public entry, **Then** exactly one of those copies answers and the answer is still the catalog.
4. **Given** a visitor sends a preferred copy name with the call, **When** the entry handles it, **Then** the visitor does not choose the copy. The entry still picks one ready copy of the right capability.

---

### User Story 4 - Share the front door across entry copies (Priority: P2)

The workstation reaches the public entry through one cluster door. The entry itself can run as more than one ready copy behind that door. Calls through the door are shared across those entry copies. Each entry copy still delivers a catalog call to the catalog and a review call to the reviews. Quota and author rules stay the rules the entry already has: reaching a different entry copy does not grant a fresh quota or a different author.

**Why this priority**: The visit is balanced twice: at the door in front of the entry, and from the entry to each capability. The capability balancing in stories 1–3 is already useful with one entry copy. This story proves the door and the entry still agree when the entry has more than one copy.

**Independent Test**: Run two ready entry copies. Send 20 calls through the cluster door and confirm both entry copies serve at least one. Exceed the anonymous quota across those copies and confirm the extra call is still refused. Create a review and confirm the author is still the sign-in subject.

**Acceptance Scenarios**:

1. **Given** two ready copies of the public entry, **When** a visitor sends 20 calls through the cluster door and no caller is held on one entry copy for the whole sample, **Then** both entry copies serve at least one call.
2. **Given** those two entry copies, **When** one of the 20 calls is a catalog read and another is a review read, **Then** the catalog read is answered by the catalog and the review read is answered by the reviews.
3. **Given** two ready entry copies and the anonymous quota of 30 calls per 60 seconds for one network address on one capability bucket, **When** that address sends calls for that capability through the cluster door until both entry copies have handled at least one and at most 29 of them, **Then** the next call for that same capability in that same window is refused as too many requests. The refusal is that capability's existing bucket reaching 30 across every entry copy. It is not each entry copy reaching 30 on its own, and it is not the other capability's bucket. A second network address inside its own quota is still handled. A trial that reaches 30 calls before both copies have taken part is discarded and repeated.
4. **Given** two ready entry copies and a current sign-in, **When** the visitor creates a valid review through the cluster door, **Then** the stored author is the sign-in subject, whichever entry copy handled the call.
5. **Given** one entry copy is not ready, **When** the visitor calls through the cluster door, **Then** a remaining ready entry copy serves the call and still routes it to the right capability.
6. **Given** the sample of door calls, **When** the operator inspects the record of which entry copy served each call, **Then** each call maps to exactly one entry copy and the answer the visitor received does not name that copy.

---

### Edge Cases

- One remaining ready copy receives every new call for its capability. That is success, not a failed share.
- The sample does not have to split evenly, and successive calls do not have to alternate. It only has to use more than one ready copy when more than one is ready and the caller is not held on one copy for the whole sample.
- A call already in progress may fail if its copy stops. The next call is the one that must succeed on a remaining ready copy.
- While a copy is being replaced, either the retiring copy or the new copy may answer. A copy that has left the ready set receives no further new calls.
- The visitor cannot name the copy that should answer.
- The database, the cache, the search index, the identity realm, and the change-data path are not given extra copies by this feature. Their calls are not part of the share this feature proves.
- The everyday local lab, outside the study cluster, may keep a single copy of each capability. This feature does not require that lab to share calls.
- A call that skips the public entry is outside this promise. The promise is the path through the cluster door and the public entry.
- Sign-in, public reads, quotas, author stamping, and which address belongs to which capability stay as they are today. This feature adds sharing and ready-copy selection. It does not open a new address and it does not relax a rule.
- Identity sign-in and realm administration do not move behind this share. They stay on the path they already use.
- If the study cluster cannot yet run the entry and both capabilities, this feature cannot be demonstrated. Bringing that cluster up from nothing, including database setup and image delivery, stays the work of the existing cluster story.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Visitors on the study cluster reach catalog reads and review reads and review creates through the public entry, at the addresses that entry already publishes.
- **FR-002**: The entry delivers a catalog request to the catalog capability and a review request to the review capability. Exactly one copy of that capability handles the request.
- **FR-003**: For the distribution proof, the catalog runs at least two ready copies and the reviews run at least two ready copies.
- **FR-004**: The entry names each capability by one stable address. That address is not the address of a single copy. An operator does not edit a copy list on the entry when a copy becomes ready or leaves the ready set.
- **FR-005**: A new visitor call is delivered only to a copy that is ready. A copy that is starting, failing its ready check, or stopped receives none of those new calls.
- **FR-006**: While two or more copies of a capability are ready, a sample of calls through the entry is handled by more than one of those copies, as long as the caller is not held on one copy for the whole sample. The sample does not need an even split.
- **FR-007**: While exactly one copy of a capability is ready, calls for that capability succeed on that copy.
- **FR-008**: While no copy of a capability is ready, a visitor call for that capability is refused as unavailable within 5 seconds and is not answered by the other capability.
- **FR-009**: A call already handed to a copy may fail if that copy stops during the call. The next call succeeds when another copy of the same capability is ready.
- **FR-010**: While a retiring copy and its replacement are both ready, a visitor call is answered by exactly one of them, and the answer still belongs to that capability.
- **FR-011**: The cluster door is the workstation's way to reach the public entry on the study cluster. While two or more entry copies are ready, a sample of calls through that door is served by more than one entry copy, as long as the caller is not held on one entry copy for the whole sample. Each of those entry copies still obeys FR-002.
- **FR-012**: A copy that is not ready does not serve new calls at the cluster door. A remaining ready entry copy does, and it still routes to the right capability.
- **FR-013**: Quota remains the count the public entry already keeps: one count per network address and one count per sign-in, on each capability's existing bucket. A call served by a different entry copy consumes that same bucket. It does not open a second count on another entry copy. Catalog calls and review calls stay in the separate buckets the entry already uses.
- **FR-014**: A review create the entry already accepts still stores the sign-in subject when more than one review copy is ready and when more than one entry copy is ready. A public catalog read still succeeds with no sign-in.
- **FR-015**: The visitor cannot select the copy. A copy name sent by the visitor does not decide which copy answers.
- **FR-016**: An operator can attribute each sampled call to the single copy that handled it, for the entry and for both capabilities, without putting that copy identity in the visitor-facing answer.
- **FR-017**: An operator can prove this feature on the study cluster from the project guide: shared catalog calls, shared review calls, a not-ready copy skipped, no ready copy refused as unavailable, a copy added and removed without editing the entry, and two entry copies sharing one quota. The proof uses no paid account, no cloud balancer, and no local stand-in for a cloud balancer.
- **FR-018**: This feature does not change how many copies the database, the cache, the search index, the identity realm, or the change-data path run.

### Key Entities

- **Public entry**: The single visitor door for catalog and review calls. It still applies the sign-in, quota, and author rules. This feature adds the rule that it names a capability, not a single copy.
- **Cluster door**: The workstation's entrance to the public entry on the study cluster. It shares calls across ready entry copies.
- **Capability**: The catalog or the reviews. Each has its own ready set. A call belongs to one capability.
- **Running copy**: One running instance of the entry or of a capability. The distribution proof uses at least two ready copies of the catalog, of the reviews, and, for the front door, of the entry.
- **Ready set**: The copies currently allowed to receive new calls. Starting, failing, and stopped copies are outside it.
- **Stable capability address**: The single name the entry uses for a capability. It stays the same while copies come and go.
- **Quota count**: The existing count for one network address, or for one sign-in, on one capability bucket, shared by every entry copy.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With two ready catalog copies, all 20 catalog reads in one sample inside one anonymous quota window succeed as catalog answers, and both copies handle at least one read. The caller is not held on one copy for that sample.
- **SC-002**: With two ready review copies, all 20 review reads in one sample inside one anonymous quota window succeed as review answers, and both copies handle at least one read. The caller is not held on one copy for that sample.
- **SC-003**: With one of two catalog copies not ready, all of the next 20 catalog reads succeed on the other copy, and the copy that is not ready handles 0 of them.
- **SC-004**: With no ready review copy, a review read is refused as unavailable within 5 seconds and the catalog does not answer it. With no ready catalog copy, a catalog read is refused as unavailable within 5 seconds and the reviews do not answer it.
- **SC-005**: After a third catalog copy becomes ready, at least one of the next 20 catalog reads inside one anonymous quota window is handled by that copy, with no edit to the entry. After that copy is deleted, 0 of the next 20 catalog reads are handled by it.
- **SC-006**: With two ready entry copies, both serve at least one call in a sample of 20 calls through the cluster door. In that sample, a catalog read is answered by the catalog and a review read is answered by the reviews. The caller is not held on one entry copy for that sample.
- **SC-007**: In one 60-second window, one network address sends anonymous calls for one capability through the cluster door until both entry copies have handled at least one of those calls and at most 29. The next call for that capability in that window is refused as too many requests. A second network address that is still inside its own quota for that capability is handled. A trial that reaches 30 calls before both entry copies have taken part is discarded and repeated.
- **SC-008**: In a sample of 10 review creates with a current sign-in, while two review copies are ready, 100% store the sign-in subject and both review copies handle at least one create.
- **SC-009**: An operator following the project guide finishes the proof in one study-cluster session, with no paid account, no cloud balancer, and no local stand-in for a cloud balancer.

## Assumptions

- Story 10 (`stories/10-minikube-k8s.md`) already asks for the study cluster, one network name per workload, and a door in front of the public entry. It does not require more than one running copy, does not require a sample to land on more than one copy, and does not require a copy that is not ready to receive zero calls. This spec adds that contract. It does not repeat database bootstrap, image delivery, or realm import.
- Story 14 (`stories/14-run-on-minikube`) is a placeholder to run the project on the local cluster. It does not specify balancing. The public-entry spec (`specs/005-api-gateway/spec.md`, story 08) leaves cluster hosting to the cluster story and, in the everyday lab, points the entry at one address per capability. On the study cluster that address becomes the stable capability address in FR-004.
- The lab constitution already fixes the boundaries. The public entry is Kong Gateway OSS. The identity realm is Keycloak. There is no second gateway and no application-built balancer beside the entry. The study cluster is minikube, with the same workload shape story 10 already chose (Helm or manifests, an ingress door in front of Kong, a Service per workload). A running copy is a pod. Ready means the workload's ready check passes; until a stricter ready check exists, the health check story 10 already allows is enough. Planning chooses the manifest details.
- The unpaid way to meet this spec is the cluster's own sharing across ready pods, with Kong aimed at each capability Service by name, and the existing minikube ingress (or the local tunnel that publishes it) as the cluster door. A cloud elastic load balancer is not required. LocalStack is therefore out of this feature: no AWS API is called, and an emulated cloud balancer would not place these calls on the cluster's pods. A later feature that truly needs an emulated AWS API may use only a resource that does not bill in the emulator and does not bill in AWS. Acceptance here does not start that emulator and does not open a cloud account.
- The entry is stateless in this lab, so more than one entry copy is allowed. The quota counter stays the shared counter the everyday lab already uses, which is why FR-013 can hold across entry copies. An in-memory counter inside each entry copy would fail SC-007 and is not acceptable.
- Two copies is an operator setting for the proof, not an autoscaler. Turning the count up or down by hand is in scope. Adding or removing copies from CPU load is not.
- The everyday Compose lab stays the fast path and may keep one copy of each capability. This proof runs on the study cluster.
- Even rotation and sticky callers are out of scope. A reused connection may group several calls on one copy, so the samples in the success criteria are read with the caller not held on one copy for the whole sample. The visitor-facing payload does not gain a copy identifier. FR-016 is an operator-visible record, and planning chooses that record.
- Postgres, Redis, Elasticsearch, Kafka, Debezium, and Keycloak stay at the copy count story 10 already allows. Sharing writes across database copies is a different feature and can corrupt data. This spec does not do it.
- Sign-in, quotas, author stamping, and the published addresses stay as specified for the public entry, including the anonymous quota of 30 calls per 60 seconds used in SC-007. This feature does not re-specify that entry. SC-008 is the check that sharing still preserves the author.
- Story 13's sign-in on every write stays that story's work. This feature only checks the review create the entry already protects.
