# Deye Monitor

Deye Monitor is a local, read-only monitoring project for Deye hybrid inverters on Linux. The goal is to show current load power, grid connection status, and battery charge in the GNOME top bar and the terminal without relying on a cloud service.

**Status: Early development.** The first target is the Deye SUN-12K-SG05LP3-EU with GNOME Shell 51.2. Modbus TCP access through the Wi-Fi logger still needs hardware validation.

## Planned components

- **GNOME Shell extension** shows live readings and distinguishes a grid outage from a lost connection to the logger.
- **`deye-monitor`** displays readings and diagnostics in the terminal.
- **`deye-monitord`** collects measurements in Go and shares them with both clients over D-Bus.
- **Built-in simulator** replays outages, grid recovery, and communication failures without an inverter.

See the [architecture overview](docs/deye-monitor-architecture.md) for the data flow and simulation scenarios.

## Project resources

- [Roadmap](docs/roadmap.md) — milestones and acceptance criteria
- [Development guidelines](docs/development-guidelines.md) — engineering and testing practices
- [Contributing](CONTRIBUTING.md) — how to propose and verify changes

Released under the [MIT License](LICENSE).
