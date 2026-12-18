GO ?= go
GOFMT ?= gofmt
GOLANGCI_LINT ?= golangci-lint
sim: export SCENARIO ?= reference
export SCENARIO

.DEFAULT_GOAL := help
.PHONY: help build fmt fmt-check vet lint test test-race coverage coverage-html check sim sim-list daemon cli test-integration test-integration-race clean
.PHONY: bundle check-bundle test-bundle measure-bundle preview extension-resources check-extension test-extension test-extension-integration review-shell

help: ## Show available development commands
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  make %-16s %s\n", $$1, $$2}' Makefile

build: ## Build all Go packages
	$(GO) build ./...
	mkdir -p .build
	$(GO) build -o .build/ ./cmd/...

PREVIEW_DIR := .build/preview

bundle: ## Build and verify a Linux amd64 per-user archive without installing
	GO="$(GO)" python3 -B tools/bundle.py

check-bundle: bundle ## Check per-user bundle contents and failure cases
	GO="$(GO)" python3 -B tools/test_bundle.py BundleTest

test-bundle: bundle ## Check archive, disposable user lifecycle and private-bus runtime
	GO="$(GO)" python3 -B tools/test_bundle.py

measure-bundle: bundle ## Measure packaged daemon resources on a disposable Linux session bus
	python3 -B tools/measure.py

preview: extension-resources ## Build a local preview and GNOME Shell bundle without installing
	mkdir -p $(PREVIEW_DIR)
	$(GO) build -trimpath -o $(PREVIEW_DIR)/ ./cmd/...
	gnome-extensions pack --force --out-dir=$(PREVIEW_DIR) \
		--extra-source=controller.js --extra-source=monitor.js --extra-source=logger.js \
		--extra-source=presentation.js --extra-source=snapshot.js \
		--extra-source=icons --podir=po extension

cli: ## Run the client, e.g. make cli ARGS="status --json"
	@$(GO) run ./cmd/deye-monitor $(ARGS)

daemon: build ## Run foreground simulation with SCENARIO=reference or another name
	@.build/deye-monitord --simulate "$$SCENARIO"

test-integration: ## Include daemon and client tests on private session buses
	$(GO) test -tags=integration -count=1 -timeout=90s ./...

test-integration-race: ## Include private-bus tests under the race detector
	$(GO) test -race -tags=integration -count=1 -timeout=90s ./...

extension-resources: ## Compile local extension settings and Ukrainian translations
	glib-compile-schemas --strict extension/schemas
	mkdir -p extension/locale/uk/LC_MESSAGES
	msgfmt --check -o extension/locale/uk/LC_MESSAGES/deye-monitor.mo extension/po/uk.po

check-extension: extension-resources test-extension test-extension-integration ## Run both headless extension suites (not Shell)

test-extension: extension-resources ## Check metadata, decoding, presentation and lifecycle with GJS
	@command -v gjs >/dev/null || { echo 'Install GJS to test the extension.' >&2; exit 1; }
	mkdir -p .build
	xgettext -L JavaScript --from-code=UTF-8 -k_ -o .build/deye.pot extension/*.js
	xgettext -j --from-code=UTF-8 -o .build/deye.pot extension/schemas/*.gschema.xml
	msgcmp extension/po/uk.po .build/deye.pot
	GIO_USE_VFS=local GSETTINGS_BACKEND=memory DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent gjs -m tests/extension/unit.js

test-extension-integration: ## Compare GJS with the CLI on private buses
	$(GO) test -tags=integration,extension -count=1 -timeout=90s ./tests/extension ./internal/modbus

review-shell: extension-resources build ## Exercise isolated Shell 51.2 with Bubblewrap; inspect .build captures
	bash tests/shell/review.sh dark
	bash tests/shell/review.sh light
	bash tests/shell/review.sh contrast
	bash tests/shell/review.sh uk-dark
	bash tests/shell/review.sh uk-light
	bash tests/shell/review.sh uk-contrast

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

clean: ## Remove generated binaries, bundles, coverage files and extension resources
	rm -f .build/dist/deye-monitor-*-linux-amd64.tar.gz .build/dist/deye-monitor-*-linux-amd64.tar.gz.sha256
	rm -f $(PREVIEW_DIR)/deye-monitor $(PREVIEW_DIR)/deye-monitord $(PREVIEW_DIR)/deye-monitor@sdyachok.dev.shell-extension.zip
	rm -f extension/schemas/gschemas.compiled extension/locale/uk/LC_MESSAGES/deye-monitor.mo
	rm -f .build/deye.pot .build/deye-monitor .build/deye-monitord .build/coverage.out .build/coverage.html .build/all.out
