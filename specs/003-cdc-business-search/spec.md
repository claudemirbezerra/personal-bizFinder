# Feature Specification: CDC Business Search

**Feature Branch**: `003-cdc-business-search`

**Created**: 2026-11-09

**Status**: Draft

**Input**: User description: "Especificar, a partir do que o projeto já define, a story `stories/06-cdc-elasticsearch.md`: busca rápida de negócios por termo, localização e categoria, com o catálogo como fonte da verdade e um índice de leitura atualizado por captura de mudanças."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Find businesses by term, category, and location (Priority: P1)

A visitor can search the catalog by a text term, a category, and a place, and receive businesses that fit those criteria with the better-ranked places first.

**Why this priority**: This is the visitor outcome of story 06. Listing already filters the catalog; this feature is the fast, dedicated search the later home screen will call.

**Independent Test**: With a known set of businesses in the search index, search by term, by category, by location, and by a combination of them, and confirm the hits and the ranking order.

**Acceptance Scenarios**:

1. **Given** businesses whose names or descriptions contain the words in a term, **When** a visitor searches with that term, **Then** only businesses where at least one of those words appears in the name or the description are returned.
2. **Given** businesses in several categories, **When** a visitor searches with a category, **Then** only businesses whose category equals that value are returned.
3. **Given** businesses in several cities and states, **When** a visitor searches with a location, **Then** only businesses whose city or state equals that value are returned.
4. **Given** a term, a category, and a location together, **When** a visitor searches with all three, **Then** a business is returned only when it satisfies every provided criterion.
5. **Given** several matching businesses with different ranking scores, **When** search results are returned, **Then** they appear in descending `ranking_score` order, and equal scores keep the lower business id first.
6. **Given** no criterion is provided, **When** a visitor searches, **Then** the search returns a page of businesses ordered by ranking, using the same page defaults as the business list.
7. **Given** no business matches, **When** a visitor searches, **Then** the search succeeds with an empty result list.

---

### User Story 2 - Catalog changes become searchable quickly (Priority: P1)

After a business is created, updated, or removed in the authoritative catalog, or after its ranking signals change, search reflects that change within a few seconds. The catalog remains the source of truth.

**Why this priority**: Search is only trustworthy if a new or updated business shows up without a separate manual indexing step. Story 06 accepts the feature when an insert or update appears in search in a few seconds.

**Independent Test**: Create a business, change its name and ranking signals, then delete it, searching after each step and confirming the index follows the catalog inside the freshness window.

**Acceptance Scenarios**:

1. **Given** the change-capture profile is running, **When** a business is created in the catalog, **Then** a search that should match it returns that business within 10 seconds of the catalog write completing.
2. **Given** a business already present in search, **When** its name, description, category, city, state, or ranking signals change in the catalog, **Then** the next matching search inside the same 10-second window shows the new values and the new ranking order.
3. **Given** a business present in search, **When** it is removed from the catalog, **Then** it no longer appears in search within 10 seconds.
4. **Given** the same catalog change is delivered more than once, **When** search is queried, **Then** that business appears once, with the latest catalog values.

---

### User Story 3 - Search still answers when the index is unavailable (Priority: P2)

When the search index cannot be used, a visitor still receives a search answer from the authoritative catalog instead of an error, as long as the catalog itself is available.

**Why this priority**: Story 06 requires a documented fallback to the existing catalog query. The lab’s everyday stack must keep working when the change-capture profile is off.

**Independent Test**: Stop or block the search index, repeat a name, category, and location search, and confirm a successful catalog-backed answer with the degraded matching rules below.

**Acceptance Scenarios**:

1. **Given** the search index is unreachable and the catalog is available, **When** a visitor searches, **Then** the search returns within a few seconds using the catalog, with the same result shape as a healthy search.
2. **Given** fallback is in effect, **When** the visitor supplies a term, **Then** the term matches the business name only (the catalog list rule), while category and location keep the same exact-match rules and ranking order.
3. **Given** the index was unavailable and then becomes healthy again, **When** a later search runs, **Then** that search uses the index again, including description matches, without requiring an operator to restart the business capability.
4. **Given** both the search index and the catalog are unavailable, **When** a visitor searches, **Then** the search fails with a clear error and does not return a partial or invented list.
5. **Given** a search was answered from the catalog, **When** an operator follows the documented behavior, **Then** they can tell that this answer used the catalog fallback.

