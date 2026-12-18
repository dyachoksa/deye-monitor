# Running deye-monitord

The daemon is a foreground process for one Linux user session. Choose simulation or live monitoring explicitly. No source is selected by the base unit. There is no discovery, cloud access, persistent history or automatic fallback.

`deye-monitord --version` prints the local build and exits without a source, bus connection or logger access. Use this option alone. The [per-user bundle](user-bundle.md) includes a matching CLI and an unconfigured user unit. There is no system-wide installation mode.

## Start and inspect

Use Go 1.27.5 or newer. The first build may download `github.com/godbus/dbus/v5` v5.2.4 for the session transport and its indirect dependency `golang.org/x/sys` v0.27.0. Run in a desktop session with `DBUS_SESSION_BUS_ADDRESS` set. For a private session, first run `dbus-run-session -- bash` and run the daemon and inspection commands from that same shell (background the daemon with `&` if needed).

```sh
make build
.build/deye-monitord --simulate reference --paused
```

Without Make use `go run ./cmd/deye-monitord --simulate reference --paused`. For autoplay use `.build/deye-monitord --simulate reference` or `make daemon SCENARIO=phase-loss`. List names with `make sim-list`. `--interval 250ms` accelerates playback; the default is `5s`, minimum `1ms`. `--help` lists flags. There is no automatic source or fallback. Missing, duplicate or mixed sources, unknown names and invalid flags fail before bus access.

In another terminal in the same session use the [CLI](cli.md):

```sh
.build/deye-monitor diagnostics
.build/deye-monitor sim step
.build/deye-monitor status --verbose
.build/deye-monitor watch
```

For low-level inspection instead:

```sh
name=dev.sdyachok.DeyeMonitor
path=/dev/sdyachok/DeyeMonitor
busctl --user introspect "$name" "$path"
busctl --user call "$name" "$path" "$name.Simulation1" ListScenarios
busctl --user call "$name" "$path" "$name.Simulation1" Step
busctl --user call "$name" "$path" "$name.Monitor1" GetSnapshot
busctl --user call "$name" "$path" "$name.Simulation1" Play
busctl --user call "$name" "$path" "$name.Simulation1" Pause
busctl --user call "$name" "$path" "$name.Simulation1" Restart
busctl --user call "$name" "$path" "$name.Simulation1" SelectScenario s phase-loss
busctl --user call "$name" "$path" "$name.Simulation1" GetSimulationStatus
```

To watch signals use `gdbus monitor --session --dest dev.sdyachok.DeyeMonitor --object-path /dev/sdyachok/DeyeMonitor`. See the [wire contract and client workflow](dbus-api.md). Any client allowed on this session bus can control the shared simulation; no method controls an inverter.

## Live monitoring

