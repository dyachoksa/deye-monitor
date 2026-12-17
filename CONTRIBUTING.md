# Contributing to Deye Monitor

Start with the [architecture](docs/deye-monitor-architecture.md) and [roadmap](docs/roadmap.md). The [foundation plan](docs/plans/0.1.0-foundation-and-simulator.md) explains the Go module and package boundaries.

## Build and verify

Use Go 1.27.5 or newer. The [daemon plan](docs/plans/0.2.0-daemon-and-dbus.md) explains the session transport dependency (`godbus/dbus/v5`, plus indirect `x/sys`). The initial Go module download may need network access. On Linux, the race detector also needs a supported architecture, cgo and a C compiler. GNU Make is optional. From the repository root, run `make` for help. A typical workflow is:

```sh
make fmt            # Format Go files in place
make check          # Non-mutating formatting check, vet and tests
make build          # Build both commands in .build/
make cli ARGS="status --json"  # With a running daemon
make test-race
make test-integration-race
make test-integration # Requires dbus-daemon and local Unix sockets
make coverage-html  # Print coverage and write .build/coverage.html
make sim SCENARIO=outage
```

`make coverage` generates `.build/coverage.out` and prints function coverage without generating HTML. `make clean` removes the generated coverage files and both executables. Default tests and coverage exclude the `integration` build tag. Run [private-bus tests](docs/daemon.md#verify-without-a-desktop-or-inverter) separately for daemon and client changes; the test harness starts its own buses and does not need a desktop session. `make lint` requires a separately installed `golangci-lint` and is not part of `make check`. Override `GO`, `GOFMT` or `GOLANGCI_LINT` to select a different executable.

Without Make, use the Go tools directly:

```sh
gofmt -l .
go build ./...
go test ./...
go test -race ./...
go test -race -tags=integration -count=1 -timeout=90s ./...
go vet ./...
go vet -tags=integration ./...
go mod verify
mkdir -p .build
go build -o .build/ ./cmd/...
go run ./cmd/deye-monitor --help
go test -coverprofile=.build/coverage.out ./...
go tool cover -func=.build/coverage.out
# Include the private-bus path and count only project packages:
go test -tags=integration -count=1 -timeout=90s -coverpkg=sdyachok.dev/deye-monitor/... -coverprofile=.build/all.out ./...
go tool cover -func=.build/all.out
go run ./tools/sim reference
```

`gofmt -l` should print nothing. Use `gofmt -w` on changed Go files. No golangci-lint version or configuration has been selected. Tests need no hardware or external network. [Modbus tests](docs/modbus-tcp-adapter.md) use controlled time and handwritten frames; integration tests also require loopback TCP and private buses. Run `go test -race -count=20 -timeout=60s ./internal/modbus` and `make test-integration`. Keep synthetic profiles in `_test.go`, never in the daemon command. Cite model and revision evidence before proposing production ranges; do not submit private captures. See the [simulator guide](docs/simulator.md) for focused checks.

The [client plan](docs/plans/0.3.0-command-line-client.md) explains the protocol split. Test the production command and complete reference on temporary buses with `go test -tags=integration -count=1 -timeout=90s -run '^TestCommandLine$' ./cmd/deye-monitor`. Repeat the [ordering and lifecycle tests](internal/client/integration_test.go) with `go test -race -tags=integration -count=5 -timeout=90s ./internal/client ./cmd/deye-monitor`. The command tests compile both binaries into a temporary directory. They exercise `cli.Run` in-process as well: ordinary Go coverage does not count code executed only in child binaries.

## Verify GNOME Shell changes

Follow the [extension plan](docs/plans/0.4.0-gnome-shell-extension.md), [panel refinement](docs/plans/0.5.1-panel-refinement.md), [notification plan](docs/plans/0.6.0-notifications-and-preferences.md) and [verification guide](docs/gnome-shell-extension.md#verify-without-touching-your-desktop). Go-only checks intentionally require neither GJS nor a graphical session. For extension or Monitor1 changes **also** run:

```sh
export DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent
export GOPROXY=off GOCACHE="$PWD/.build/go-cache" # with dependencies already cached
make check-extension  # gettext, memory settings, recording sink and private buses
go vet -tags=integration,extension ./...
go test -race -tags=integration,extension -count=1 -timeout=90s ./...
make review-shell     # isolated 51.2 virtual monitors; inspect captures and logs
```

`make extension-resources` needs `glib-compile-schemas` and `msgfmt`. `make test-extension` also needs `xgettext` and `msgcmp`. Test category gates and ordering with the recording sink, not a live desktop. Inspect native SIM banners and GTK preferences, including keyboard reset and persistence in the review's disposable keyfile backend. Keep English gettext calls and `extension/po/uk.po` in sync. Commit the source schema and catalog, not compiled resources. The extra `integration,extension` tags keep GJS independent of Go-only integration runs. The guide lists prerequisites, direct commands and a disposable VM alternative for host layouts without Bubblewrap support. Missing tools or a skipped visual inspection are not passes. Go coverage does not measure GJS or Shell. Keep captures under `.build/`, not in the installed extension.

## Propose a change

1. Describe the problem and the behavior you expect. Discuss changes to the telemetry model, D-Bus interface or hardware access before implementing them.
2. Keep each branch focused on one change. Follow the [development guidelines](docs/development-guidelines.md) and update any documentation affected by the change.
3. Run the relevant checks. For a bug fix, include a regression test or a reproducible simulator scenario when possible.
4. In the pull request, describe the user-visible result, checks run and any remaining uncertainty. For UI changes, include a screenshot when practical. Distinguish simulated results from observations on a physical inverter.

## Report a problem

Include the component, version, steps to reproduce, expected result and actual result. For telemetry issues, specify whether the source was simulated or live. Include the scenario or the inverter model and logger firmware when relevant.

Remove credentials, serial numbers, local addresses and personal information from logs, screenshots and sample data before sharing them.

## Commits and releases

Use [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/) with a concise English summary. An optional scope identifies the component.

- `feat(simulator): add a grid recovery scenario`
- `fix(daemon): expire stale phase readings independently`
- `docs(cli): explain how to follow live readings`

Flag breaking changes with an exclamation mark after the type or scope, or a `BREAKING CHANGE:` footer. Describe the migration in the pull request.

Use [Semantic Versioning](https://semver.org/) for releases. Before the first release, create a changelog following [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Summarize changes that matter to users and document any compatibility impact.
