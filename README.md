# Deye Monitor

Deye Monitor is a local, read-only monitoring project for Deye hybrid inverters on Linux. The goal is to show current load power, grid connection status, and battery charge in the GNOME top bar and the terminal without relying on a cloud service.

**Status: Early development.** The first target is the Deye SUN-12K-SG05LP3-EU with GNOME Shell 51.2. One Modbus TCP read through the Wi-Fi logger matched the reported protocol version. The owner confirmed approximate readings after grid restoration. A [30-cycle polling trial](docs/hardware-validation.md#bounded-polling-trial-2026-12-17) succeeded, but relay mapping and live recovery remain unverified.

## Monitor from the terminal

The daemon shares simulated telemetry over the Linux session D-Bus. It requires an explicit scenario and never contacts a logger. With Go 1.27.5 or newer, run in a user session:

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

## First local preview

`make preview` builds the **simulation-only** 0.7.0-preview.1 CLI, daemon and GNOME Shell 51 bundle in `.build/0.7.0-preview.1-sim/`. It requires Go, `gnome-extensions`, `glib-compile-schemas` and `msgfmt`. It does not install anything or enable logger access. Run the following commands in separate terminals on the same session bus:

```sh
.build/0.7.0-preview.1-sim/deye-monitord --simulate reference
```

```sh
.build/0.7.0-preview.1-sim/deye-monitor watch --json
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

Open **Deye Monitor → Preferences** in GNOME Extensions, even without the daemon. Battery charge and arrows default on. Grid notifications default **off**; simulation also requires **Allow SIM notifications**. With both enabled, the reference replay reports outage, voltage with an open relay, then reconnection. Neither lost telemetry nor a low battery sends a notification. [Settings and alert rules](docs/gnome-shell-extension.md#preferences-and-notifications) include upgrade and reset instructions.

See the guide for optional per-user installation, removal and side-by-side verification. `make check-extension` runs GJS and private-bus comparisons. `make review-shell` exercises an isolated Shell with virtual displays on supported development hosts. Neither installs the extension on your desktop.

The [read-only Modbus TCP adapter](docs/modbus-tcp-adapter.md) has synthetic loopback tests and a [test-only SG05LP3 replay](docs/modbus-tcp-adapter.md#provisional-sg05lp3-replay) of sanitized measurements (`go test ./internal/modbus`, `make test-integration`). No production register map or logger option is enabled. Only simulation is selectable; fixture results are not Deye compatibility evidence. The [0.7.0 validation record](docs/hardware-validation.md) separates offline reliability results from pending inverter display comparisons.

See the [architecture overview](docs/deye-monitor-architecture.md) for the data flow and simulation scenarios.

## Project resources

- [Roadmap](docs/roadmap.md) — milestones and acceptance criteria
- [Development guidelines](docs/development-guidelines.md) — engineering and testing practices
- [Contributing](CONTRIBUTING.md) — how to propose and verify changes

Released under the [MIT License](LICENSE).
