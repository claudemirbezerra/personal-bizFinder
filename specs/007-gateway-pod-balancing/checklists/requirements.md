# Specification Quality Checklist: Balanced Calls Across Ready Copies

**Purpose**: Validate specification completeness and quality before proceeding to planning
**Created**: 2026-11-19
**Feature**: [spec.md](../spec.md)

## Content Quality

- [x] No implementation details (languages, frameworks, APIs)
- [x] Focused on user value and business needs
- [x] Written for non-technical stakeholders
- [x] All mandatory sections completed

## Requirement Completeness

- [x] No [NEEDS CLARIFICATION] markers remain
- [x] Requirements are testable and unambiguous
- [x] Success criteria are measurable
- [x] Success criteria are technology-agnostic (no implementation details)
- [x] All acceptance scenarios are defined
- [x] Edge cases are identified
- [x] Scope is clearly bounded
- [x] Dependencies and assumptions identified

## Feature Readiness

- [x] All functional requirements have clear acceptance criteria
- [x] User scenarios cover primary flows
- [x] Feature meets measurable outcomes defined in Success Criteria
- [x] No implementation details leak into specification

## Notes

- Validation iteration 1 (2026-11-19): two gaps, then both fixed. FR-016 had no scenario for attributing a call to one copy without naming that copy to the visitor. SC-007 could have passed with a separate quota on each entry copy if the 31st call happened to hit the busy copy. Added scenarios US1.6 and US4.6. Rewrote US4.3 and SC-007 so both entry copies must take part, each with at most 29 calls, before the next call is refused.
- Validation iteration 2 (2026-11-19): passed. No `[NEEDS CLARIFICATION]` markers. FR-001 through FR-018 each map to a scenario or a success criterion. Stories 1–3 prove the entry reaches the right capability and only its ready copies. Story 4 proves the cluster door shares calls across entry copies without splitting the quota.
- The gap this spec fills: story 10 brings the stack up on the local cluster and gives each workload a network name, but it does not require more than one copy or a sample that lands on more than one ready copy. Story 14 is a placeholder. The public-entry spec leaves cluster hosting to the cluster story.
- Kong, Keycloak, minikube, Helm, ingress, Service, pod, and LocalStack stay in Assumptions. Requirements and success criteria speak in visits, ready copies, the public entry, and the cluster door. Planning chooses the manifests.
- Defaults chosen without a follow-up question, because the constitution, story 10, and the cost constraint already fix them:
  - No cloud balancer and no LocalStack. No AWS API is required to share calls across ready copies. An emulated cloud balancer would not deliver those calls to the cluster copies.
  - Copies that are shared are the catalog, the reviews, and the public entry. The database, cache, search index, identity realm, and change-data path stay at the copy count they already have.
  - Two copies is a hand-set proof size. Autoscaling is out of scope.
  - The share does not have to be even, and the visitor cannot choose the copy.
  - The everyday lab outside the cluster may keep one copy. This proof runs on the study cluster.
  - Sign-in, quotas, and author stamping stay as the public entry already specifies. This feature only checks that sharing does not break them.
