# Research: 001-review-service

## R1 — Service stack mirrors business-bizfinder (not story-03 chi)

**Decision**: Implement `review-bizfinder` with Go 1.26, Fiber v2, Cobra (`api` subcommand), pgx via `database/sql`, Squirrel, ozzo-validation, Swaggo, slog, testcontainers, distroless Dockerfile — same as `business-bizfinder`.

**Rationale**: Constitution IV requires matching the live business service. Story 04 still mentions chi; constitution says implemented code wins over legacy story text.

**Alternatives considered**:
- chi + layout from story 03/04 — rejected (diverges from working service).
- Share a private Go module for common — deferred; copy/adapt `internal/common` patterns for clarity in the lab.

## R2 — Author identity: `X-User-Id` as bigint (pre–Keycloak)

**Decision**: Require header `X-User-Id` on POST. Parse as positive int64 matching `auth.users.id` / `review.reviews.user_id` (current schema). Reject missing/invalid with HTTP 401. Never read author from JSON body.

**Rationale**: Spec assumptions + current migration `000003` (`user_id bigint REFERENCES auth.users`). UUID/`sub` migration stays in story 08. Lab/tests send seed user ids (e.g. `1`, `2`).

**Alternatives considered**:
- Accept UUID now and migrate schema in this feature — rejected (scope bleed into gateway/auth story).
- Soft-fail without header in local only — rejected (breaks FR-004 / constitution III).

## R3 — Unique conflict → HTTP 409

**Decision**: Rely on `UNIQUE (user_id, business_id)`. Map Postgres `23505` to HTTP 409 with a clear message. Concurrent doubles still yield one row.

**Rationale**: Spec FR-005 / story 04 acceptance. DB is source of truth for the invariant.

**Alternatives considered**:
- Pre-check SELECT then INSERT — rejected as racy; keep unique + 409 as primary.

## R4 — Pagination query shape

**Decision**: `limit` (default 20, max 100) and `offset` (default 0) on `GET /businesses/:businessId/reviews`. Order `created_at DESC`, then `id DESC` for stability.

**Rationale**: Spec/story explicitly prefer limit/offset over business’s `page`/`size`. Slight API inconsistency is acceptable and documented for gateway later.

**Alternatives considered**:
- Reuse `page`/`size` from business — rejected to stay faithful to review spec.
- Cursor pagination — overkill for lab MVP.

## R5 — Empty list vs business 404

**Decision**: List returns HTTP 200 with `[]` (and pagination metadata) when there are zero reviews, including unknown `businessId`. Create still fails on missing business via FK → map to 404/400.

**Rationale**: Spec assumption for list; differs intentionally from business empty-list → 404.

**Alternatives considered**:
- Verify business exists on list — extra cross-schema read; deferred.

## R6 — Ranking extension point

**Decision**: Define `OnReviewChanged(ctx, businessID int64) error` (or equivalent) interface injected into the review service. Default impl is no-op. Call after successful create commit. No aggregate SQL in this feature.

**Rationale**: FR-010 / story 04 hook without implementing story 05.

**Alternatives considered**:
- Domain events / Kafka — premature.
- Inline ranking update — out of scope (story 05).

## R7 — Comment validation

**Decision**: Comment optional; if present, max length 2000 runes; trim spaces; empty string stored as NULL/empty consistently (prefer NULL when blank after trim).

**Rationale**: Spec edge case asks for a documented limit; 2000 is a reasonable default.

**Alternatives considered**: truncate — rejected; prefer explicit 400 for clarity in lab.

## R8 — Module path, layout, run targets

**Decision**: Module `github.com/claudemirbezera/review-bizfinder`. Layout: `cmd/` + `internal/{common,domain,review,repository,repository/postgres,testutil}`. Root Makefile: `run/review`, `docs/review`, `docker/build-review`, reuse `test/integration`/`e2e` patterns with path/package filters or parallel targets. Compose remains deps-only (same as business); run API via Make.

**Rationale**: Parity with business delivery path; no Compose service container required for MVP.

**Alternatives considered**:
- Add review service to Compose — optional later; not required by spec Done.

## R9 — Error / response conventions

**Decision**: Reuse `common.DefaultResponse` style (`message`, `code`). Status map: 400 validation, 401 missing/invalid `X-User-Id`, 404 review not found / business FK on create, 409 unique, 201 create, 200 get/list/health.

**Rationale**: Constitution IV + gateway/frontend predictability.

## R10 — Testing strategy

**Decision**: Unit tests (handler/service with mocks) untagged; integration (`//go:build integration`) on postgres repo; e2e (`//go:build e2e`) HTTP through Fiber + testcontainers applying migrations `000001`–`000003` (and seed `000004` when ids needed). Cover: validation, missing identity, 409 conflict, list order/pagination.

**Rationale**: FR-012 / SC-006 / constitution V; mirrors business tags.
