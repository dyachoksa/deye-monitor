# Running deye-monitord

The daemon is a foreground process for one Linux user session. **Simulation is the only selectable source.** No logger, credentials, root privileges or systemd manager are needed for foreground use. No live adapter configuration, hardware discovery, cloud access, persistent history or notifications are implemented. A [one-off version read](hardware-validation.md#approved-protocol-version-read-2026-12-17) succeeded. Telemetry registers, voltage thresholds and installation-specific measurements remain unverified.

## Start and inspect

Use Go 1.27.5 or newer. The first build may download `github.com/godbus/dbus/v5` v5.2.4 for the session transport and its indirect dependency `golang.org/x/sys` v0.27.0. Run in a desktop session with `DBUS_SESSION_BUS_ADDRESS` set. For a private session, first run `dbus-run-session -- bash` and run the daemon and inspection commands from that same shell (background the daemon with `&` if needed).

```sh
make build
.build/deye-monitord --simulate reference --paused
```

Without Make use `go run ./cmd/deye-monitord --simulate reference --paused`. For autoplay use `.build/deye-monitord --simulate reference` or `make daemon SCENARIO=phase-loss`. List names with `make sim-list`. `--interval 250ms` accelerates playback; the default is `5s`, minimum `1ms`. `--help` lists flags. There is no automatic source or fallback. Without exactly one `--simulate NAME`, with an unknown name or invalid flags (including any hardware option), startup fails before connecting to the bus.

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

## Lifecycle and scheduling

The command validates configuration, creates an empty baseline, exports interfaces on a dedicated session connection, then requests the name without queuing. A second daemon exits without polling. The unique bus owner scopes the service sequence. A new owner starts at 1, not at the last number from the previous process. Initial state is **readable**, not an extra startup signal. Autoplay schedules the first frame immediately; use `--paused` to reliably inspect the empty state.

One loop serializes control requests, the player, its processor and ordered signal emission. Playback and default polling wait one interval after work finishes. No schedule catches up with overlapping reads. `Play` from paused waits one interval; `Step` during playback advances once and reschedules the timer. Repeated `Play` while playing does not postpone the next observation. Concurrent controls take effect in owner-loop order; wait for replies when order matters. Snapshot and status getters read immutable copies without polling. A getter can see a new value before its signal arrives. Each frame or reset publishes once; a client should ignore older or duplicate sequences.

- `SIM:` identifies all simulated data. Only the wall delay changes with `--interval`. Each observation, including a failed read, advances the five-second virtual timeline. Pause and completion freeze it indefinitely. The first observation is at virtual time zero. The last frame stays inspectable. Play at completion resets and replays.
- Restart and selection pause and publish an empty snapshot, clearing history and pending confirmations. Missing readings and health are not fabricated. The first usable data establishes a baseline. The processor retains independent measurement times for partial updates. Communication loss changes health immediately; valid cached measurements expire at 15 virtual seconds. Recovery establishes a baseline, not an inferred transition. See [telemetry semantics](simulator.md#processing-contract).
- `daemon.NewPolling` is tested with the [loopback Modbus source](modbus-tcp-adapter.md) after bus ownership, without Simulation1. It is a service constructor, not a command option. Reads have four-second deadlines. On consecutive failures retry after 2, 4, then at most 8 five-second slots, calling `Processor.Age` on skipped slots. Success restores normal cadence. Source implementations must honor cancellation. This path never starts simulation.
- `daemon.NewPacedPolling` is an opt-in service constructor, not a CLI option. It models the [six-read trial](hardware-validation.md#bounded-polling-trial-2026-12-17) with an eight-second shared acquisition deadline and 30-second freshness. The next slot starts at least ten seconds after the previous start and at least two seconds after publication finishes. Skipped retry slots use the same timing. The source must pace its own requests and respect cancellation. The [offline alternating plans](modbus-tcp-adapter.md#alternating-acquisition-plans) exercise both responsibilities with synthetic in-memory peers. [Virtual-clock tests](../internal/daemon/paced_test.go) cover a 5.07 s acquisition, deadlines, aging, recovery, slow publication and shutdown. No physical source is configured.
- On the polling path only, a [clock discontinuity](hardware-validation.md#resume-behavior) clears previous measurements, pending alerts and backoff. A read spanning the gap produces communication loss with unknown grid, not a grid event. The next regular slot takes one new reading. The service publication sequence continues.

Ctrl+C or SIGTERM cancels work, stops scheduling and closes the connection, releasing the name. No fork or per-client acquisition worker runs. Exit 0 means help or graceful shutdown, 2 means configuration error or occupied name, 1 means runtime failure (including a disconnected bus). `slog` writes startup, controls, health changes, confirmed transitions and shutdown to stderr. Simulated timeouts are not daemon failures. A missing bus is not evidence of a grid outage.

## Optional development installation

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