**Requires fresh owner approval before device access.** This mode polls continuously until stopped, including retries and after wake. It is **not** a bounded validation tool. Do not use it under the [limited hardware procedure](hardware-validation.md#hardware-procedure-requires-fresh-approval). Never induce a fault or change inverter settings to check monitoring.

Set **Logger IPv4 address** in [GNOME Preferences](gnome-shell-extension.md#preferences-and-notifications) and save, or supply `DEYE_LOGGER_IPV4` privately in the daemon environment when no address is saved. For an authorized continuous session on the target installation, run `.build/deye-monitord --live-sg05lp3` in the foreground. Stop with Ctrl+C. The value must be one literal RFC 1918 IPv4 address without a port. No DNS, public address, loopback, IPv6, unit override or arbitrary registers. Use a trusted LAN: private addressing does not authenticate the logger or guarantee local routing. Keep the value out of shell history, repository files and shared logs. Neither setting selects hardware. At live startup only, a user-owned `0600` file at `$XDG_CONFIG_HOME/deye-monitor/logger.ipv4` (default `~/.config/deye-monitor/logger.ipv4`) takes priority. Only its absence permits the environment fallback. If the file is invalid or unsafe, startup fails without disclosing the address. `--interval` and `--paused` are simulation-only, even at their defaults.

After D-Bus ownership the daemon starts the [fixed alternating plans](modbus-tcp-adapter.md#alternating-acquisition-plans) on TCP 502, unit 1. Check `deye-monitor diagnostics`, `deye-monitor watch --json` or the GNOME menu on that session bus. Expect `LIVE:SG05LP3`, no SIM badge, Monitor1 only, no playback controls. Total and L1–L3 load, battery SOC, temperature, voltage, signed current (+ discharge) and power arrive on core. Positive import and grid frequency first become available on exchange. A phase can legitimately read 0 W. Total load is read separately and may differ from the phase sum. Values are staggered, not a power balance. Solar and export stay unavailable. The daemon evaluates [grid state](deye-monitor-architecture.md#reading-the-top-bar) from register 552 bit 2 and input voltages, never from GEN, frequency or import. See the [natural outage comparison](hardware-validation.md#natural-grid-loss-2026-12-18).

The first fresh sample updates the display. Confirming a change requires two consecutive fresh observations, normally about 10 seconds apart. Startup and recovery establish silent baselines. Invalid or expired relay evidence and a closed relay with an absent phase give unknown grid. During a communication failure the previous grid state can remain visible until its evidence expires, but cannot trigger an alert. [GNOME notification preferences](gnome-shell-extension.md#preferences-and-notifications) apply to confirmed live events, including when recording.

Failure before the two required replies means communication lost, not an outage. The service ages fields every slot and retries after 20, 40 then at most 80 seconds between starts. Later failures preserve complete fields only. Success restores cadence. A detected [sleep or clock discontinuity](hardware-validation.md#resume-behavior) clears cached measurements and pending exchange; an interrupted cycle is discarded. The next scheduled read is one core, never a burst. Detection is at polling boundaries, not an immediate wake callback.

### Passive relay recording

`--live-sg05lp3 --record-relays /absolute/path/to/new.jsonl` opts into the [foreground comparison procedure](user-bundle.md#passive-relay-comparison-optional-foreground-only). This is still continuous live monitoring, not a time-limited test. The path must be new, in an existing private directory. The daemon creates a `0600` file exclusively at startup; a failed startup can leave an empty file. Omit the flag for normal use. Simulation cannot record relay flags.

The adapter uses only 552 and 598–600 from the current poll, even if a later request fails. It stages the pair until the polling loop checks for clock discontinuities. Only the first pair and changes in bits 2 or 3 are recorded; voltage changes alone do not produce records. Repeated identical gap markers are suppressed. Failed prefix reads, rejected flags and clock resets invalidate the comparison baseline. A detected sleep-spanning sample is discarded. Receipt times are not physical switching times; short transitions between polls can go unseen. The recording never enters D-Bus or grid evaluation.

## Lifecycle and scheduling

The command validates configuration, creates an empty baseline, exports interfaces on a dedicated session connection, then requests the name without queuing. A second daemon exits without polling. The unique bus owner scopes the service sequence. A new owner starts at 1, not at the last number from the previous process. Initial state is **readable**, not an extra startup signal. Autoplay schedules the first frame immediately; use `--paused` to reliably inspect the empty state.

One loop serializes control requests, the player, its processor and ordered signal emission. Playback and default polling wait one interval after work finishes. No schedule catches up with overlapping reads. `Play` from paused waits one interval; `Step` during playback advances once and reschedules the timer. Repeated `Play` while playing does not postpone the next observation. Concurrent controls take effect in owner-loop order; wait for replies when order matters. Snapshot and status getters read immutable copies without polling. A getter can see a new value before its signal arrives. Each frame or reset publishes once; a client should ignore older or duplicate sequences.

- `SIM:` identifies all simulated data. Only the wall delay changes with `--interval`. Each observation, including a failed read, advances the five-second virtual timeline. Pause and completion freeze it indefinitely. The first observation is at virtual time zero. The last frame stays inspectable. Play at completion resets and replays.
- Restart and selection pause and publish an empty snapshot, clearing history and pending confirmations. Missing readings and health are not fabricated. The first usable data establishes a baseline. The processor retains independent measurement times for partial updates. Communication loss changes health immediately; valid cached measurements expire at 15 virtual seconds. Recovery establishes a baseline, not an inferred transition. See [telemetry semantics](simulator.md#processing-contract).
- `daemon.NewPolling` is tested with the [loopback Modbus source](modbus-tcp-adapter.md) after bus ownership, without Simulation1. It is a service constructor, not a command option. Reads have four-second deadlines. On consecutive failures retry after 2, 4, then at most 8 five-second slots, calling `Processor.Age` on skipped slots. Success restores normal cadence. Source implementations must honor cancellation. This path never starts simulation.
- `daemon.NewPacedPolling` runs the live source. It models the [six-read trial](hardware-validation.md#bounded-polling-trial-2026-12-17) with an eight-second shared acquisition deadline and 30-second freshness. The next slot starts at least ten seconds after the previous start and at least two seconds after publication finishes. Skipped retry slots use the same timing. The source must pace its own requests and respect cancellation. The [alternating plans](modbus-tcp-adapter.md#alternating-acquisition-plans) exercise both responsibilities with synthetic in-memory peers. [Virtual-clock tests](../internal/daemon/paced_test.go) cover a 5.07 s acquisition, deadlines, aging, recovery, slow publication and shutdown.
- On the polling path only, a [clock discontinuity](hardware-validation.md#resume-behavior) clears previous measurements, pending alerts and backoff. A read spanning the gap produces communication loss with unknown grid, not a grid event. The next regular slot takes one new reading. The service publication sequence continues.

Ctrl+C or SIGTERM cancels work, stops scheduling and closes the connection, releasing the name. No fork or per-client acquisition worker runs. Exit 0 means help or graceful shutdown, 2 means configuration error or occupied name, 1 means runtime failure (including a disconnected bus). `slog` writes startup, controls, health changes, confirmed transitions and shutdown to stderr. Simulated timeouts are not daemon failures. A missing bus is not evidence of a grid outage.

## Optional development installation

For a packaged installation, follow the [persistent user service guide](user-bundle.md#persistent-user-service) instead of the manual example below. Choose either the [simulation](../systemd/simulation.conf.example) or [live](../systemd/live-sg05lp3.conf.example) drop-in as `source.conf`, never both. Move any old manual `simulation.conf` out of the drop-in directory first. The live example supports both Preferences and an optional private user environment file; editing either does not change a running process.

Only run these commands if you want a user service. Stop the foreground process first. These examples assume the default user paths and **no existing files at the destinations**. Do not overwrite an existing installation. The base unit deliberately has no source and exits 2 without configuration. The named development drop-in explicitly selects simulated data.

```sh
make build
install -Dm755 .build/deye-monitord ~/.local/bin/deye-monitord
install -Dm644 systemd/deye-monitord.service ~/.config/systemd/user/deye-monitord.service
mkdir -p ~/.config/systemd/user/deye-monitord.service.d
cat > ~/.config/systemd/user/deye-monitord.service.d/simulation.conf <<'EOF'
[Service]
ExecStart=
ExecStart=%h/.local/bin/deye-monitord --simulate reference
EOF
systemd-analyze --user verify ~/.config/systemd/user/deye-monitord.service
systemctl --user daemon-reload
systemctl --user start deye-monitord.service
systemctl --user status deye-monitord.service
journalctl --user -u deye-monitord.service -n 50
```

`Type=dbus` makes name acquisition the readiness boundary, not the first measurement. The unit uses the user's session environment and journal, disallows new privileges and retries unexpected failure after five seconds, not exit 2. No D-Bus activation file is installed. `start` does not enable login startup. To change scenario persistently, edit the drop-in, reload and `systemctl --user restart deye-monitord.service`. To stop and remove only the files installed above:

```sh
systemctl --user stop deye-monitord.service
rm ~/.config/systemd/user/deye-monitord.service.d/simulation.conf
rm ~/.config/systemd/user/deye-monitord.service ~/.local/bin/deye-monitord
systemctl --user daemon-reload
```

## Verify without a desktop or inverter

`make test-integration` requires `dbus-daemon` and local Unix sockets. Tests start private buses at temporary paths, never reuse the desktop bus and fail if prerequisites are missing. Run just the [reference scenario](simulator.md#reference-playback) or include race detection:

```sh
go test -tags=integration -count=1 -timeout=90s -run '^TestReference$' ./cmd/deye-monitord
go test -race -tags=integration -count=1 -timeout=90s ./...
```

For manual verification, start paused and watch signals. Step three times to see the first confirmed outage, pause and check that sequence and timestamps stay fixed. Replay `reference` through the stale and recovery frames. Compare two clients, then restart the process and check the new unique owner and empty baseline. The [integration tests](../cmd/deye-monitord/integration_test.go) automate the frame and owner checks.
