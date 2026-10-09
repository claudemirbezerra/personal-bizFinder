SHELL := /bin/bash
MIGRATIONS_PATH := infra/migrate/migrations
COMPOSE := docker compose --env-file ../.env
# .env no Windows costuma vir com CRLF; o \r quebra usuário, senha e DATABASE_URL.
LOAD_ENV = envfile=$$(mktemp); sed 's/\r$$//' .env > "$$envfile"; set -a; . "$$envfile"; set +a; rm -f "$$envfile"

.PHONY: migrate-create
migration:
	@migrate create -seq -ext sql -dir $(MIGRATIONS_PATH) $(filter-out $@,$(MAKECMDGOALS))

.PHONY: migrate-up
migrate-up:
	@$(LOAD_ENV); migrate -path $(MIGRATIONS_PATH) -database "$$DATABASE_URL" up

.PHONY: migrate-down
migrate-down:
	@$(LOAD_ENV); migrate -path $(MIGRATIONS_PATH) -database "$$DATABASE_URL" down

.PHONY: migrate-force
migrate-force:
	@if [ -z "$(VERSION)" ]; then echo "Usage: make migrate-force VERSION=<n>"; exit 1; fi
	@$(LOAD_ENV); migrate -path $(MIGRATIONS_PATH) -database "$$DATABASE_URL" force $(VERSION)

.PHONY: build dependencies
deps/up:
	@cd infra && $(COMPOSE) up --build -d --wait
	@$(MAKE) migrate-up

.PHONY: deps/down
deps/down:
	@cd infra && $(COMPOSE) down -v

run/business:
	@$(LOAD_ENV); cd business-yelp && go run main.go api

.PHONY: test/integration
test/integration:
	@cd business-yelp && go test -tags=integration ./internal/repository/postgres/ -count=1

.PHONY: test/e2e
test/e2e:
	@cd business-yelp && go test -tags=e2e ./internal/business/ -run TestE2E -count=1

# Extra goal is the migration name: make migration create_reviews
%:
	@: