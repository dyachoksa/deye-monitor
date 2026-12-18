# deye-monitor command-line client

`deye-monitor` reads the same [session D-Bus snapshots](dbus-api.md) as the [GNOME Shell extension](gnome-shell-extension.md#manual-comparison-in-the-test-session). Only `deye-monitord` runs playback and evaluates measurements. With [live monitoring](daemon.md#live-monitoring), expect `LIVE:SG05LP3`, unknown grid and no simulation controls. Communication loss is not an outage. The examples below use simulation and need no hardware. No command starts the service or substitutes another data source.

## Start here

Use Linux, Go 1.27.5 or newer and a user bus with `DBUS_SESSION_BUS_ADDRESS` set to a local `unix:path=` or `unix:abstract=` address. Building may download Go modules. In the repository root:

```sh
make build
# Or, without Make:
mkdir -p .build
go build -o .build/ ./cmd/...
```

Start `.build/deye-monitord --simulate reference` in one terminal. In a second terminal on the same bus run `.build/deye-monitor` or `.build/deye-monitor watch`. For a private bus, first run `dbus-run-session -- bash` and run both programs inside that shell, backgrounding the daemon with `&`. Use `go run ./cmd/deye-monitor status` or `make cli ARGS="status"` during development; use the binary for reliable exit codes. See [manual verification](#manual-verification) for exact stepping.

## Commands

```text
deye-monitor                         same as status
deye-monitor status [--verbose | --json]
deye-monitor watch [--verbose | --json] [--count N]
deye-monitor diagnostics [--json]
deye-monitor sim list [--json]
deye-monitor sim status [--json]
deye-monitor sim select NAME
deye-monitor sim play
deye-monitor sim pause
deye-monitor sim step
deye-monitor sim restart
deye-monitor version
```

`-h` or `--help` at the root, after `sim` or after a command prints usage without bus access. `version` (also `--version`) prints the client build without D-Bus. The development version, OS/architecture and Git revision match `deye-monitord --version` from the same build. `-dirty` denotes local changes and `unknown` denotes missing revision data. No global output flags: put options after the full command, before any argument. The standard Go flag parser also accepts single dashes, `--count=N`, explicit boolean values and `--` to end flags. No prompts. Unknown commands, missing or extra arguments and conflicting `--verbose --json` fail before connecting.

## Reading a snapshot

Default output from the first reference frame:

```text
SIM:reference | load: 1200 W | grid: connected | SOC: 65% | health: online
```

Load is total active power visible to the inverter, not verified whole-home use. SOC is battery state of charge. The source prefix identifies shared simulation, even during failures. `status --verbose` adds sequence, owner, times, quality and per-field ages. Example (owner and publication time vary):

```text
SIM:reference #2 | load: 1200 W | grid: connected | SOC: 65% | health: online
Owner: :1.1 | Published: 1797173658266 ms | Evaluated: 0 ms
Load:
  Total: 1200 W (valid, age 0 ms)
  L1: 400 W (valid, age 0 ms)
  L2: 400 W (valid, age 0 ms)
  L3: 400 W (valid, age 0 ms)
Grid:
  Relay: closed (valid, age 0 ms)
  Import: 0 W (valid, age 0 ms)
  Export: 0 W (valid, age 0 ms)
  L1: 230 V (valid, age 0 ms)
  L2: 231 V (valid, age 0 ms)
  L3: 229 V (valid, age 0 ms)
  Frequency: 50 Hz (valid, age 0 ms)
Battery:
  SOC: 65% (valid, age 0 ms)
  Voltage: 50 V (valid, age 0 ms)
  Current: 0 A (valid, age 0 ms)
  Charge: 0 W (valid, age 0 ms)
  Discharge: 0 W (valid, age 0 ms)
Solar:
  Generation: 1200 W (valid, age 0 ms)
```

Values display up to two decimal places; use [JSON](cli-json.md) for full precision. Import/export and charging/discharging are separate nonnegative magnitudes. Positive A is discharge, negative A charge. Zero import can mean solar covers the load. Neither battery supply nor zero import says whether the relay is open.

- `valid` includes zero watts and an open (`false`) relay. In simulation `retained` means the reading predates evaluation but remains valid. Polling shows positive age without that label because sequential observations can differ within a single poll.
- `- (unavailable)` means missing; `- (invalid)` means rejected. Neither shows a numeric payload. `- (stale)` means expired. Verbose mode can show `1200 W (stale, historical, age 15000 ms)`; this is not a current reading.
- Published is wall-clock Unix milliseconds. Evaluated and observation times are virtual milliseconds starting at zero for simulation, Unix milliseconds for polling. Age is their difference, not time since publication. Missing times show `-`. Pausing or completing freezes ages. The CLI never expires readings itself.
- `status --verbose` and `watch --verbose` show a line such as `Missing phases: L1, L3` under Grid when the online daemon reports phase loss with the relay open and voltage present on another phase. The CLI never infers loss from voltage readings. No line means no phase loss was reported, not necessarily that all phases are present. Compact output and schema 1 JSON omit this detail.
- The five daemon grid states display as `connected`, `unavailable`, `voltage present, disconnected`, `disconnected, cause unknown` and `unknown`. `unavailable` is the daemon's grid outage state. Voltage returning does not mean relay closure. Health is independent: `online`, `communication lost` or `waiting for data` (service available but no telemetry yet).

Examples from reference startup, 5 s, 15 s, 40 s and 50 s, then the fourth `partial` frame:

```text
SIM:reference | load: - (unavailable) | grid: unknown | SOC: - (unavailable) | health: waiting for data
SIM:reference | load: 1200 W | grid: unavailable | SOC: 65% | health: online
SIM:reference | load: 1200 W | grid: voltage present, disconnected | SOC: 65% | health: online
SIM:reference | load: 1200 W (retained, age 5000 ms) | grid: connected | SOC: 65% (retained, age 5000 ms) | health: communication lost
SIM:reference | load: - (stale) | grid: unknown | SOC: - (stale) | health: communication lost
SIM:partial | load: 1200 W | grid: connected | SOC: - (stale) | health: online
```

## Follow updates

`watch` writes one line per publication, `--verbose` one block, `--json` [one NDJSON object](cli-json.md). There are no colors, screen clears or refresh polls. `--count N` stops after a positive number of **snapshot records**, including initial and reconnect baselines and resets, not lifecycle records. A paused or completed scenario can leave this waiting indefinitely. Stop with Ctrl+C or SIGTERM.

```text
SIM:reference #2 (baseline) | load: 1200 W | grid: connected | SOC: 65% | health: online
SIM:reference #3 | load: 1200 W | grid: unavailable | SOC: 65% | health: online
SIM:reference #4 | load: 1200 W | grid: unavailable | SOC: 65% | health: online | confirmed: connected -> grid unavailable
```

Only a subsequent accepted signal can say `confirmed`. A getter or first publication may say `historical transition` instead. No confirmation is reconstructed from state differences. The client watches the service name before discovery, subscribes to the unique owner before fetching, and accepts strictly increasing uint64 publications. A signal can win the baseline race. Restarting a scenario does not reset service numbering.

Without an owner, watch prints `Monitoring service unavailable` and waits for a name change, even before first startup. Disappearance invalidates the old readings and outstanding calls. A new baseline means service is available again. `Session bus unavailable` means the bus itself failed. The client retries transient failures with delays from 100 ms to 5 s, rereading its session address, suppressing identical consecutive notices. A new bus may reuse an owner string. If the address changes outside the process, restart watch in the new session.

Delivery is best effort, not an audit log. Output is synchronous. A stalled reader can delay display. The signal queue holds 64 updates; on overflow or a request timeout watch reports resynchronization and acquires a fresh baseline. Publications during gaps can be lost. A closed pipe is detected on the next write. After a termination signal the process allows up to one second for cleanup if a blocked writer cannot return; an interrupted final record may be incomplete. Clients never affect the daemon's acquisition schedule.

## Shared simulator controls

```sh
.build/deye-monitor sim list
.build/deye-monitor sim select reference
.build/deye-monitor sim status     # SIM:reference paused
.build/deye-monitor sim step       # SIM step: ok
.build/deye-monitor sim play
.build/deye-monitor sim pause
.build/deye-monitor sim restart
```

Names come from the daemon. Selection and restart pause, clear history and publish an empty snapshot. An invalid selection changes nothing. Step consumes one observation without resuming paused playback; a simulated timeout is still a successful step. The last frame remains visible (`SIM:reference completed`); another step fails. Play resumes, or resets and replays after completion. Pause freezes virtual time. Playback state changes alone need not produce telemetry. Acknowledgement means the method succeeded, not that a later getter is atomic with the action. Controls affect all clients, never an inverter. See [all 15 scenarios](simulator.md).

## Errors and diagnosis

`diagnostics` verifies monitoring by retrieving the current publication and reports its unique owner, source, sequence, times, health and grid. It checks playback separately (`unsupported` if absent). Concurrent selection can change the scenario between these reads. It cannot determine a daemon version, hardware configuration or historical availability.

| Exit | Meaning |
| --- | --- |
| 0 | Success, including outages, communication loss, empty snapshots or orderly watch cancellation |
| 1 | Output failure, incompatible reply or other runtime error |
| 2 | Usage error |
| 3 | No local session bus, no service owner or request timeout |
| 4 | Unsupported simulation, unknown scenario or step after completion |

Results and watch lifecycle records use stdout. Errors are human-readable on stderr, even with `--json`. One-shot operations do not wait for a daemon or retry controls. Connection setup, lookup and individual calls have separate five-second bounds. A timeout does not prove that a control had no effect; inspect status before repeating it.

```text
deye-monitor: deye-monitord unavailable; start it or inspect systemctl --user status deye-monitord.service
```

Check both terminals use the same bus. If using the optional [user unit](daemon.md), inspect `systemctl --user status deye-monitord.service` and `journalctl --user -u deye-monitord.service`. Otherwise check foreground stderr. For development only, start an explicit simulation as below. No service is started automatically.

## Manual verification

Use three terminals in the same user session with **no competing daemon**. Build first. For isolation use one `dbus-run-session -- bash` shell instead, running the first two commands as background jobs and waiting for the baseline before stepping.

**Terminal 1 — foreground service:**

```sh
.build/deye-monitord --simulate reference --paused --interval 1h
```

**Terminal 2 — leave running:**

```sh
.build/deye-monitor watch
```

Expect `#1 (baseline)` and waiting for data. Substitute `watch --json` to inspect machine records.

**Terminal 3 — drive without real-time waits:**

```sh
.build/deye-monitor diagnostics
.build/deye-monitor sim step
.build/deye-monitor status --verbose
for n in $(seq 2 14); do .build/deye-monitor sim step; done
.build/deye-monitor sim status
.build/deye-monitor sim step
.build/deye-monitor sim play
.build/deye-monitor sim pause
.build/deye-monitor sim select partial
for n in 1 2 3 4; do .build/deye-monitor sim step; done
.build/deye-monitor status
```

Check zero import and connected at #2; confirmations only at #4, #6 and #8; lost health at #10, stale at #12, recovery at #14, completed at #15. Extra step exits 4. Replay clears readings, and partial expires battery alone. Stop terminal 1 with Ctrl+C. Terminal 2 should report service unavailable; status in terminal 3 exits 3. Repeat terminal 1: expect a fresh #1 without a live confirmation. Stop both foreground jobs with Ctrl+C.

Automated equivalent (requires `dbus-daemon` and local Unix sockets):

```sh
go test -tags=integration -count=1 -timeout=90s -run '^TestCommandLine$' ./cmd/deye-monitor
make test-integration
make test-integration-race
```

## Optional installation and limits

If the destination does not exist, `install -Dm755 .build/deye-monitor ~/.local/bin/deye-monitor` installs just the client. Invoke by that path if not on PATH. Remove only your own copy with `rm ~/.local/bin/deye-monitor`. `make clean` removes generated project binaries and coverage files. No service configuration is changed. The CLI has no history, notifications or hardware access. The [hardware record](hardware-validation.md) documents the limited checks on one SG05LP3 installation. Live grid state remains unknown and grid alerts are disabled pending independent relay verification.
