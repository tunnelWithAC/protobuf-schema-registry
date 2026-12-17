REGISTRY     ?= http://localhost:8080
UI_URL       ?= http://localhost:3000
DEMO_PKG     ?= examples/demo/greeting
CONSUMER_PKG ?= examples/demo/hello-service
PSR          := $(CURDIR)/bin/psr
DEMO_NAME    := $(shell sed -n 's/^name *= *"\(.*\)"/\1/p' $(DEMO_PKG)/psr.toml)
DEMO_VERSION := $(shell sed -n 's/^version *= *"\(.*\)"/\1/p' $(DEMO_PKG)/psr.toml)

# protoc-gen-go is installed into ./bin at the same version the CLI depends on.
PROTOC_GEN_GO_VERSION := v1.36.11

# Keep the demo's package cache inside the repo so it's easy to inspect and clean.
export PSR_CACHE_DIR := $(CURDIR)/.psr-cache

.PHONY: help up down reset logs cli tools publish ensure-published list demo demo-build demo-clean ui-install ui-dev ui-test test

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-12s %s\n", $$1, $$2}'

up: ## Build and start the registry and UI, waiting until both are healthy
	docker compose up -d --build
	@for svc in "registry $(REGISTRY)" "ui $(UI_URL)"; do \
		set -- $$svc; printf 'waiting for %s at %s' $$1 $$2; \
		ok=; for i in $$(seq 1 30); do \
			curl -fs $$2/healthz >/dev/null && { echo ' ready'; ok=1; break; }; \
			printf '.'; sleep 1; \
		done; \
		[ -n "$$ok" ] || { echo ' timed out'; docker compose logs $$1; exit 1; }; \
	done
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

list: ## List packages and versions in the registry
	@curl -fsS $(REGISTRY)/v1/packages
	@for p in $$(curl -fsS $(REGISTRY)/v1/packages | sed -n 's/^ *"\([^"]*\)",\{0,1\}$$/\1/p'); do \
		curl -fsS $(REGISTRY)/v1/packages/$$p/versions; \
	done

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
