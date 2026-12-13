# Deye Monitor

Deye Monitor is a local, read-only monitoring project for Deye hybrid inverters on Linux. The goal is to show current load power, grid connection status, and battery charge in the GNOME top bar and the terminal without relying on a cloud service.

**Status: Early development.** The first target is the Deye SUN-12K-SG05LP3-EU with GNOME Shell 51.2. Modbus TCP access through the Wi-Fi logger still needs hardware validation.

## Run the simulator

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

## Planned components

- **GNOME Shell extension** shows live readings and distinguishes a grid outage from a lost connection to the logger.
- **`deye-monitor`** displays readings and diagnostics in the terminal.
- **`deye-monitord`** collects measurements in Go and shares them with both clients over D-Bus.
- **Service integration for the simulator** will expose playback controls to both clients.

See the [architecture overview](docs/deye-monitor-architecture.md) for the data flow and simulation scenarios.

## Project resources

- [Roadmap](docs/roadmap.md) — milestones and acceptance criteria
- [Development guidelines](docs/development-guidelines.md) — engineering and testing practices
- [Contributing](CONTRIBUTING.md) — how to propose and verify changes

Released under the [MIT License](LICENSE).