---

### User Story 4 - Operators can run capture locally and rebuild the index (Priority: P2)

An operator can start the local change-capture profile from the documented setup and can rebuild the search index from the current catalog when the capture stream falls behind.

**Why this priority**: Story 06 is done only when the local capture profile is documented and a full reindex path exists. Without the rebuild, a stalled stream leaves search wrong indefinitely.

**Independent Test**: Follow the local setup doc to start the capture profile, then follow the rebuild steps against a catalog that disagrees with the index and confirm search matches the catalog afterward.

**Acceptance Scenarios**:

1. **Given** the local stack documentation, **When** an operator starts the change-capture profile, **Then** the documented steps bring up capture against the existing catalog and new catalog writes become searchable under User Story 2.
2. **Given** a search index that is missing or behind the catalog, **When** an operator runs the documented full rebuild, **Then** search afterward returns the businesses and ranking signals currently in the catalog for a fixed query.
3. **Given** a rebuild is in progress, **When** a visitor searches, **Then** search stays available, using the catalog fallback while the index cannot yet answer completely.
4. **Given** the everyday local stack without the change-capture profile, **When** an operator uses listing and detail, **Then** those catalog reads keep working, and search answers through the catalog fallback.

### Edge Cases

- A term matches a word in the description and not in the name: the healthy index includes the business; catalog fallback does not.
- Healthy search matches words. A term `cafe` matches a name `Cafe Central` and does not have to match a name `Cafeteria`. Catalog fallback may still include `Cafeteria` because the catalog list treats the term as a name substring. That extra hit is accepted only while fallback is active.
- Term matching is case-insensitive. Category and location stay exact, including accents: `Sao Paulo` does not match `São Paulo`.
- Location equals the city or the state. A partial value such as `paulo` does not match `São Paulo`. Country is not a location match.
- Blank spaces around the term, category, and location are ignored.
- A business with an empty description is still searchable by name, category, and location.
- Page and size follow the business list: a missing or non-positive value becomes page 1 and size 10; a non-numeric value is rejected.
- Equal `ranking_score` values are ordered by ascending business id.
- A business with no reviews remains searchable and sorts with its stored ranking score.
- An immediate search in the same moment as the catalog write may still show the previous index state until the 10-second freshness window elapses.
- A search waits only a few seconds on an unresponsive index before answering from the catalog, so one outage does not stall every request.
- Replaying a change does not duplicate the business in search.
- A catalog write that fails does not change search.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Visitors MUST be able to search businesses by a text term, a category, and a location, including any combination of those criteria, as a public read separate from the existing business list.
- **FR-002**: On a healthy search index, a term MUST include a business when at least one word of the term appears in its name or its description. Matching is case-insensitive.
- **FR-003**: Category MUST match the business category exactly. Location MUST match the business city or state exactly. When several criteria are present, the business MUST satisfy all of them.
- **FR-004**: Search results MUST be ordered by `ranking_score` descending, with ascending business id as the tie-break. This search does not offer another sort.
- **FR-005**: Search MUST use the same paging rules as the business list: default page 1 and page size 10, and rejection of a non-numeric page or size.
- **FR-006**: A search with no matches MUST succeed with an empty list. A search with no criteria MUST return a ranking-ordered page of businesses.
- **FR-007**: Each search hit MUST use the same public business summary as the business list, including `id`, `name`, `description`, `category`, `city`, `state`, `avg_rating`, `review_count`, and `ranking_score`.
- **FR-008**: The authoritative catalog MUST remain the source of truth. The search index is a read model of businesses and their ranking signals.
- **FR-009**: While the local change-capture profile is running, a committed create, update, or delete of a business, including changes to `avg_rating`, `review_count`, and `ranking_score`, MUST be visible in search within 10 seconds, and the business MUST appear at most once.
- **FR-010**: When the search index is unavailable and the catalog is available, search MUST answer from the catalog within a few seconds, using name-only term matching and the same category, location, ranking, paging, and result shape rules. Description-only matches are not required on this path.
- **FR-011**: After the search index is healthy again, later searches MUST use the index again without an operator restart of the business capability.
- **FR-012**: When both the search index and the catalog are unavailable, search MUST fail with a clear error.
- **FR-013**: Operators MUST have documented steps to start the local change-capture profile (`cdc`) against the existing local stack, and those steps MUST state that the catalog stays the source of truth.
- **FR-014**: Operators MUST have a documented full rebuild that reconstructs the search index from the current catalog. After it finishes, search results for a fixed query MUST match the catalog. Search MUST stay available during the rebuild.
- **FR-015**: Starting the everyday local stack without the change-capture profile MUST leave existing catalog reads working, with search served by the catalog fallback.
- **FR-016**: Fallback MUST be observable to an operator through the documented behavior (a log or an equivalent operator signal). The visitor result list stays the normal business summary.

