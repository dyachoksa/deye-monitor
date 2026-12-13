GO ?= go
GOFMT ?= gofmt
GOLANGCI_LINT ?= golangci-lint
sim: export SCENARIO ?= reference
export SCENARIO

.DEFAULT_GOAL := help
.PHONY: help build fmt fmt-check vet lint test test-race coverage coverage-html check sim sim-list daemon test-integration clean

help: ## Show available development commands
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  make %-16s %s\n", $$1, $$2}' Makefile

build: ## Build all Go packages
	$(GO) build ./...
	mkdir -p .build
	$(GO) build -o .build/deye-monitord ./cmd/deye-monitord

daemon: build ## Run foreground simulation with SCENARIO=reference or another name
	@.build/deye-monitord --simulate "$$SCENARIO"

test-integration: ## Run daemon tests on private session buses
	$(GO) test -tags=integration -count=1 -timeout=90s ./cmd/deye-monitord

fmt: ## Format Go sources in place
	$(GOFMT) -w .

fmt-check: ## Check formatting without changing files
	@files="$$($(GOFMT) -l .)" || exit 1; \
	if [ -n "$$files" ]; then printf 'Run make fmt to format:\n%s\n' "$$files" >&2; exit 1; fi

vet: ## Run Go vet
	$(GO) vet ./...

lint: ## Run optional golangci-lint
	@command -v "$(GOLANGCI_LINT)" >/dev/null || { echo 'Install golangci-lint or set GOLANGCI_LINT to its executable path.' >&2; exit 1; }
	"$(GOLANGCI_LINT)" run

test: ## Run unit tests
	$(GO) test ./...

test-race: ## Run unit tests with race detection
	$(GO) test -race ./...

coverage: ## Generate a coverage profile and show function coverage
	mkdir -p .build
	$(GO) test -coverprofile=.build/coverage.out ./...
	$(GO) tool cover -func=.build/coverage.out

coverage-html: coverage ## Write .build/coverage.html
	$(GO) tool cover -html=.build/coverage.out -o .build/coverage.html

check: fmt-check vet test ## Check formatting, vet and test

sim: ## Run the reference scenario or set SCENARIO=outage
	@$(GO) run ./tools/sim "$$SCENARIO"

sim-list: ## List simulation scenarios
	@$(GO) run ./tools/sim --list

clean: ## Remove generated binary and coverage files
	rm -f .build/deye-monitord .build/coverage.out .build/coverage.html .build/all.out
