# CLI JSON schema 1

Use [the client](cli.md) with `--json` on `status`, `watch`, `diagnostics`, `sim list` or `sim status`. This versioned CLI contract is independent of the D-Bus interface version. Success writes one UTF-8 JSON object followed by LF, or one object per line (NDJSON) for watch. No headers, ANSI or human logs. Errors use stderr and the [documented exit codes](cli.md#errors-and-diagnosis). Control commands acknowledge in plain text only.

Every object has `schema` (integer `1`) and `type` (string). Require a supported schema, ignore unknown fields and record types, and do not assume field order. Treat unrecognized state and quality strings as unknown, not good data. Schema 1 may gain fields; incompatible changes require a new schema. This is a pre-1.0 project.

## Snapshot

`status --json` and `watch --json` use the same `type: "snapshot"`. Here is a complete status result from the first reference observation:

```json
{"baseline":true,"evaluated_ms":0,"grid":"connected","health":"online","measurements":{"BatteryA":{"value":0,"unit":"A","quality":"valid","observed_ms":0},"BatteryPercent":{"value":65,"unit":"%","quality":"valid","observed_ms":0},"BatteryV":{"value":50,"unit":"V","quality":"valid","observed_ms":0},"ChargeW":{"value":0,"unit":"W","quality":"valid","observed_ms":0},"DischargeW":{"value":0,"unit":"W","quality":"valid","observed_ms":0},"GridExportW":{"value":0,"unit":"W","quality":"valid","observed_ms":0},"GridHz":{"value":50,"unit":"Hz","quality":"valid","observed_ms":0},"GridImportW":{"value":0,"unit":"W","quality":"valid","observed_ms":0},"GridV1":{"value":230,"unit":"V","quality":"valid","observed_ms":0},"GridV2":{"value":231,"unit":"V","quality":"valid","observed_ms":0},"GridV3":{"value":229,"unit":"V","quality":"valid","observed_ms":0},"LoadW":{"value":1200,"unit":"W","quality":"valid","observed_ms":0},"PhaseLoadW1":{"value":400,"unit":"W","quality":"valid","observed_ms":0},"PhaseLoadW2":{"value":400,"unit":"W","quality":"valid","observed_ms":0},"PhaseLoadW3":{"value":400,"unit":"W","quality":"valid","observed_ms":0},"RelayClosed":{"value":true,"unit":"bool","quality":"valid","observed_ms":0},"SolarW":{"value":1200,"unit":"W","quality":"valid","observed_ms":0}},"owner":":1.2","published_ms":1797173514093,"schema":1,"sequence":"2","source":"SIM:reference","transition":null,"type":"snapshot"}
```

| Field | Type and meaning |
| --- | --- |
| `owner` | String, unique bus name within the current session bus lifetime. |
| `sequence` | Canonical positive decimal uint64 **string**, not a floating-point number. Increases across scenario resets, scoped to the service instance. Compare numerically, e.g. `BigInt` in JavaScript. |
| `source` | String, `SIM:<scenario>` for simulation, `LIVE:SG05LP3` for [restricted monitoring](daemon.md#live-monitoring); `MODBUS-TCP` in [offline adapter tests](modbus-tcp-adapter.md). Not a device address. |
| `published_ms` | Integer, publication wall time in Unix milliseconds. |
| `evaluated_ms` | Integer or null before data, virtual milliseconds for simulation or Unix milliseconds for polling. Differences from `observed_ms` can include intra-poll latency. Zero is a real frame. |
| `health` | String: `""` before telemetry, `online` or `communication lost`. |
| `grid` | String: `unknown`, `connected`, `grid unavailable`, `voltage present, disconnected` or `disconnected, cause unknown`. |
| `baseline` | Boolean. True for status and the first accepted publication on each watch subscription, including after reconnection or resync. |
| `transition` | Null or an object with grid strings `from`, `to` and boolean `live`. Only act on `live: true` for a new confirmation. Getter confirmations and baseline signals are historical. |
| `measurements` | Object with the 17 base readings in the example, including boolean `RelayClosed`. Optional `BatteryTemperatureC` (unit `°C`) appears only when supplied by the daemon. |

Each measurement has `quality` (string), `observed_ms` (integer in the evaluation time domain or null), `value` (number, boolean or null) and `unit` (string). `valid` is usable, including `0` and `false`. `stale` preserves a historical value. `invalid` and `unavailable` have null values; invalid can retain an observation timestamp. Never infer freshness from wall time. Number values preserve the transmitted float64 without human rounding. `bool` means closed when true. W, V, A, Hz and % follow [measurement conventions](simulator.md#processing-contract), with phase keys numbered 1–3. Unknown numeric dictionary keys are not automatically added to schema 1.

## Watch records

`watch --json` streams immediately. A lifecycle line is a separate record **without** snapshot fields:

```json
{"schema":1,"type":"service_unavailable"}
{"schema":1,"type":"bus_unavailable"}
{"schema":1,"type":"resync"}
```

These respectively indicate missing/replaced service, unavailable session transport, or a gap/timeout requiring resubscription. Invalidate the last displayed snapshot. The next baseline is the connection/reconnection record, not a separate event. Do not compare sequence or owner across baselines. `evaluated_ms: null` marks an empty startup or reset, not an observation. A reset on the current subscription has `baseline: false`. The stream is not a lossless history. See [watch behavior](cli.md#follow-updates).

With optional `jq`, project a stream started before daemon startup to a shorter NDJSON view:

```sh
.build/deye-monitor watch --json | jq --unbuffered -c 'if .type == "snapshot" then {sequence,baseline,evaluated_ms,transition} else . end'
```

```json
{"schema":1,"type":"service_unavailable"}
{"sequence":"1","baseline":true,"evaluated_ms":null,"transition":null}
{"sequence":"2","baseline":false,"evaluated_ms":0,"transition":null}
{"sequence":"3","baseline":false,"evaluated_ms":5000,"transition":null}
{"sequence":"4","baseline":false,"evaluated_ms":10000,"transition":{"from":"connected","to":"grid unavailable","live":true}}
```

## Other results

- `sim list --json`: `type: "scenarios"`, `scenarios` array of strings from the service.
- `sim status --json`: `type: "simulation"`, `scenario` string and `state` string (`paused`, `playing`, `completed`).
- `diagnostics --json`: `type: "diagnostics"`, the same owner, source, sequence, timestamps, health and grid as a snapshot, plus `simulation` (null if unsupported, otherwise `scenario` and `state` read separately). Example:

```json
{"evaluated_ms":65000,"grid":"connected","health":"online","owner":":1.2","published_ms":1797173514172,"schema":1,"sequence":"15","simulation":{"scenario":"reference","state":"completed"},"source":"SIM:reference","type":"diagnostics"}
```

## Script examples

`jq` is optional. Check command success before acting; in Bash use `set -o pipefail` to propagate client errors through pipelines. Do not turn stale readings into current measurements.

```sh
.build/deye-monitor status --json | jq -e '.measurements.LoadW | select(.quality == "valid") | .value'
.build/deye-monitor status --json | jq -e '.measurements.BatteryPercent | select(.quality == "valid") | .value'
.build/deye-monitor status --json | jq -r '.health'
.build/deye-monitor watch --json | jq --unbuffered -c 'select(.schema == 1 and .type == "snapshot" and .transition.live == true) | {source,owner,sequence,transition}'
```
