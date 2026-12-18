# Deye Monitor architecture

**Design proposal · 13 December 2026 · GNOME Shell 51.2**

Deye Monitor answers two questions on the GNOME top bar. How much power is the load drawing right now? Is the inverter connected to the utility grid?

One local service interprets measurements for both the desktop and the command line. This matters when the house draws power from a battery or solar panels. Grid import can fall to zero while the inverter remains connected. A logger can also stop responding while the grid is healthy. The design keeps load power, grid connection and data availability separate.

**Implementation status:** The [0.1.0 foundation](plans/0.1.0-foundation-and-simulator.md) implements the shared telemetry processor and [simulator](simulator.md). The [0.2.0 daemon](daemon.md) owns playback and publishes snapshots on the [session bus](dbus-api.md). Its systemd user unit requires explicit configuration. The [0.3.0 command-line client](cli.md) consumes those snapshots. The [0.4.0 GNOME Shell extension](gnome-shell-extension.md) presents them in the panel and menu. [0.6.0](plans/0.6.0-notifications-and-preferences.md) adds Shell notifications and native preferences. 0.8.0 adds [restricted live monitoring](daemon.md#live-monitoring); the grid decision table below does not establish live relay semantics.

## Scope

The first release monitors one Deye SUN-12K-SG05LP3-EU through its Wi-Fi logger in a single user session. Hardware access is read-only. The service keeps the latest measurements in memory and works on the local network independently of Deye Cloud. Inverter control, historical storage and cloud synchronization are outside this release.

[Packaging](user-bundle.md) is per-user only. The optional unit belongs to the systemd user manager, and the extension keeps schemas and translations inside its own user directory. Neither installation nor version reporting selects a telemetry source.

The Go client shares the wire contract (`internal/protocol`) and build identity (`internal/buildinfo`) with the service. `internal/client` tracks owner and publication order; `internal/cli` renders results and dispatches commands. The GJS extension uses the same [subscription workflow](dbus-api.md#following-snapshots-in-go-and-gjs) independently over a private Gio session connection. It does not spawn the CLI.

## Components and ownership

| Component | Responsibility |
| --- | --- |
| **deye-monitord** | Runs as the systemd user service `deye-monitord.service`. Owns the active source, polling schedule, connection recovery, state evaluation and latest snapshot. |
| **Inverter adapter** | Reads the logger. Translates device-specific addresses, scales and power directions into physical measurements. Reports partial reads and failures. |
| **Simulator** | Supplies repeatable measurements and failures in place of the inverter adapter. Exposes playback controls through the service. |
| **Session D-Bus** | Carries the current snapshot, subsequent updates and simulator controls between the service and its clients. |
| **GNOME Shell extension** | Presents the top bar and details menu using GJS. Owns the notification source and reads local display preferences. A separate GTK process edits only those extension settings. |
| **deye-monitor** | The command-line client displays or follows snapshots, explains unavailable readings and controls scenario playback in simulation mode. |

Only the service talks to the logger. Opening a menu, starting a second client or restarting the extension leaves the polling schedule unchanged. Either client can run without the other.

## From measurement to display

1. The service selects one source explicitly. The scheduler starts a read every five seconds by default, bounds the wait and prevents overlapping reads.
2. The source returns measurements and their availability for that cycle. A successful read of one field never refreshes the timestamp of another.
3. The service checks data quality, evaluates relay and phase readings together, and publishes a coherent snapshot. Each snapshot identifies the source, update sequence, measurement times, values, freshness, connection health and grid state.
4. A client subscribes to updates before requesting the latest snapshot. It discards an older reply if a newer update arrives first. Clients render the same measurements and state without interpreting device registers.
5. If the service disappears, clients show that it is unavailable. When it returns, they reset sequence tracking, subscribe again and establish a fresh baseline. A restart alone produces no grid alert.

The daemon owns one player including its processor and virtual clock. The initial and reset publications contain no measurements. Paused or completed playback does not age data. The service sequence survives scenario changes, independent of the processor sequence. A unique D-Bus owner scopes that sequence; clients must invalidate old subscriptions and in-flight replies on replacement. By default the timer waits one interval after work rather than queuing missed reads. The opt-in [paced polling constructor](daemon.md#lifecycle-and-scheduling) instead reserves an eight-second acquisition budget within a minimum ten-second start interval, with at least two seconds of rest. The live logger uses the paced schedule. Only wall-clock polling backs off; simulated failures consume frames on schedule.

The [Modbus TCP adapter](modbus-tcp-adapter.md) has no production profile. Private-bus tests select `NewPolling` instead of playback and supply a test-only decoder. After ownership, a single loop calls the same `Processor.Poll` with wall-clock observations, or `Age` during backoff. The [paced strategy](modbus-tcp-adapter.md#alternating-acquisition-plans) reads relay and phases first, alternating load and battery with grid exchange. A failed required prefix loses the cycle; complete early fields survive later failure without refreshing other readings. No Simulation1 is exported. Neither client opens a logger connection.

For live monitoring, the service owns address resolution, port, Modbus unit identifier, inverter profile, source selection and polling interval. The separate Preferences process can save a private per-user IPv4 preference. Only explicit live startup reads it, with `DEYE_LOGGER_IPV4` as a fallback when absent. The panel and CLI never need the address and it is not published over D-Bus. The extension stores presentation and notification preferences in GSettings and exposes them through a Libadwaita preferences window. Changing the display leaves acquisition uninterrupted.

## Reading the top bar

One panel button combines the SIM marker when applicable, grid or communication status, inverter-visible load in W or kW, and battery charge with a direction or low-charge marker. The configurable 15% default is a display threshold, not a daemon alarm. Icon shape and menu text convey state even without color. The details menu adds grid import or export, per-phase voltage, battery charge level and power direction, solar generation, source and measurement time.

**Load power** means the total load visible to the inverter. Calling it whole-home consumption requires confirmation that the installation measures every relevant circuit. Grid exchange remains a separate value.

**Grid connection** follows the grid relay. On the [observed SG05LP3 installation](hardware-validation.md#natural-grid-loss-2026-12-18) bit 2 of register 552 indicates grid relay closure. Bit 3 belongs to GEN/Smart Load, not grid state. Input voltages help explain an open relay. The service uses fresh, consistent evidence and avoids guessing why the inverter disconnected.

| Evidence | State shown to the user |
| --- | --- |
| Relay closed, with no conflicting evidence | Connected |
| Relay open and voltage confirmed absent on all three input phases | Grid unavailable |
| Relay open and voltage present on at least one phase | Voltage present, disconnected. The daemon reports absent phases via the optional [MissingPhaseMask](dbus-api.md); the panel shows a triangle instead of a clock and the menu names those phases. This does not change transition confirmation. |
| Relay open and voltage evidence insufficient to determine grid availability | Disconnected, cause unknown |
| Relay evidence missing or stale, or measurements contradictory | Connection unknown |

The voltage criteria and relay interpretation depend on the verified device profile. A reading of zero grid import alone never establishes an outage.

### Freshness and notifications

The proposed starting values are a five-second polling interval, a freshness limit of three missed intervals and two consecutive consistent measurements to confirm a transition for notification purposes. These values can be tuned after observing the logger.

- **Partial data.** If battery telemetry expires, the extension can still display fresh load power. A stale value becomes a dash on the panel. The menu may retain the last known value with a stale label. One timestamp shows the latest update for the menu.
- **Lost telemetry.** The service increases the delay between failed attempts and resumes normal polling on recovery. Data continues to age during retries. The extension reports communication loss separately from a power outage.
- **Recovery and resume.** After a gap or system sleep, clients wait for fresh evidence. The first valid snapshot establishes a baseline. The service cannot determine which transitions occurred during the gap.
- **Alerts.** The service confirms transitions. The extension alone submits [enabled notifications](gnome-shell-extension.md#preferences-and-notifications), at most once per online live confirmation. An owner-scoped stream consumes sequence numbers even if muted. Getters, startup races, gaps, service changes and settings redraws cannot replay a confirmation. Voltage present and the relay closing are separate events. Both notifications and SIM permission default off.

## Simulation as a first-class source

The simulator supplies phase voltages, relay position, power flows, battery state and read failures. The same scheduler, state evaluator, snapshot publisher and clients process both sources. A scenario specifies observations over time. The service derives the status that users see.

Simulation requires explicit selection. The service opens no logger connection in this mode. A hardware failure never starts simulation. Both clients visibly mark simulated readings **SIM**. Desktop alerts are disabled by default in simulation. When enabled for testing, every alert carries the same marker.

Through the service, `deye-monitor` can select, pause, step through and replay a scenario. Pausing freezes scenario time, including simulated data aging. A simulated connection failure lets time advance so the normal freshness rules take effect. Replaying a scenario resets the baseline and pending transitions.

### Reference scenario — outage, recovery and lost telemetry

| Stage | Simulated observations | Expected client behavior |
| --- | --- | --- |
| 1. Local supply | Load is 1.2 kW, grid import is zero and the relay is closed. | Show 1.2 kW and connected. |
| 2. Outage | All three input voltages disappear, the relay opens and the battery supplies the load. | Keep load visible. Display the evaluated outage immediately; only the alert waits for confirmation. |
| 3. Voltage returns | Input voltages recover while the relay remains open. | Show voltage present and disconnected. Withhold the connection alert. |
| 4. Reconnection | The relay closes and readings remain consistent. | Show connected. Send one reconnection alert if test alerts are enabled. |
| 5. Logger stops responding | No further measurements arrive while scenario time advances. | Expire stale values and show lost telemetry. Do not report a second outage. |
| 6. Logger responds again | Fresh readings show the relay closed. | Restore live values and establish a baseline without a spurious grid transition. |

Additional scenarios cover phase loss, a missing battery reading, a short read failure, battery charging and discharge, low charge, and changing solar output. Restarting the service during playback also exercises client reconnection independently of logger failures.

## Hardware validation boundary

The [installation report](hardware-validation.md#installation-report-2026-12-17) lists `DYDA_WiBLE_1.7.2`, superseding the historical `DYDA_WiBLE_1.6.2` report. One [Modbus TCP read on port 502](hardware-validation.md#approved-protocol-version-read-2026-12-17) using unit 1 returned the reported protocol version.

Before relying on live readings, compare load power, units and flow directions against the inverter display. Verify relay and phase readings during naturally observed operating states and confirm which loads the installation measures. Keep unverified states explicitly unknown.

Simulation can validate the behavior of the service and both clients before hardware access is available. Only comparison with the installed inverter can validate the register mapping and the meaning of its measurements.
