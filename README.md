# Deye Monitor

Deye Monitor is a local, read-only monitoring project for Deye hybrid inverters on Linux. The goal is to show current load power, grid connection status, and battery charge in the GNOME top bar and the terminal without relying on a cloud service.

**0.9.0-dev — per-user packaging and stabilization.** See the [bundle guide](docs/user-bundle.md) and [unreleased changes and migration notes](CHANGELOG.md). This is not a production release.

**Live monitoring has limited hardware validation.** The [opt-in daemon source](docs/daemon.md#live-monitoring) targets one SUN-12K-SG05LP3-EU installation. Only the daemon reads the local logger. Both clients show total and per-phase load, grid phase voltages and frequency, battery SOC, temperature, voltage, signed current and power direction, plus positive import when available. See the [additional measurement comparison](docs/hardware-validation.md#additional-measurement-comparison-2026-12-18). The daemon evaluates live grid state from [the grid relay and phase voltages](docs/hardware-validation.md#natural-grid-loss-2026-12-18). GNOME can notify on confirmed changes if enabled. During a [physical suspend check](docs/hardware-validation.md#post-wake-network-recovery-2026-12-18), the daemon cleared old readings after wake and recovered from an unreachable network on the first scheduled retry.

## Monitor from the terminal

Start offline. The daemon requires an explicit source; simulation never contacts a logger. With Go 1.27.5 or newer, run in a user session:

```sh
go run ./cmd/deye-monitord --simulate reference
```

In another terminal on the same bus:

```sh
go run ./cmd/deye-monitor
go run ./cmd/deye-monitor status --verbose
go run ./cmd/deye-monitor watch --json
```

`make build` produces `.build/deye-monitor` and `.build/deye-monitord`. The [CLI guide](docs/cli.md) covers diagnostics, manual simulation controls and following updates, including [JSON and NDJSON](docs/cli-json.md). The CLI never polls hardware or starts a source.

See the [daemon guide](docs/daemon.md) for playback, private-bus tests and optional systemd user installation, and the [D-Bus API](docs/dbus-api.md) for monitoring and controls. The first build can download Go dependencies. There is no selectable production profile.

## Per-user development bundle

**0.9.0-dev is for the current user only.** `make bundle` produces a Linux amd64 `.tar.gz` and companion SHA-256 file in `.build/dist/`. The archive includes both binaries, an unconfigured systemd **user** unit, an optional GNOME Shell 51 ZIP, licenses and [setup instructions](docs/user-bundle.md). Building never installs, enables a service or contacts the logger. No Go toolchain is needed to run the binaries.

The [per-user installer](docs/user-bundle.md#optional-per-user-placement) handles binaries and optional components. Keep the verified bundle for removal and back up manual installations before upgrading. The [persistent user service guide](docs/user-bundle.md#persistent-user-service) explains how to choose one source, keep the logger address private and switch modes safely. Neither example is activated by installation.

Use `make check-bundle` to rebuild and inspect the archive. `make test-bundle` also exercises installation, rollback and removal in disposable directories and runs the extracted CLI, daemon and extension modules in a temporary user environment on a private D-Bus session. It uses simulation only. See [build requirements](CONTRIBUTING.md#build-the-user-bundle). Check the version without D-Bus using `deye-monitor version` or `deye-monitord --version`.

## First local preview

`make preview` builds loose development binaries and the GNOME Shell 51 ZIP in `.build/preview/`. It requires Go, `gnome-extensions`, `glib-compile-schemas` and `msgfmt`. It does not install anything or start monitoring. Run the following commands in separate terminals on the same session bus:

```sh
.build/preview/deye-monitord --simulate reference
```

```sh
.build/preview/deye-monitor watch --json
```

The reference scenario simulates an outage and recovery. `SIM:reference` is not a reading from your inverter. Stop each process with Ctrl+C. See the [validation record](docs/hardware-validation.md#first-local-preview) for the remaining hardware limits.

## Run the simulator without D-Bus

The 0.1.0 foundation includes a telemetry processor and 15 deterministic scenarios. With Go 1.27.5 or newer, run from the repository root:

```sh
go build ./...
go test ./...
go run ./tools/sim reference
```

The development tool prints `SIM` snapshots without waiting for real time. Watch the grid state change before each confirmed transition, then see the measurements expire during communication loss. No inverter, network, credentials or desktop session are required.

With GNU Make, run `make` to list development commands, or try:

```sh
make check                     # Check formatting, vet and test
make sim-list                  # List scenarios
make sim                       # Replay the reference scenario
make sim SCENARIO=phase-loss   # Inspect a single-phase loss
```

See the [simulator guide](docs/simulator.md) for scenarios, controls and measurement conventions, and [Contributing](CONTRIBUTING.md) for all checks.

## Monitor from GNOME Shell 51.2

The [native extension](docs/gnome-shell-extension.md) shows grid or communication status, inverter-visible load, battery level and direction, plus a `SIM` badge during playback. Open the menu for phase readings, power flows and measurement quality. Run `make extension-resources` before copying the extension to compile its settings and Ukrainian translations. The low-charge indicator defaults to 15%. A lost link is not a grid outage. The extension reads the same snapshots directly over D-Bus, without the CLI, and never starts the daemon.

Open **Deye Monitor → Preferences** in GNOME Extensions, even without the daemon. Under **Live Monitoring**, save the logger’s private IPv4 address. This takes priority over `DEYE_LOGGER_IPV4` on the next explicit live start. Clear and save to use the environment again. Saving never starts monitoring.

The menu shows one **Last updated at** time. Under **Preferences → Menu**, choose whether to show solar generation and grid export. Both default off; showing a row does not enable acquisition. Battery charge and arrows default on. Grid notifications default **off**; simulation also requires **Allow SIM notifications**. With both enabled, the reference replay reports outage, voltage with an open relay, then reconnection. Neither lost telemetry nor a low battery sends a notification. [Settings and alert rules](docs/gnome-shell-extension.md#preferences-and-notifications) include upgrade and reset instructions.

See the guide for optional per-user installation, removal and side-by-side verification. `make check-extension` runs GJS and private-bus comparisons. `make review-shell` exercises an isolated Shell with virtual displays on supported development hosts. Neither installs the extension on your desktop.

The [read-only Modbus TCP adapter](docs/modbus-tcp-adapter.md) uses fixed FC03 reads, not discovery or control commands. The [hardware record](docs/hardware-validation.md) distinguishes historical display comparisons from offline tests. No previous approval carries forward.

See the [architecture overview](docs/deye-monitor-architecture.md) for the data flow and simulation scenarios.

## Project resources

- [Roadmap](docs/roadmap.md) — milestones and acceptance criteria
- [Development guidelines](docs/development-guidelines.md) — engineering and testing practices
- [Contributing](CONTRIBUTING.md) — how to propose and verify changes

Released under the [MIT License](LICENSE).
