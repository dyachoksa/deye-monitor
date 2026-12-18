# Deye Monitor session D-Bus API

`deye-monitord` publishes the latest snapshot on the **user session bus**. Go clients use `internal/protocol` (the server retains equivalent `internal/session` aliases):

| Constant | Value |
| --- | --- |
| `protocol.Name` | `dev.sdyachok.DeyeMonitor` |
| `protocol.Path` | `/dev/sdyachok/DeyeMonitor` |
| `protocol.Monitor` | `protocol.Name + ".Monitor1"` |
| `protocol.Simulation` | `protocol.Name + ".Simulation1"` |

## Monitor1

`GetSnapshot()` returns one `protocol.Snapshot`. The `SnapshotUpdated` signal carries one struct of the same type. Both have body signature `(sxsxssssa{s(sxd)}(sxb))`. The getter returns the latest publication unchanged, **including any confirmed transition**. It neither polls nor advances playback. There is no event history.

Fields in wire order:

| Field | Go type | Meaning |
| --- | --- | --- |
| `Sequence` | `string` | Decimal uint64 publication counter, scoped to the unique bus owner. |
| `PublishedMS` | `int64` | Wall-clock Unix milliseconds at publication. |
| `Source` | `string` | `SIM:<scenario>` for playback; `LIVE:SG05LP3` for [restricted monitoring](daemon.md#live-monitoring); `MODBUS-TCP` for [offline polling tests](modbus-tcp-adapter.md). No endpoint or serial. |
| `AtMS` | `int64` | Evaluation milliseconds (virtual for playback, Unix for polling); `-1` for an empty snapshot. |
| `Health` | `string` | `""` before data, then `online` or `communication lost`. |
| `Grid` | `string` | `unknown`, `connected`, `grid unavailable`, `voltage present, disconnected` or `disconnected, cause unknown`. |
| `From`, `To` | `string` each | Previous and new confirmed grid states; both empty except on the confirming publication. |
| `Values` | `map[string]protocol.Number` | Numeric readings keyed by measurement name. |
| `Relay` | `protocol.Relay` | `RelayClosed` reading; `true` means closed. |

`protocol.Number` (`(sxd)`) and `protocol.Relay` (`(sxb)`) contain, in order:

1. `Quality` (`string`): `valid`, `stale`, `invalid` or `unavailable`. Only `valid` is current; zero and `false` can be valid. Stale values are historical only.
2. `AtMS` (`int64`): individual observation time on the evaluation clock, `-1` if missing. Time `0` is the first simulated frame. Sequential reads may have distinct times in one poll. Never compare virtual times with `PublishedMS`.
3. `Value`: `float64` for numbers, `bool` for the relay. Ignore this slot when invalid or unavailable; the payload alone is never a missing-value indicator. The processor rejects non-finite observations. Milliseconds since the Unix epoch (UTC) fit exactly in JavaScript numbers for these dates.

`Values` uses the [telemetry names and units](simulator.md#processing-contract), with phase arrays expanded in L1–L3 order:

- `LoadW`, `PhaseLoadW1`, `PhaseLoadW2`, `PhaseLoadW3`
- `GridImportW`, `GridExportW`, `GridV1`, `GridV2`, `GridV3`, `GridHz`
- `BatteryPercent`, `BatteryV`, `BatteryA`, `ChargeW`, `DischargeW`, `SolarW`

`Values["BatteryTemperatureC"]` is an optional temperature reading in degrees Celsius with the same quality and timestamp rules. Its absence is not a zero temperature or a communication failure. The SG05LP3 core plan reads it together with battery voltage and SOC.

`Values["MissingPhaseMask"]` is an optional daemon evaluation, not a voltage reading. Its `Quality` is `valid`, its `AtMS` is the snapshot's evaluation time, and its `Value` is an integer from 1 to 6 encoded as a `float64`. Add the bits for absent phases: L1 = 1, L2 = 2, L3 = 4. For example, 5 means L1 and L3 are absent.

The daemon includes this key only while `online` with `voltage present, disconnected`: a valid open relay, at least one phase in the present band and one or two in the absent band. Only valid readings count. Missing, invalid, stale and intermediate voltages contribute no bits. Otherwise the key is omitted, never zero. Omission does not prove all phases are present. This detail describes the current evaluation, independent of transition confirmation.

## Simulation1

This interface controls shared playback. Polling services omit it. Paused startup publishes sequence `"1"` with the selected source, `AtMS = -1`, empty health and transition strings, `unknown` grid and all readings `unavailable`. Each frame or reset increments the sequence by one, even across scenario changes. Playback status is separate from telemetry.

| Method | Outputs | Behavior |
| --- | --- | --- |
| `ListScenarios()` | `as` | Array of scenario names. |
| `GetSimulationStatus()` | `ss` | Two separate strings: scenario name and state (`paused`, `playing` or `completed`). |
| `Play()` | None | Resume. From `completed`, publish an empty reset, then schedule the first frame after one wall interval. |
| `Pause()` | None | Freeze virtual time and aging. |
| `Step()` | None | Publish one frame, even while paused or on a simulated timeout. The last frame completes playback. |
| `Restart()` | None | Rewind the current scenario, pause and publish one empty snapshot. |
| `SelectScenario(s name)` | None | Select by name, pause and publish one empty snapshot before the first frame. |

There is always a snapshot while the service is ready, even before the first acquisition. Treat a missing owner (`NameHasNoOwner` on lookup, `ServiceUnknown` on a call), disconnect or timeout as service unavailability, not telemetry loss. An absent simulation interface means controls are unsupported (`UnknownInterface`).

Errors use the `org.freedesktop.DBus.Error` prefix: `InvalidArgs` for an unknown scenario, `Failed` for `Step` after completion and `UnknownMethod` for an unknown method. Failed controls leave playback unchanged.

## Try the reference scenario

Run the daemon in one terminal. The long wall interval keeps automatic ticks out of manual checks; virtual frames remain five seconds apart.

```sh
go run ./cmd/deye-monitord --simulate reference --paused --interval 1h
```

Watch signals in a second terminal:

```sh
gdbus monitor --session --dest dev.sdyachok.DeyeMonitor --object-path /dev/sdyachok/DeyeMonitor
```

In a third terminal on the same bus, read the empty baseline, advance once and read back the signal payload (`Sequence = "2"`, `AtMS = 0`, `LoadW = 1200`):

```sh
name=dev.sdyachok.DeyeMonitor
path=/dev/sdyachok/DeyeMonitor
gdbus call --session --dest "$name" --object-path "$path" --method "$name.Monitor1.GetSnapshot"
busctl --user call "$name" "$path" "$name.Simulation1" Step
busctl --user call "$name" "$path" "$name.Monitor1" GetSnapshot
busctl --user call "$name" "$path" "$name.Simulation1" GetSimulationStatus
busctl --user call "$name" "$path" "$name.Simulation1" SelectScenario s phase-loss
```

## Following snapshots in Go and GJS

1. Watch the well-known name and resolve its **unique owner** (e.g. `:1.42`). In Go, match `NameOwnerChanged` before calling `GetNameOwner` and discard a lookup superseded by a change. The [GJS client](../extension/monitor.js) uses `Gio.bus_watch_name_on_connection` without activation on its own session connection and takes the owner from the appeared callback.
2. On the same connection, subscribe to `SnapshotUpdated` **before** calling `GetSnapshot`. Pin both the signal sender and method destination to that unique owner, not the well-known name. Match the path, interface and member. In Go, register the signal channel and install the match before fetching. In GJS, use `signal_subscribe` and asynchronous `call`.
3. Feed signals and replies through one serialized handler. In Go, use `dbus.Store(sig.Body, &snapshot)` or `call.Store(&snapshot)`. In GJS, unpack the single argument with `const [snapshot] = parameters.deepUnpack()` for either body. Gio's parameters include the outer argument tuple: `((sxsxssssa{s(sxd)}(sxb)))`. Compare sequences numerically (`strconv.ParseUint(seq, 10, 64)` or `BigInt(seq)`), never lexically or via JS `Number`. Accept only strictly newer sequences. If signal `"10"` arrives before reply `"9"` or `"10"`, keep the signal.
4. On owner loss or replacement, show service unavailable, unsubscribe, invalidate pending callbacks and clear sequence and alert state. Reconnect to the new owner from step 2, even if its sequence is lower. After bus loss, reconnect to the bus and reinstall the name watch. Release watches and subscriptions on exit or extension disable.
5. **Never alert on a getter, initial baseline, reset or first usable state after a gap.** This includes a signal that wins the initial race. Only subsequent accepted live signals with nonempty `From` and `To` can trigger an alert, once per publication. Use the daemon's `Grid`; never infer an outage from communication loss, service disappearance or zero import. Label simulation `SIM` and disable simulated alerts by default. The [extension policy](gnome-shell-extension.md#preferences-and-notifications) additionally requires uninterrupted same-source ordering, online health, distinct known endpoints and `To == Grid`. CLI schema 1 `live` describes provenance, not a notification decision.

The [Go client](../internal/client/watch.go) uses a private connection per owner lifetime, a bounded signal FIFO and `ResponseSequence` to merge queued signals with the getter in bus receive order. That transport order is **not** the publication counter. A newer owner change supersedes a lookup or pending call. Overflow invalidates the stream and forces another baseline. GJS should discard callbacks from obsolete connection/owner generations even when a restarted bus reuses a unique name. See the [CLI stream contract](cli-json.md) for how the Go client separates historical metadata from live confirmations; this JSON is not a D-Bus payload.
