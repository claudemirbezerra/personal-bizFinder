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
TAG ?= local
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

# Loads the one TAG into minikube. Builds use IMAGE_TAG, so this target sets it
# from TAG. Empty chart image.registry is the only path that runs this.
# Does not log in, call AWS, or push to ghcr.io.
.PHONY: k8s/load
k8s/load: IMAGE_TAG = $(TAG)
k8s/load: docker/build-business docker/build-review docker/build-migrate
	minikube image load business:$(TAG)
	minikube image load review:$(TAG)
	minikube image load migrate:$(TAG)

# Chart image.registry. Empty loads the three local tags. A non-empty value
# (for example ghcr.io/<owner>) skips the load and is passed to Helm.
K8S_REGISTRY ?=

ifeq ($(K8S_REGISTRY),)
k8s/deploy: k8s/load
endif

# First install waits for Postgres before any app pod exists. A later deploy skips
# that call: rendering apps=false again would delete the serving Deployments.
# Does not log in to a registry and does not call AWS.
# Helm's comma escape is built at runtime: a backslash written in the recipe is
# eaten once when Windows make wraps it in sh -c "...".
.PHONY: k8s/deploy
k8s/deploy:
	@$(LOAD_ENV); \
	if [ -z "$${POSTGRES_USER}" ] || [ -z "$${POSTGRES_PASSWORD}" ] || [ -z "$${POSTGRES_DB}" ] || [ -z "$${KC_BOOTSTRAP_ADMIN_USERNAME}" ] || [ -z "$${KC_BOOTSTRAP_ADMIN_PASSWORD}" ]; then \
		echo "k8s/deploy requires POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB, KC_BOOTSTRAP_ADMIN_USERNAME, and KC_BOOTSTRAP_ADMIN_PASSWORD in .env" >&2; \
		exit 1; \
	fi; \
	set -euo pipefail; \
	helm_escape() { \
		value="$$1"; \
		slash=$$(awk 'BEGIN{printf "%c", 92}'); \
		value=$${value//"$$slash"/"$$slash$$slash"}; \
		value=$${value//,/$$slash,}; \
		printf '%s' "$$value"; \
	}; \
	pg_user=$$(helm_escape "$$POSTGRES_USER"); \
	pg_password=$$(helm_escape "$$POSTGRES_PASSWORD"); \
	pg_db=$$(helm_escape "$$POSTGRES_DB"); \
	kc_user=$$(helm_escape "$$KC_BOOTSTRAP_ADMIN_USERNAME"); \
	kc_password=$$(helm_escape "$$KC_BOOTSTRAP_ADMIN_PASSWORD"); \
	kong_sum=$$(sha256sum infra/kong/kong.yml | awk '{print $$1}'); \
	fail_set=""; \
	if [ "$(JOBS_FAIL_MIGRATION)" = "true" ]; then \
		fail_set="--set jobs.failMigration=true"; \
	fi; \
	registry_set=""; \
	if [ -n "$(K8S_REGISTRY)" ]; then \
		registry_set="--set-string image.registry=$(K8S_REGISTRY)"; \
	fi; \
	kubectl create namespace bizfinder --dry-run=client -o yaml | kubectl apply -f -; \
	kubectl create configmap kong-declarative --namespace bizfinder --from-file=infra/kong/kong.yml --dry-run=client -o yaml | kubectl apply -f -; \
	kubectl create configmap keycloak-realm --namespace bizfinder --from-file=infra/keycloak/bizfinder-realm.json --dry-run=client -o yaml | kubectl apply -f -; \
	if ! helm status bizfinder --namespace bizfinder >/dev/null 2>&1; then \
		helm upgrade --install bizfinder infra/k8s/bizfinder --namespace bizfinder --create-namespace \
			--set workloads.apps=false \
			--set-string secrets.postgresUser="$$pg_user" \
			--set-string secrets.postgresPassword="$$pg_password" \
			--set-string secrets.postgresDb="$$pg_db" \
			--set-string secrets.kcBootstrapAdminUsername="$$kc_user" \
			--set-string secrets.kcBootstrapAdminPassword="$$kc_password" \
			--wait --timeout 15m; \
	fi; \
	kubectl rollout status statefulset/db --namespace bizfinder --timeout=15m; \
	helm upgrade --install bizfinder infra/k8s/bizfinder --namespace bizfinder --create-namespace \
		--set workloads.apps=true \
		--set-string image.tag="$(TAG)" \
		--set-string kong.configChecksum="$$kong_sum" \
		--set-string secrets.postgresUser="$$pg_user" \
		--set-string secrets.postgresPassword="$$pg_password" \
		--set-string secrets.postgresDb="$$pg_db" \
		--set-string secrets.kcBootstrapAdminUsername="$$kc_user" \
		--set-string secrets.kcBootstrapAdminPassword="$$kc_password" \
		$$fail_set \
		$$registry_set \
		--wait --timeout 15m

# Clears a dirty schema_migrations row with the migrate image already loaded
# in the cluster. Updates that table only: no DROP DATABASE and no namespace delete.
.PHONY: k8s/migrate-force
k8s/migrate-force:
	@if [ -z "$(VERSION)" ]; then echo "Usage: make k8s/migrate-force VERSION=<n> [TAG=<revision>]"; exit 1; fi
	@case "$(VERSION)" in \
		*[!0-9]*) echo "VERSION must be a non-negative integer"; exit 1 ;; \
	esac
	@kubectl delete pod migrate-force --namespace bizfinder --ignore-not-found
	@kubectl run migrate-force \
		--namespace bizfinder \
		--restart=Never \
		--image="migrate:$(TAG)" \
		--image-pull-policy=IfNotPresent \
		--rm \
		--attach \
		--overrides='{"spec":{"containers":[{"name":"migrate-force","image":"migrate:$(TAG)","imagePullPolicy":"IfNotPresent","command":["/bin/sh","-c","migrate -path /migrations -database \"$$DATABASE_URL\" force $(VERSION)"],"env":[{"name":"DATABASE_URL","valueFrom":{"secretKeyRef":{"name":"bizfinder-env","key":"DATABASE_URL"}}}]}]}}'

# Extra goal is the migration name: make migration create_reviews
%:
	@:
