# Feature Specification: Search Result Cache

**Feature Branch**: `004-redis-search-cache`

**Created**: 2026-11-12

**Status**: Draft

**Input**: User description: "Especificar, a partir do que o projeto já define, a story `stories/07-redis-cache.md`: buscas repetidas respondem rápido por um cache de curta duração na frente da busca, com detalhe de negócio no mesmo cache, falha aberta se o cache cair, e tudo no laboratório local — sem criar recurso pago ou na nuvem."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Repeat a popular search without waiting again (Priority: P1)

A visitor who repeats a search that just succeeded receives the same result page from a short-lived cache, so a popular query does not pay the search wait a second time.

**Why this priority**: This is the visitor outcome of story 07. The dedicated search already answers; this feature makes the repeated answer fast.

**Independent Test**: Run one successful search against a healthy search index, repeat the same search at once, and confirm the result body matches while the index and the catalog are not consulted again.

**Acceptance Scenarios**:

1. **Given** a successful search answered by the healthy search index, **When** the visitor repeats that search within 120 seconds, **Then** the result body is the same as the first answer and neither the search index nor the catalog is consulted again.
2. **Given** a successful search that returned an empty list from the healthy index, **When** the visitor repeats it within 120 seconds, **Then** the empty list is served from the cache.
3. **Given** a successful search, **When** another visitor repeats it within 120 seconds with the same criteria, **Then** that visitor also receives the stored result. The cache is shared, not private to one visitor.
4. **Given** two searches that differ only by spaces around the term, category, or location, or only by the letter case of the term, **When** the second runs within 120 seconds of the first, **Then** it is treated as the same search and served from the cache.
5. **Given** a stored search, **When** the visitor changes the term, the category, the location, the page, or the page size, **Then** that request is a different search and is not served from the first stored result.
6. **Given** a search that was rejected or that failed, **When** the visitor repeats it, **Then** the failure is not replayed from the cache and the search is attempted again.
7. **Given** this cache is in use, **When** a visitor uses the business list or reads reviews, **Then** those reads follow today's rules and are not answered from this cache.

---

### User Story 2 - A stored search expires and can be stale until then (Priority: P1)

After 120 seconds the next identical search loads a fresh answer. Until then, a repeated search may still show the answer that was stored, even if the catalog changed.

**Why this priority**: Story 07 accepts a short lifetime as the only refresh for search in this feature. Testers need a predictable expiry and an explicit stale window.

**Independent Test**: Store a successful search, wait until it is older than 120 seconds, repeat it, and confirm the new answer matches a fresh search. Separately, change a business while a search result is still stored and confirm the repeat may keep the previous page until the lifetime ends.

**Acceptance Scenarios**:

1. **Given** a stored successful search older than 120 seconds, **When** the visitor repeats it, **Then** the answer is loaded again from the current search path, and a following repeat within 120 seconds receives that new answer.
2. **Given** a stored search that is still inside its 120-second life, **When** the catalog or the search index changes, **Then** a repeat may still return the stored page until that life ends.
3. **Given** the stored page has expired and the index already reflects the catalog change, **When** the visitor searches again, **Then** the answer matches what a fresh search returns at that moment.
4. **Given** a search that was answered from the catalog because the index was unavailable, **When** the visitor repeats it immediately, **Then** that fallback answer is not reused from the cache, and the search path is consulted again.
5. **Given** the operator documentation, **When** an operator looks up how a repeated read can stay old, **Then** it states the 120-second search life, the 5-minute detail life, which catalog writes remove a stored detail, the fail-open behavior, and that removing individual stored searches when the catalog changes is outside this feature.

---

### User Story 3 - Search still answers when the cache is unavailable (Priority: P1)

When the cache is down, slow, or cannot store a result, the visitor still receives the search answer. The cache never becomes a reason for the search to fail.

**Why this priority**: Story 07 is accepted only when cache loss fails open onto the existing search path. The local lab must keep answering if that cache is stopped.

**Independent Test**: Stop or block the cache, repeat a search that the index or the catalog can answer, and confirm success. Then bring the cache back and confirm the next eligible search is stored again.

**Acceptance Scenarios**:

1. **Given** the cache is unreachable and the search path can answer, **When** a visitor searches, **Then** the search succeeds from the index, or from the catalog when the index itself is unavailable, and it does not fail because of the cache.
2. **Given** the cache does not respond within 200 milliseconds, **When** a visitor searches, **Then** the search continues as if no stored result existed and still finishes within the time already promised for search.
3. **Given** a search succeeded but saving the result into the cache failed, **When** the response is returned, **Then** the visitor still receives that search answer.
4. **Given** the cache was unavailable and then becomes available, **When** a later search succeeds from the healthy index, **Then** that answer is stored, and an identical search within 120 seconds is served from the cache.
5. **Given** a search ran while the cache was skipped, **When** an operator follows the documented signal, **Then** they can tell that this answer was not served from the cache.
6. **Given** the local lab guide, **When** an operator starts the everyday lab, **Then** this feature uses the cache already included there, and the guide does not ask for a paid service or a resource outside that lab.

