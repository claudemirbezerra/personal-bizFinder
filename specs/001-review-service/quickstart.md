# Quickstart: 001-review-service

Validate the review service end-to-end against the local lab. Contract details: [contracts/openapi.yaml](./contracts/openapi.yaml). Data: [data-model.md](./data-model.md).

## Prerequisites

- Docker running
- Go 1.26+
- Repo `.env` from `.env.example` (Postgres credentials)
- Seed applied (`make migrate-up` includes `000004_seed`)

## Setup

```powershell
# From repo root
make deps/up
# Expect: Postgres/Redis/ES up; migrations applied (schemas + seed)
```

Resolve seed ids (ada = first user, Padaria Estrela = first bakery) if unsure:

```sql
SELECT id, email FROM auth.users;
SELECT id, name FROM business.businesses;
```

Default lab assumption after fresh seed: `X-User-Id: 1` (ada), business id for a business **without** ada’s existing review (seed already reviews Padaria Estrela for ada — use another business or user for create, or expect 409 on Padaria+ada).

## Run

```powershell
make run/review
# Listen on HTTP_PORT for review (plan default 8081; set in .env if needed)
```

## Smoke scenarios

### 1. Health (SC-005)

```powershell
curl -i http://localhost:8081/health
# Expect: 200
```

### 2. Create review (SC-001) — use business without ada review, or grace’s id

```powershell
curl -i -X POST "http://localhost:8081/businesses/2/reviews" `
  -H "Content-Type: application/json" `
  -H "X-User-Id: 1" `
  -d "{\"rating\":4,\"comment\":\"Bom atendimento\"}"
# Expect: 201 + ReviewResponse with user_id/business_id matching header/path
```

### 3. Missing identity (SC-003)

```powershell
curl -i -X POST "http://localhost:8081/businesses/2/reviews" `
  -H "Content-Type: application/json" `
  -d "{\"rating\":4}"
# Expect: 401; no new row
```

### 4. Duplicate → conflict (SC-002)

Repeat the successful create from step 2.

```text
Expect: 409
```

### 5. List (SC-004)

```powershell
curl -i "http://localhost:8081/businesses/2/reviews?limit=20&offset=0"
# Expect: 200, items newest-first; includes the created review
```

### 6. Get by id

```powershell
curl -i http://localhost:8081/reviews/{id}
# Expect: 200 for existing; 404 for unknown
```

## Automated verification (SC-006)

```powershell
cd review-bizfinder
go test ./...
go test -tags=integration ./...
go test -tags=e2e ./...
```

Must cover validation, missing `X-User-Id`, unique conflict, and listing.

## Done signal

All smoke scenarios above match expected status codes; automated suites green; OpenAPI/Swagger published with the service for gateway/frontend later.
