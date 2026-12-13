# Deye Monitor

Read [README.md](README.md) and the [architecture overview](docs/deye-monitor-architecture.md) before making changes. Follow the [development guidelines](docs/development-guidelines.md) and check the [roadmap](docs/roadmap.md) for the current scope.

- Keep inverter access local and read-only. Only `deye-monitord` communicates with the logger.
- Keep grid-state logic in the daemon. The `deye-monitor` CLI and GNOME Shell extension consume the same snapshots over D-Bus.
- Treat lost telemetry and grid outages as separate events. Never switch to simulated data automatically.
- Run relevant tests and use the simulator for hardware-independent checks. Report any unverified hardware assumptions.
- Keep changes focused. Update affected documentation and report which checks ran.

## Commit messages

Follow [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/).

Example: `fix(daemon): prevent false outage alerts after logger timeouts`
