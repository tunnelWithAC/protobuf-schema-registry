REGISTRY ?= http://localhost:8080
DEMO_PKG ?= examples/demo/greeting
PSR      := $(CURDIR)/bin/psr

.PHONY: help up down reset logs cli publish list demo test

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-8s %s\n", $$1, $$2}'

up: ## Build and start the local registry, waiting until it is healthy
	docker compose up -d --build
	@printf 'waiting for registry at $(REGISTRY)'; \
	for i in $$(seq 1 30); do \
		curl -fs $(REGISTRY)/healthz >/dev/null && { echo ' ready'; exit 0; }; \
		printf '.'; sleep 1; \
	done; echo ' timed out'; docker compose logs registry; exit 1

down: ## Stop the registry (published packages are kept)
	docker compose down

reset: ## Stop the registry and delete all published packages
	docker compose down -v

logs: ## Tail registry logs
	docker compose logs -f registry

cli: ## Build the psr CLI into ./bin
	cd cli && go build -o $(PSR) ./cmd/psr

publish: cli ## Publish the demo package to the registry
	cd $(DEMO_PKG) && $(PSR) publish --registry $(REGISTRY)

list: ## List packages and versions in the registry
	@curl -fsS $(REGISTRY)/v1/packages
	@for p in $$(curl -fsS $(REGISTRY)/v1/packages | sed -n 's/^ *"\([^"]*\)",\{0,1\}$$/\1/p'); do \
		curl -fsS $(REGISTRY)/v1/packages/$$p/versions; \
	done

demo: up publish list ## Start the registry, publish the demo package and list it

test: ## Run CLI and registry tests
	cd cli && go test ./...
	cd registry && go test ./...