---

### User Story 4 - Repeat a business detail, and drop it when that business is written (Priority: P2)

A visitor who opens the same business again within 5 minutes receives the stored detail. When the catalog capability itself updates or deletes that business, the next detail read does not keep the previous stored copy.

**Why this priority**: Story 07 includes detail caching in the same story, after search. Search remains valuable without this slice.

**Independent Test**: Open one business twice and confirm the second read does not use the catalog. Update that business, open it again, and confirm the new values. Delete it and confirm the next read does not return the stored copy.

**Acceptance Scenarios**:

1. **Given** a successful business detail, **When** the same business is opened again within 5 minutes, **Then** the same detail is served from the cache and the catalog is not read again.
2. **Given** a stored detail and an available cache, **When** the catalog capability successfully updates that business, **Then** the next detail read shows the updated business and does not return the previous stored copy.
3. **Given** a stored detail and an available cache, **When** the catalog capability successfully deletes that business, **Then** the next detail read reports that the business is gone and does not return the stored copy.
4. **Given** a stored detail, **When** the business changes only because of a review or another write the catalog capability did not perform, **Then** the stored detail may remain until its 5-minute life ends.
5. **Given** a missing business or a failed detail read, **When** the same request is repeated, **Then** that outcome is not replayed from the cache.
6. **Given** the cache is unavailable, **When** a visitor opens a business, **Then** the detail is still read from the catalog. A catalog update or delete still succeeds if the cache cannot be cleared.
7. **Given** one detail served from the cache and another loaded from the catalog, **When** an operator follows the documented signal, **Then** they can tell which read was which.

### Edge Cases

- The cache is shared by every visitor. It stores public search pages and public business details only.
- A different page or page size is a different stored search, even when the term, category, and location are the same.
- Surrounding spaces on the term, category, and location are ignored for cache identity, as they already are for search. The term is compared without regard to letter case. Category and location stay exact, including accents: `Sao Paulo` and `São Paulo` are different stored searches.
- A successful empty page from the healthy index is stored. A rejected search, a failed search, and an answer produced from the catalog while the index is unavailable are not stored.
- A stored healthy search may still be served while the index is later unavailable, until its 120-second life ends. A search that misses the cache while the index is down uses the catalog and is not stored, so the next attempt can use the index as soon as the index is healthy again.
- Two identical searches that miss at the same moment may both consult the search path. Each visitor still receives a correct answer for that moment.
- A catalog change can remain invisible on a repeated search for up to 120 seconds after that page was stored. The fresh search keeps the freshness already defined for search. This feature does not remove individual stored searches when a business changes.
- Opening a business that does not exist is not stored. Creating a business has nothing to remove from the detail cache.
- If clearing a stored detail fails, the catalog update or delete still succeeds. The previous detail may then remain stored until its 5-minute life ends. While the cache stays unavailable, detail reads come from the catalog.
- Restarting the local lab does not have to empty the cache. A stored result that is still inside its life may be served after the restart.
- The business list, review reads, and edge limits are unchanged. A sort option on the business list does not create a second cache identity, because this feature does not cache the list, and the dedicated search has no sort control.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: A repeated search with the same normalized criteria MUST be answered from the stored successful result while that result is inside its 120-second life, and that repeat MUST NOT consult the search index or the catalog.
- **FR-002**: Two searches MUST be the same stored search when the term, category, location, page, and page size are equal after the normalization search already uses: surrounding blanks ignored, and the term compared without regard to letter case. Category and location MUST stay exact, including accents and letter case. A different page or page size MUST be a different stored search.
- **FR-003**: The cache MUST store only a successful search answer that came from the healthy search index, including a successful empty list. It MUST NOT store a catalog-fallback answer, an error, or a rejected search.
- **FR-004**: A stored search answer MUST stop being used 120 seconds after it was stored. The next identical search MUST load a new answer from the current search path and MUST store that answer when FR-003 allows it.
- **FR-005**: Until a stored search answer expires, visitors MAY receive that stored answer after the catalog or the index has changed. This feature MUST NOT remove individual stored searches when a business changes.
- **FR-006**: When the cache is unreachable, does not respond within 200 milliseconds, or fails while saving, search MUST still return the answer the existing search path would return, and MUST NOT fail only because of the cache. That answer MUST still finish within the time already promised for search.
- **FR-007**: After the cache is available again, the next successful healthy-index search MUST be stored, and an identical search within 120 seconds MUST be answered from that stored result.
- **FR-008**: A repeated read of the same business MUST be answered from the stored successful detail while that detail is inside its 5-minute life and has not been removed, and that repeat MUST NOT read the catalog again.
- **FR-009**: When the cache is available, a successful update or delete of a business performed by the catalog capability MUST remove the stored detail for that business, so the next detail read shows the updated business or shows that it is gone.
- **FR-010**: The detail cache MUST store only a successful detail. A missing business and a failed detail read MUST NOT be stored. When the cache cannot be used, the detail MUST still be read from the catalog, and a catalog update or delete MUST still succeed.
- **FR-011**: A change the catalog capability did not itself write, including a ranking change that follows a new review, MAY remain in the stored detail until the 5-minute life ends.
- **FR-012**: For search and for detail, an operator MUST be able to tell a hit from a miss through one documented signal. This feature does not add a metrics dashboard.
- **FR-013**: This feature MUST use the cache that already starts with the everyday local lab. It MUST NOT require a paid service, a cloud account, or any resource created outside that local lab. If the business capability cannot reach the cache, the remedy MUST stay inside the local lab.
- **FR-014**: Operator documentation MUST describe fail-open behavior, the 120-second search life, the 5-minute detail life, which writes remove a stored detail, and that removing individual stored searches when the catalog changes is outside this feature.
- **FR-015**: The business list, review reads, search matching, ranking order, and paging MUST behave as they do today. This feature MUST NOT cache the business list or review reads.

