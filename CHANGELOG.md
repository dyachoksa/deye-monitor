# Changelog

User-visible changes follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [Semantic Versioning](https://semver.org/). Project milestones are not published releases.

## [Unreleased]

### Added

- Live SG05LP3 grid status in both clients using register 552 bit 2 and phase voltages. GNOME can notify on confirmed outages, voltage return before reconnection and reconnection. Notifications default off; previously enabled preferences now apply to live events. No extra reads.
- Optional [passive relay recording](docs/user-bundle.md#passive-relay-comparison-optional-foreground-only) for live SG05LP3 monitoring. `--record-relays` records grid and GEN bit changes with phase voltages locally, without extra requests or changes to grid decisions or notifications.

- Live SG05LP3 snapshots now include L1–L3 load, grid frequency, and battery temperature, voltage and current. Both clients use the same readings. Temperature shares the voltage and SOC request. The expanded exchange poll adds one FC03 request per alternating pair; the polling interval is unchanged.

- A Linux x86-64 [per-user bundle](docs/user-bundle.md) with the CLI, daemon, optional GNOME Shell 51 extension, optional systemd user service, licenses and SHA-256 checksums. The installer requires Python 3.12+; running the binaries does not require Python or Go.
- Set the logger address in [GNOME Preferences](docs/gnome-shell-extension.md#preferences-and-notifications) without starting the daemon. A saved address takes priority on the next live start. Existing `DEYE_LOGGER_IPV4` setups still work when no preference is saved.
- Separate [simulation and live service examples](docs/user-bundle.md#persistent-user-service). Neither is installed or enabled automatically. The logger address belongs in a private user file, not in the bundle.
- `deye-monitord --version` and `deye-monitor --version` report the local build without starting monitoring. The packaged extension identifies the same version and revision.

- GNOME Preferences → Menu has separate switches for solar generation and grid export. Both are off by default. They affect display only.

### Changed

- The Shell menu now shows one localized **Last updated at** time instead of individual ages and the technical snapshot section. Expired and rejected fields remain marked; detailed ages are still available in the CLI.

- `deye-monitor version` now includes the development target, platform and revision instead of a single version token. Scripts should use [CLI JSON schema 1](docs/cli-json.md) for telemetry. The [Monitor1 and Simulation1 interfaces](docs/dbus-api.md) are unchanged.
- `make preview` now writes to `.build/preview/` instead of `.build/0.8.0-preview/`. `make bundle` writes the distribution archive and checksum to `.build/dist/`.

### Fixed

- GNOME no longer reports partial data solely because the live SG05LP3 source omits unsupported readings or has no positive import. Missing required readings, expired data and communication loss still have distinct indications.

### Migration from the 0.8.0 development layout

Stop monitoring and review login startup before replacing files. [Back up manual copies](docs/user-bundle.md#upgrade-and-rollback) rather than overwriting them. Preserve private configuration and use only one source override. The extension UUID, settings schema and preferences are unchanged. Keep the exact verified bundle for removal or rollback.

The [hardware limitations](docs/hardware-validation.md) still apply: live SG05LP3 monitoring is opt-in and read-only. The relay mapping is corroborated on one installation, not all firmware variants. A lost logger connection is not a grid outage.
