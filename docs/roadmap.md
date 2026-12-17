# Deye Monitor roadmap

**0.8.0 closed with limitations on 2026-12-18. Next: 0.9.0 — packaging and stabilization.** See the [live monitoring plan](plans/0.8.0-live-monitoring.md) and [hardware validation record](hardware-validation.md). Milestone completion is separate from publication; no release dates have been set.

## Milestones

| Target | Status | Scope | Ready when |
| --- | --- | --- | --- |
| 0.1.0 | Complete | Telemetry model and simulator | A repeatable scenario distinguishes zero import, outage, voltage recovery, relay closure and lost telemetry without hardware. |
| 0.2.0 | Complete | Go daemon, session D-Bus and systemd user service | A client can receive a snapshot, follow updates and reconnect after a service restart. Polling stops cleanly on shutdown. |
| 0.3.0 | Complete | Command-line client | The CLI displays current values, follows changes, explains unavailable data and controls simulation playback. |
| 0.4.0 | Complete | GNOME Shell extension | The top bar and menu agree with the CLI on GNOME Shell 51.2. Simulation is visible and disabling the extension releases its resources. |
| 0.5.0 | Offline verified; model profile open | Read-only Modbus TCP adapter | The adapter decodes fixture data, handles partial reads and timeouts, and connects to the same processing path as the simulator. Live compatibility remains provisional. |
| 0.5.1 | Complete | [Panel refinement](plans/0.5.1-panel-refinement.md) | One accessible button distinguishes grid and communication states, shows load and battery, names missing phases in the menu, and supports English and Ukrainian. |
| 0.6.0 | Complete | [Notifications and preferences](plans/0.6.0-notifications-and-preferences.md) | Each confirmed transition produces at most one enabled alert. Lost communication cannot trigger an outage alert. Display changes leave polling uninterrupted. |
| 0.7.0 | Closed with limitations | [Hardware validation and reliability](hardware-validation.md) | Document bounded read-only observations, offline reliability checks and [planned reopening](hardware-validation.md#approved-planned-pause-2026-12-17). Unverified hardware behavior carries into 0.8.0. |
| 0.8.0 | Closed with limitations | [Live monitoring](plans/0.8.0-live-monitoring.md) | Explicitly configured, daemon-only local reads supply verified measurements to both clients. Verify natural communication recovery and physical suspend/resume. Keep grid unknown and live grid alerts disabled until the relay is independently verified. |
| 0.9.0 | Proposed | Packaging and stabilization | Test installation, upgrades, removal, resource use and translations before a release candidate. |
| 1.0.0 | Planned | First stable release | Installation and upgrade steps are reproducible, supported hardware and limitations are documented, and the public interfaces and release checks are defined. |

## Dependencies and progress

The [0.1.0 reference test](../internal/simulator/player_test.go) verifies all six stages, transition timing, recovery without a false outage and identical replay. [Processor tests](../internal/telemetry/processor_test.go) cover partial, contradictory and expired evidence. See the [simulator guide](simulator.md) to reproduce these results offline.

The [0.2.0 daemon](daemon.md) exposes [Monitor1 and Simulation1](dbus-api.md). [Private-bus tests](../cmd/deye-monitord/integration_test.go) verify the 14-frame reference, concurrent clients, shutdown, owner loss and reconnection. [Daemon tests](../internal/daemon/service_test.go) cover virtual playback, retry aging and cancellation. The [user unit](../systemd/deye-monitord.service) requires explicit configuration. The base unit selects no source.

The [0.3.0 client](cli.md) provides status, detailed measurements, diagnostics, watch, [JSON streams](cli-json.md) and simulation controls. [End-to-end tests](../cmd/deye-monitor/integration_test.go) exercise the compiled CLI, all 15 scenarios, the full 14-frame reference and daemon restarts. [Client tests](../internal/client/integration_test.go) cover delayed replies, owner replacement, cancellation and bus recovery. See the [implementation plan](plans/0.3.0-command-line-client.md).

The [0.4.0 extension](gnome-shell-extension.md) passed [GJS fixtures](../tests/extension/unit.js) and [CLI comparisons](../tests/extension/integration_test.go) across all scenarios. [Isolated GNOME Shell 51.2 review](../tests/shell/review.sh) verified rendered states, SIM, keyboard operation and three disable/enable cycles per appearance with connection release. See [scope and remaining desktop checks](gnome-shell-extension.md#actual-shell-review) and the [plan](plans/0.4.0-gnome-shell-extension.md).

The [0.5.0 plan](plans/0.5.0-read-only-modbus-tcp-adapter.md) separates handwritten synthetic decoding, partial reads and deadline tests from loopback polling through the shared processor, private bus, CLI and GJS. All three offline checks passed. That milestone did not establish an authoritative target register map or provide live configuration. This is not a hardware compatibility claim or release.

The [reference scenario](deye-monitor-architecture.md#reference-scenario--outage-recovery-and-lost-telemetry) connects the simulator, daemon and client milestones. The approved [panel](plans/0.5.1-panel-refinement.md) remains the default. **0.6.0 evidence** (not a release):

1. **At most once:** the [recording client](../tests/extension/integration_test.go) verifies exact alerts at #4, #6 and #8, then #19, #21 and #23 on fresh replay. [GJS fixtures](../tests/extension/unit.js) reject duplicates, historical deliveries and muted categories. [Isolated Shell 51.2](gnome-shell-extension.md#actual-shell-review) rendered the three native SIM banners and the preferences window in English and Ukrainian.
2. **No false outage:** the same client stays silent on timeout, loss, expiry and first recovery, including reference #10–15. No change is reconstructed from cached values.
3. **Uninterrupted polling:** [loopback tests](../internal/modbus/extension_test.go) edit display settings between counted reads while retaining the subscription and publication. Shell updates the threshold and battery display on paused #32 without stepping.

The first hardware target is the Deye SUN-12K-SG05LP3-EU. The [version read](hardware-validation.md#approved-protocol-version-read-2026-12-17) and [2.74 kW import](hardware-validation.md#approved-grid-exchange-sample-2026-12-17) matched the display report. The [provisional decoder](modbus-tcp-adapter.md#provisional-sg05lp3-replay) and [paced schedule](../internal/daemon/paced_test.go) passed a [17-publication CLI and GJS replay](hardware-validation.md#private-bus-sg05lp3-replay) on a private bus, not a live recovery test. The [alternating core and exchange plans](modbus-tcp-adapter.md#alternating-acquisition-plans) passed offline wire and scheduler tests and a separate [33-request hardware trial](hardware-validation.md#approved-alternating-trial-2026-12-17). The [restricted integration](hardware-validation.md#restricted-integration-evidence) passed offline only. The [full-SOC discharge comparison](hardware-validation.md#approved-battery-pairs-2026-12-17) matched approximately. The [recovery rehearsal](hardware-validation.md#recovery-rehearsal-and-proposed-checks) separates a planned pause from a timeout under virtual time. The [planned hardware pause](hardware-validation.md#approved-planned-pause-2026-12-17) verified reopening and cache reset.

**0.8.0 closure:** The [live daemon option](daemon.md#live-monitoring) exposes restricted measurements only. The [bounded live observation](hardware-validation.md#bounded-live-observation-2026-12-18) verified client parity, and the [physical recovery run](hardware-validation.md#post-wake-network-recovery-2026-12-18) verified cache reset and a successful first retry without a grid event. The recording client exercised GJS logic, not native Shell rendering. Relay semantics and recovery from a logger-side timeout remain unverified.

Update a milestone when work starts, a dependency blocks it or its acceptance criteria are met. Link the relevant tests, change or release when marking work complete. Track release history separately in the changelog once releases begin.
