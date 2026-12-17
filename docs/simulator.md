# Simulator and telemetry guide

Run a named scenario from the repository root with Go 1.27.5 or newer:

```sh
go run ./tools/sim --list
go run ./tools/sim reference
go run ./tools/sim phase-loss
go run ./tools/sim partial
go test -v ./internal/simulator -run '^TestReference$'
```

With GNU Make, `make sim-list` prints one scenario name per line without starting playback. `make sim` runs `reference`; use `make sim SCENARIO=partial` to select another scenario.

`tools/sim` is a development viewer, not the production CLI. It prints one `SIM:<name>` line per poll. The seconds column is virtual time. A missing argument prints usage and scenario names and exits unsuccessfully. Unknown names fail; there is no fallback, hardware access or network activity.

## Reference playback

| Seconds | What to look for |
| --- | --- |
| 0 | A closed relay and 1,200 W of solar supply a 1,200 W load. Zero import is normal. |
| 5–10 | All three voltages drop to zero. The open relay and battery supply coincide with one confirmed outage at 10 s. |
| 15–20 | Voltage returns but the relay remains open. The change confirmed at 20 s is not reconnection. |
| 25–35 | The relay closes. Reconnection is confirmed once at 30 s. |
| 40–55 | Four failed reads. Health changes immediately; the last good values expire at 50 s, 15 s after the last success. Grid state becomes unknown, not unavailable. |
| 60–65 | Live simulated values return. The processor establishes a new baseline without another transition. |

[The reference test](../internal/simulator/player_test.go) checks the snapshots, exact transitions and identical replay. `confirmed` is a processor event, not a desktop notification. Only the [extension](gnome-shell-extension.md#preferences-and-notifications) can notify. With master, categories and SIM allowed, the paused reference start yields alerts at publications 4, 6 and 8 (10, 20 and 30 seconds). Loss, expiry and recovery are silent.

## Other scenarios

| Name | Observations |
| --- | --- |
| `normal` | Connected, 400 W solar plus 800 W import. |
| `zero-import` | Solar rises to cover load with the relay closed. |
| `outage` | All inputs disappear; battery takes over. |
| `voltage-return` | All inputs return before relay closure. |
| `reconnection` | Outage through stable reconnection, without logger failures. |
| `charging` | Surplus solar charges the battery at 1,000 W. |
| `discharging` | Battery provides the 800 W solar shortfall. |
| `low-battery` | 9% charge, with battery, solar and grid sharing load. |
| `solar` | Production moves from deficit to surplus and back. |
| `phase-loss` | L2 drops to zero; L1 and L3 remain present with relay open. |
| `partial` | Battery fields alone expire and then recover. |
| `timeout` | A single failed poll followed by recovery before expiry. |
| `loss` | Four consecutive failed polls, ending with stale data. |
| `recovery` | Prolonged loss followed by two successful polls. |

## Processing contract

`internal/telemetry` owns the daemon-side `Source`, `Measurements`, `Policy`, `Processor` and `Snapshot` types. A source provides a non-sensitive ID and a context-aware read. Return partial fields with a nil error; leave missing fields at their zero value. Mark a bad measurement `Invalid` with its observation time. A non-nil acquisition error discards that cycle's observations. `Poll` returns both the error and a snapshot with independent communication health. `Age` can expire fields between retries without reading. The caller owns retry timing and structured logs for changes in health, not every poll.

A reading carries `Value`, `At` and `Quality`. `Unavailable` means no observation yet. `Valid` includes numeric zero and an open (`false`) relay. `Invalid` replaces a prior reading and cannot establish grid state. Missing updates retain each field's own timestamp. At age **greater than or equal to** `FreshFor` (15 s by default), valid readings become `Stale`; their values are historical only. Older samples cannot overwrite newer timestamped readings. Non-finite values, out-of-range magnitudes, missing timestamps and future timestamps are invalid.

| Fields | Units and direction |
| --- | --- |
| `LoadW`, `PhaseLoadW` | Nonnegative active power visible to the inverter, total and L1/L2/L3. Not necessarily whole-home use. |
| `GridImportW`, `GridExportW` | Separate nonnegative W from and to the grid. |
| `RelayClosed`, `GridV`, `GridHz` | Boolean, input volts in L1/L2/L3 order and frequency in Hz. |
| `BatteryPercent`, `BatteryV`, `BatteryA` | 0–100%, V and signed A (positive discharge, negative charge). |
| `ChargeW`, `DischargeW`, `SolarW` | Nonnegative W into the battery, out of it and produced by solar. |

The [grid evidence table](deye-monitor-architecture.md#reading-the-top-bar) governs `Snapshot.Grid`. Illustrative defaults: `AbsentMaxV` = 10 V inclusive, `PresentMinV` = 180 V inclusive. Between them voltage is indeterminate. With a closed relay any confirmed absent phase is treated as contradictory. With an open relay, one present phase suffices; absence requires all three. Import is never evidence. These bands and relay semantics are **not verified hardware criteria**.

`Snapshot.Change` is empty except when a transition is confirmed. The first usable state establishes a baseline. `Confirmations` defaults to two consecutive observations with advancing relay timestamps and enough newly sampled voltage evidence to support the displayed state. Incomplete or repeated evidence interrupts confirmation. Unknown state, lost communication or a relay freshness gap clears the baseline. After recovery, do not infer events during the gap.

## Playback controls and integration

`internal/simulator` implements `telemetry.Source` privately and owns a processor using the scenario clock. Call `simulator.New(name, policy)` to select a scenario explicitly. `Names()` lists available names. Serialize operations in one owner loop:

- `Play()` starts or resumes; each `Tick(ctx)` advances one frame. `Pause()` makes ticks no-ops, including aging.
- `Step(ctx)` consumes one frame without changing playback mode. The first frame starts at Unix epoch UTC, with five seconds between frames. There are no sleeps.
- Both methods return `(snapshot, produced, error)`. A simulated `ErrTimeout` still produces a snapshot and advances time. Do not publish when `produced` is false. `Done()` signals the end.
- `Restart()` pauses, rewinds and clears cached fields, sequence and transition state. Call `Play()` to replay. For another scenario construct a new player. The [daemon](daemon.md) maintains its own monotonically increasing publication sequence across such resets.

For [D-Bus playback](dbus-api.md), run `go run ./cmd/deye-monitord --simulate reference --paused`. The daemon drives `Step` from a single owner loop for both automatic and manual frames. `--interval` only changes wall delay. Startup and reset baselines are not scenario frames. The 14 reference frames after paused startup have service sequences 2–15. `Play` at completion rewinds before continuing. Use `.build/deye-monitor sim list`, `.build/deye-monitor sim step` and `.build/deye-monitor sim status` on the same bus. The [CLI walkthrough](cli.md#manual-verification) covers replay and recovery. Run `make test-integration` to check both the service and the production CLI without real-time waits.

[Scenario frames](../internal/simulator/scenarios.go) are short, lossless power-balance examples, not an electrical model. Battery voltage and rounded charge may remain constant over a few seconds. They do not establish device compatibility, Modbus availability, register scaling, installation coverage or actual power directions. [Modbus tests](modbus-tcp-adapter.md) exercise the same `Processor` independently, using handwritten frames and a separate test-only profile. `make sim` does not test TCP. A production decoder still requires verified normalization rules.
