SHELL := /bin/bash
MIGRATIONS_PATH := infra/migrate/migrations

.PHONY: migrate-create
migration:
	@migrate create -seq -ext sql -dir $(MIGRATIONS_PATH) $(filter-out $@,$(MAKECMDGOALS))

.PHONY: migrate-up
migrate-up:
	@set -a; . ./.env 2>/dev/null || true; set +a; \
	migrate -path $(MIGRATIONS_PATH) -database "$$DATABASE_URL" up

.PHONY: migrate-down
migrate-down:
	@set -a; . ./.env 2>/dev/null || true; set +a; \
	migrate -path $(MIGRATIONS_PATH) -database "$$DATABASE_URL" down

.PHONY: migrate-force
migrate-force:
	@if [ -z "$(VERSION)" ]; then echo "Usage: make migrate-force VERSION=<n>"; exit 1; fi
	@set -a; . ./.env 2>/dev/null || true; set +a; \
	migrate -path $(MIGRATIONS_PATH) -database "$$DATABASE_URL" force $(VERSION)

.PHONY: build dependencies
deps/up:
	@cd infra && docker compose up --build -d
	@make migrate-up

.PHONY: deps/down
deps/down:
	@cd infra && docker compose down -v

run/business:
	@set -a; . ./.env 2>/dev/null || true; set +a; \
	cd business-yelp && go run main.go api

# Extra goal is the migration name: make migration create_reviews
%:
	@: