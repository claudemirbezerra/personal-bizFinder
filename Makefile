SHELL := /bin/bash
MIGRATIONS_PATH := infra/migrate/migrations
COMPOSE := docker compose --env-file ../.env
# .env on Windows often has CRLF; the \r breaks user, password and DATABASE_URL.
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

# Starts the everyday stack plus the cdc profile (Kafka, Connect, register).
# Does not change deps/up — Kafka and Connect stay off unless this target is used.
.PHONY: deps/cdc
deps/cdc:
	@cd infra && $(COMPOSE) --profile cdc up --build -d --wait

# Starts Postgres, Redis, and Elasticsearch, applies migrations, then the gateway
# profile (Keycloak, Kong, business, review). deps/up itself stays without the profile.
.PHONY: gateway/up
gateway/up:
	@$(MAKE) deps/up
	@cd infra && $(COMPOSE) --profile gateway up --build -d --wait

# Stops the gateway profile and the lab containers. Named volumes stay.
# make deps/down is what deletes volumes, including keycloak_data.
.PHONY: gateway/down
gateway/down:
	@cd infra && $(COMPOSE) --profile gateway down

# Regenerates Swagger when a business-bizfinder .go file changes or is added.
# go:generate in business-bizfinder/main.go is the source of the swag command.
SWAGGER_SPEC := business-bizfinder/docs/docs.go
SWAGGER_SOURCES := $(filter-out %_test.go business-bizfinder/docs/%,$(wildcard \
	business-bizfinder/*.go \
	business-bizfinder/*/*.go \
	business-bizfinder/*/*/*.go \
	business-bizfinder/*/*/*/*.go \
	business-bizfinder/*/*/*/*/*.go))

.PHONY: docs/business
docs/business: $(SWAGGER_SPEC)

$(SWAGGER_SPEC): $(SWAGGER_SOURCES)
	@cd business-bizfinder && go generate ./...

run/business: docs/business
	@$(LOAD_ENV); cd business-bizfinder && go run main.go api

# Regenerates Swagger when a review-bizfinder .go file changes or is added.
# go:generate in review-bizfinder/main.go is the source of the swag command.
REVIEW_SWAGGER_SPEC := review-bizfinder/docs/docs.go
REVIEW_SWAGGER_SOURCES := $(filter-out %_test.go review-bizfinder/docs/%,$(wildcard \
	review-bizfinder/*.go \
	review-bizfinder/*/*.go \
	review-bizfinder/*/*/*.go \
	review-bizfinder/*/*/*/*.go \
	review-bizfinder/*/*/*/*/*.go))

.PHONY: docs/review
docs/review: $(REVIEW_SWAGGER_SPEC)

$(REVIEW_SWAGGER_SPEC): $(REVIEW_SWAGGER_SOURCES)
	@cd review-bizfinder && go generate ./...

run/review: docs/review
	@$(LOAD_ENV); cd review-bizfinder && HTTP_PORT="$${REVIEW_HTTP_PORT:-8081}" go run main.go api

.PHONY: reconcile/ranking
reconcile/ranking:
	@$(LOAD_ENV); cd review-bizfinder && go run main.go reconcile-ranking

# Rebuild index businesses from business.businesses. Search stays on the catalog
# while the index is missing. Requires Postgres, Elasticsearch, and .env.
.PHONY: reindex/search
reindex/search:
	@$(LOAD_ENV); cd business-bizfinder && go run main.go reindex-search

.PHONY: test/integration
test/integration:
	@cd business-bizfinder && go test -tags=integration ./internal/repository/postgres/ ./internal/search/ -count=1

.PHONY: test/integration-review
test/integration-review:
	@cd review-bizfinder && go test -tags=integration ./internal/ranking/ ./internal/repository/postgres/ -count=1

.PHONY: test/e2e
test/e2e:
	@cd business-bizfinder && go test -tags=e2e ./internal/business/ -run TestE2E -count=1

.PHONY: test/e2e-review
test/e2e-review:
	@cd review-bizfinder && go test -tags=e2e ./internal/review/ -run TestE2E -count=1

IMAGE_TAG ?= local
# Local rehearsal registry. publish-local is the stand-in for a successful
# default-branch publish. Skip it when checks failed. It does not log in to
# ghcr.io and it does not call AWS.
IMAGE_REGISTRY ?= localhost:5000
LOCAL_REGISTRY_NAME ?= bizfinder-local-registry

.PHONY: docker/build-business
docker/build-business:
	docker build -f business-bizfinder/Dockerfile -t business:$(IMAGE_TAG) business-bizfinder

.PHONY: docker/build-review
docker/build-review:
	docker build -f review-bizfinder/Dockerfile -t review:$(IMAGE_TAG) review-bizfinder

.PHONY: docker/build-migrate
docker/build-migrate:
	docker build -f infra/migrate/Dockerfile -t migrate:$(IMAGE_TAG) infra/migrate

.PHONY: docker/registry-up
docker/registry-up:
	-docker rm -f $(LOCAL_REGISTRY_NAME)
	docker run -d --name $(LOCAL_REGISTRY_NAME) -p 5000:5000 registry:2

.PHONY: docker/registry-down
docker/registry-down:
	docker rm -f $(LOCAL_REGISTRY_NAME)

.PHONY: docker/publish-local
docker/publish-local: docker/build-business docker/build-review docker/build-migrate
	docker tag business:$(IMAGE_TAG) $(IMAGE_REGISTRY)/business:$(IMAGE_TAG)
	docker tag review:$(IMAGE_TAG) $(IMAGE_REGISTRY)/review:$(IMAGE_TAG)
	docker tag migrate:$(IMAGE_TAG) $(IMAGE_REGISTRY)/migrate:$(IMAGE_TAG)
	docker push $(IMAGE_REGISTRY)/business:$(IMAGE_TAG)
	docker push $(IMAGE_REGISTRY)/review:$(IMAGE_TAG)
	docker push $(IMAGE_REGISTRY)/migrate:$(IMAGE_TAG)

# Extra goal is the migration name: make migration create_reviews
%:
	@:
