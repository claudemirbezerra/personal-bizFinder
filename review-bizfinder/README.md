# Review Bizfinder

Go service that creates and lists reviews for a business. Author identity on writes comes from the trusted `X-User-Id` header (no JWT parsing in-process).

## Contract

- OpenAPI source of truth for this feature: [`../specs/001-review-service/contracts/openapi.yaml`](../specs/001-review-service/contracts/openapi.yaml)
- Local validation: [`../specs/001-review-service/quickstart.md`](../specs/001-review-service/quickstart.md)
- Runtime Swagger UI (after `make run/review`): `http://localhost:8081/swagger/index.html`

Gateway and frontend consumers should treat the OpenAPI file (and the generated Swagger) as the HTTP contract. Kong/Keycloak injection of `X-User-Id` remains a later story.

## Run

From the repository root:

```powershell
make deps/up
make run/review
```

Default listen port is `8081` via `REVIEW_HTTP_PORT` in `.env.example`.

## Tests

```powershell
cd review-bizfinder
go test ./...
go test -tags=integration ./internal/repository/postgres/ -count=1
go test -tags=e2e ./internal/review/ -run TestE2E -count=1
```

Or from the repo root: `make test/integration-review`, `make test/e2e-review`.