### Key Entities

- **Business**: An establishment in the authoritative catalog, with name, description, category, city, state, and stored ranking signals.
- **Search document**: The read-model copy of one business used to answer search, including the same public fields and ranking signals. One document per business.
- **Search query**: The visitor’s term, category, location, page, and page size.
- **Catalog change**: A committed create, update, or delete of a business, or an update of its ranking signals, that the capture flow applies to the search document.
- **Ranked search result**: The page of matching businesses ordered by ranking score.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With the search index healthy and a local catalog of up to 1,000 businesses, a visitor search by term, category, and location returns in under 1 second in at least 95% of acceptance runs.
- **SC-002**: In acceptance runs with capture running, 100% of sampled creates, updates, and deletes are reflected in search within 10 seconds of the catalog write completing.
- **SC-003**: In a result page whose businesses have distinct ranking scores, 100% of adjacent pairs are in descending `ranking_score` order.
- **SC-004**: With the search index unavailable and the catalog available, 100% of sampled searches return a catalog-backed result (or an empty list) within 5 seconds, and 0% of those runs fail solely because the index is down.
- **SC-005**: After a documented full rebuild, a fixed search query matches the set of businesses the catalog itself considers eligible, for every business in a sample of at least 20.
- **SC-006**: An operator who has the local setup guide can start the change-capture profile and complete a full rebuild from that documentation in under 15 minutes, without reading pipeline source code.
- **SC-007**: A visitor can tell a successful empty search from a failed search: no matches yield an empty list, and a double outage yields an error.

## Assumptions

- Story 06 (`stories/06-cdc-elasticsearch.md`) is the backlog source. This spec governs Spec Kit delivery for that story. Stories 01, 02, 03, and 05 are already available: local stack, business catalog, business list filters, and stored ranking signals.
- The lab constitution already fixes the boundaries this feature must stay inside: the shared business catalog is the source of truth, the search index is the read model fed by change capture, and the local `cdc` profile is how capture is started. Vendor libraries, connector files, and query syntax belong to planning, not to this spec.
- The dedicated search is the public read story 06 names `GET /businesses/search`, with `q`, `category`, and `location`, plus the list’s `page` and `size`. The existing `GET /businesses` list remains as it is.
- `q` is the term. A `term` alias is unnecessary on this search.
- Healthy term match is word-based and case-insensitive across name and description. It does not promise substring matches such as `cafe` inside `Cafeteria`, and it does not fold accents.
- Category and location are exact. Location means city or state, which is the rule the business list already uses. Country and map or radius search stay out of this feature; a geographic point on the search document may exist later and is not a visitor filter now.
- Empty search results are a successful empty list. That differs from the business list, which answers “not found” when the page is empty, and it is the behavior the later home screen can show as “no results”.
- Page size default 10 and ranking tie-break by ascending business id match the business list.
- “A few seconds” for capture freshness means 10 seconds in the local lab. “A few seconds” before catalog fallback means the visitor gets an answer within 5 seconds when the index does not respond.
- Catalog fallback is the story 03 list query: term against name only, exact category, exact city or state, ranking order. Extra substring hits on that path are accepted and documented.
- How the operator signal is recorded (log line or metric) is an implementation choice, as long as the runbook tells the operator how to recognize fallback.
- Ranking math is owned by the ranking feature. This feature only copies the stored signals into search and sorts by them.
- Redis caching of search, the web home screen, edge routing, and search dashboards belong to later stories (07, 11, 08, and 12).
- Search stays a public read. This feature adds no write and no new identity rule.
- A failed catalog write does not emit a searchable change.
- Full rebuild is an operator action documented in the runbook, not a scheduled job.
