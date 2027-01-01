REGISTRY     ?= http://localhost:8080
UI_URL       ?= http://localhost:3000
DEMO_PKG     ?= examples/demo/greeting
CONSUMER_PKG ?= examples/demo/hello-service
PSR          := $(CURDIR)/bin/psr
DEMO_NAME    := $(shell sed -n 's/^name *= *"\(.*\)"/\1/p' $(DEMO_PKG)/psr.toml)
DEMO_VERSION := $(shell sed -n 's/^version *= *"\(.*\)"/\1/p' $(DEMO_PKG)/psr.toml)

# Integration tests run against a throwaway registry on its own port and compose project.
INTEGRATION_PORT    ?= 18080
INTEGRATION_URL     := http://localhost:$(INTEGRATION_PORT)
INTEGRATION_COMPOSE := PSR_INTEGRATION_PORT=$(INTEGRATION_PORT) docker compose -p psr-integration -f docker-compose.integration.yml

# wait_healthy NAME URL COMPOSE: poll URL/healthz for up to 30s, dumping NAME's logs on timeout.
define wait_healthy
	printf 'waiting for %s at %s' $(1) $(2); \
	ok=; for i in $$(seq 1 30); do \
		curl -fs $(2)/healthz >/dev/null && { echo ' ready'; ok=1; break; }; \
		printf '.'; sleep 1; \
	done; \
	[ -n "$$ok" ] || { echo ' timed out'; $(3) logs $(1); false; }
endef

# protoc-gen-go is installed into ./bin at the same version the CLI depends on.
PROTOC_GEN_GO_VERSION := v1.36.11

# Keep the demo's package cache inside the repo so it's easy to inspect and clean.
export PSR_CACHE_DIR := $(CURDIR)/.psr-cache

.PHONY: help up down reset logs cli tools publish ensure-published list demo demo-build demo-clean ui-install ui-dev ui-test test integration-test integration-down

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-17s %s\n", $$1, $$2}'

up: ## Build and start the registry and UI, waiting until both are healthy
	docker compose up -d --build
	@$(call wait_healthy,registry,$(REGISTRY),docker compose)
	@$(call wait_healthy,ui,$(UI_URL),docker compose)
	@echo "UI: $(UI_URL)"

down: ## Stop the registry and UI (published packages are kept)
	docker compose down

reset: ## Stop everything and delete all published packages
	docker compose down -v

logs: ## Tail registry and UI logs
	docker compose logs -f

cli: ## Build the psr CLI into ./bin
	cd cli && go build -o $(PSR) ./cmd/psr

publish: cli ## Publish the demo package to the registry
	cd $(DEMO_PKG) && $(PSR) publish --registry $(REGISTRY)

tools: ## Install protoc-gen-go into ./bin (needed by psr build)
	GOBIN=$(CURDIR)/bin go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)

ensure-published: cli # Publish the demo package unless that version is already in the registry
	@if curl -fsS -o /dev/null $(REGISTRY)/v1/packages/$(DEMO_NAME)/versions/$(DEMO_VERSION) 2>/dev/null; then \
		echo "$(DEMO_NAME)@$(DEMO_VERSION) already published"; \
	else \
		$(MAKE) --no-print-directory publish; \
	fi

list: ## List packages (latest version, version count, last published)
	@curl -fsS $(REGISTRY)/v1/packages

demo: up publish list ## Start the registry, publish the demo package and list it

demo-build: up ensure-published cli tools ## Build a local contract that imports a registry package
	cd $(CONSUMER_PKG) && PATH="$(CURDIR)/bin:$$PATH" $(PSR) build --registry $(REGISTRY)
	@echo "generated files:"; find $(CONSUMER_PKG)/gen -type f | sed 's/^/  /'

demo-clean: cli ## Remove the demo's package cache and generated code
	cd $(CONSUMER_PKG) && $(PSR) clean

ui-install: # Install UI dependencies if missing
	@[ -d ui/node_modules ] || (cd ui && npm ci)

ui-dev: ui-install ## Run the UI dev server (hot reload) against the local registry
	cd ui && PSR_REGISTRY=$(REGISTRY) npm run dev

ui-test: ui-install ## Lint, typecheck and test the UI
	cd ui && npm run lint && npm run typecheck && npm run format:check && npm test

test: ui-test ## Run CLI, registry and UI tests
	cd cli && go test ./...
	cd registry && go test ./...

integration-test: ## Run API integration tests against a throwaway registry (KEEP=1 leaves it running)
	$(INTEGRATION_COMPOSE) up -d --build
	@{ $(call wait_healthy,registry,$(INTEGRATION_URL),$(INTEGRATION_COMPOSE)); } || { $(INTEGRATION_COMPOSE) down -v; exit 1; }
	@status=0; \
	(cd tests/integration && PSR_INTEGRATION_URL=$(INTEGRATION_URL) go test -count=1 -v ./...) || status=$$?; \
	if [ $$status -ne 0 ]; then echo "--- registry logs"; $(INTEGRATION_COMPOSE) logs registry; fi; \
	if [ -n "$(KEEP)" ]; then \
		echo "KEEP set: registry left running at $(INTEGRATION_URL); run 'make integration-down' to remove it"; \
	else \
		$(INTEGRATION_COMPOSE) down -v; \
	fi; \
	exit $$status

integration-down: ## Remove the integration test registry
	$(INTEGRATION_COMPOSE) down -v