### Key Entities

- **Stored search page**: The successful result page of one normalized search, kept for 120 seconds and shared by every visitor. It exists only for an answer that came from the healthy search index.
- **Stored business detail**: The successful public detail of one business, kept for 5 minutes, or removed sooner when the catalog capability updates or deletes that business.
- **Search criteria**: The term, category, location, page, and page size that decide whether two searches share one stored page.
- **Business**: An establishment in the authoritative catalog. The catalog remains the source of truth; the stored detail is a short-lived copy of a successful read.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In at least 95% of acceptance runs, a second identical successful search within 120 seconds returns the same result body as the first in under 300 milliseconds.
- **SC-002**: In a sample of at least 20 stored searches, 100% of repeats made after the 120-second life match a fresh search executed at that same moment.
- **SC-003**: With the cache unavailable and the search path able to answer, 100% of a sample of at least 20 searches succeed, and 0% fail only because the cache is unavailable.
- **SC-004**: In a sample of at least 20 catalog updates and deletes performed while the cache is available, 100% of the following detail reads show the updated business or show that it is gone, and 0% show the previous stored detail.
- **SC-005**: An operator correctly classifies hit or miss for 10 sampled search or detail reads in under 2 minutes, using only the documented signal.
- **SC-006**: An operator following the local lab guide enables this cache with no paid service and no resource created outside the local lab.
- **SC-007**: In a sample of at least 20 searches answered from the catalog because the index was unavailable, 100% of the immediate repeats consult the search path again and 0% are replayed from the cache.

## Assumptions

- Story 07 (`stories/07-redis-cache.md`) is the backlog source. This spec governs Spec Kit delivery for that story. The dedicated search from story 06, specified in `specs/003-cdc-business-search`, is already the search path this cache sits in front of. Stories 01, 03, and 05 provide the local lab, the catalog, the business detail, and the stored ranking signals.
- The lab constitution already names this cache: a short-lived copy on the hot read path, discarded when the cache cannot be used, with the local lab cache started every day beside the catalog and the search index. Client libraries, key layout, and test doubles belong to planning, not to this spec.
- The cached search is the public dedicated search. The cached detail is the public business detail. Neither response gains a new field to advertise a hit. Visitors keep seeing the same business summary and the same detail they see today.
- The search lifetime is 120 seconds, the fixed point story 07 chooses inside the 60–300 second range. The detail lifetime is 5 minutes, the value story 07 gives for that optional slice.
- Search matching, category and location rules, paging, ranking order, the 10-second index freshness, and catalog fallback stay as specified for search. This feature does not change them. A repeated search can therefore lag a fresh search by up to 120 seconds, on top of the freshness a fresh search already has.
- Catalog-fallback answers are not stored, so a recovered index is used on the next search that misses the cache. That preserves the search feature’s rule that a healthy index is used again without an operator restart. A stored healthy page may still be served during its 120-second life if the index fails later.
- The cache wait bound of 200 milliseconds keeps one slow cache from consuming the time already promised for search: under 1 second when the index is healthy, and within 5 seconds when the answer comes from the catalog.
- Detail invalidation covers writes the catalog capability itself completes. Review-driven ranking changes are visible on a fresh detail and on a fresh search, and they may remain in a stored detail until the 5-minute life ends. Removing individual stored searches when the catalog changes is a later evolution and is documented as out of this feature.
- The everyday local lab already includes the cache this feature uses. Nothing in this feature is created in a cloud account, and no paid managed cache is required. A missing connection is fixed in that local lab, not by adding another cache product.
- Dashboards and scraped counters for hit and miss belong to the later observability story. This feature’s operator signal is enough to tell a hit from a miss.
- Search and detail remain public reads. This feature adds no write rule and no identity rule. The business list is not cached.
