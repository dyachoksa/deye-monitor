# Read-only Modbus TCP adapter: offline evidence

**No supported Deye profile yet.** The target is a SUN-12K-SG05LP3-EU through its Wi-Fi logger. Neither standard Modbus TCP nor port 502, unit, current firmware or register layout is established for this installation. No physical reads have been made for this work. The [plan](plans/0.5.0-read-only-modbus-tcp-adapter.md) separates the transport milestone from enabling a logger.

## Source selection and safety

- The shipped `deye-monitord` accepts exactly one `--simulate NAME` (15 scenarios, five-second default, optional `--paused`). Missing, duplicate, unknown and hardware options fail before bus access. The base unit selects nothing. There is **no** endpoint flag, device default, environment override, discovery or automatic fallback. Do not use the fixture addresses on a device.
- Only the daemon may acquire logger data. Tests construct its polling service **instead** of playback. The [source](../internal/modbus/source.go) is private; only `_test.go` supplies a profile. It requires numeric loopback, nonzero port, unit 1–247, a clock, two complete range/decoder definitions and a caller deadline before dialing. Tests allocate an ephemeral port. No production read ranges are authorized.
- [Framing](../internal/modbus/frame.go) uses only the Go standard library. The only request is FC03 Read Holding Registers, never a write, diagnostic or control function. No arbitrary client API. A poll makes at most one connection and two serial requests. No retries inside the adapter, alternate protocols, ranges, ports or unit IDs. No address, credentials or serial in `MODBUS-TCP`, the source ID used by polling tests.

## What the references establish

| Evidence | Scope and limit |
| --- | --- |
| [MODBUS Application Protocol Specification V1.1b3](https://www.modbus.org/file/secure/modbusprotocolspecification.pdf), §§4.2–4.4, 6.3 p.15 and 7; [MODBUS Messaging on TCP/IP Implementation Guide V1.0b](https://www.modbus.org/file/secure/messagingimplementationguide.pdf), §3.1.3 p.5 | Standard encoding, zero-based PDU addresses, FC03 quantities, exceptions and MBAP envelope. Not a device map or multi-register word-order specification. |
| [Deye SUN-3/4/5/6/8/10/12K-SG05LP3-EU-SM2 datasheet](https://www.deyeinverter.com/deyeinverter/2026/09/14/BDatasheetSUN-3-12K-SG05LP3-EU-SM220260911en.pdf), filename date 20260911, technical data, Communication Interface | Lists WIFI, RS485 and CAN. Different suffix; no proof of logger protocol or register semantics for the target. |
| [Community-hosted Deye Modbus RTU Protocol V118](https://github.com/user-attachments/files/16597960/Deye.Modbus.protocol.V118.pdf), cover, PDF pp.5 and 20 | Generic three-phase entry and grid-side relay material, not an established match for SG05LP3-EU or its Wi-Fi transport. No relay bit adopted. |
| [ha-solarman deye_hybrid.yaml](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_hybrid.yaml), revision `84982c5be1cda2c9642d87dd37e2bffd4aef6b83`, lines 1–7, 790–798 and 889–896 | Community V118 reference and model-dependent grid/load scaling. Not evidence to select a variant. [MIT](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/license) requires retaining notices for copies or substantial portions. No implementation or tables imported. |
| [Discussion 1159](https://github.com/davidrapan/ha-solarman/discussions/1159), 15 and 20 September and October 2026 | Different 8K single-phase device, reports involving 1.6.2, 1.7.1 and 1.7.2 and TCP availability. `DYDA_WiBLE_1.6.2` is historical, not a current firmware measurement. Port 502 is a candidate only. |

The specifications and vendor PDFs are references, not bundled assets or permission to redistribute them. No third-party code, new module, private capture or local configuration is part of the fixtures.

Standard TCP uses a seven-byte MBAP header including the unit, followed by the PDU. Serial RTU uses address and CRC framing; carrying an RTU frame over TCP does not make it MBAP. A proprietary logger envelope may wrap another protocol. None of these alternatives is detected or attempted. TCP alone does not authenticate a device.

## Mapping and fixture provenance

**Every Deye row below is unsupported**: production function, published numbering, wire offset, width, signedness, byte and word order, scale, units, direction, validity and sentinel rules are unknown for this target. Confidence in a production mapping: none. The engineering outputs are project conventions, not verified device meanings.

The remaining columns define an original **synthetic test specification only**. [Handwritten hex](../internal/modbus/profile_test.go) has no capture or identifying metadata to sanitize. No encoder generates expected data. Unit 7, FC03 for every row, A = wire `0x1000` count 11 and B = `0x2000` count 5. Offsets below are zero-based hexadecimal wire bases plus decimal register indices, not published register numbers or 4xxxx notation. Big-endian bytes, high word first; U/S denote unsigned/two's-complement bit widths. Scale ×1 unless shown. No reserved codes except those stated. Signed splits take the indicated magnitude, zero on the opposite side, both zero at zero.

| Reading | Deye | Synthetic wire | Interpretation | Expected |
| --- | --- | --- | --- | --- |
| LoadW | Unsupported | A+0–1 U32 | inverter-visible active load, not whole home | 1200 W |
| PhaseLoadW1 | Unsupported | A+2 U16 | L1 load | 300 W |
| PhaseLoadW2 | Unsupported | A+3 U16 | L2 load | 400 W |
| PhaseLoadW3 | Unsupported | A+4 U16 | L3 load | 500 W |
| GridImportW | Unsupported | A+5 S16 | positive part, from grid | 0 W |
| GridExportW | Unsupported | A+5 S16 | negative magnitude, to grid | 100 W |
| RelayClosed | Unsupported | A+6 U16 | 0 open, 1 closed, all others invalid | true |
| GridV1 | Unsupported | A+7 U16 | L1 input ÷10 | 230 V |
| GridV2 | Unsupported | A+8 U16 | L2 input ÷10 | 231 V |
| GridV3 | Unsupported | A+9 U16 | L3 input ÷10 | 229 V |
| GridHz | Unsupported | A+10 U16 | grid input ÷100 | 50 Hz |
| BatteryPercent | Unsupported | B+0 U16 | SOC, `ffff` invalid; processor checks 0–100 | 65% |
| BatteryV | Unsupported | B+1 U16 | battery ÷10 | 51.2 V |
| BatteryA | Unsupported | B+2 S16 | ÷10, positive discharge | −12.3 A |
| ChargeW | Unsupported | B+3 S16 | positive part, into battery | 250 W |
| DischargeW | Unsupported | B+3 S16 | negative magnitude, out of battery | 0 W |
| SolarW | Unsupported | B+4 U16 | generation | 1500 W |

No totals are inferred from phases or incomplete inputs. Neither grid flow, zero import nor voltage alone substitutes for the relay.

## Acquisition and publication

`session.Serve` must win ownership before `daemon.NewPolling`'s service runs. Each acquisition uses one four-second budget including dial and both blocks. The socket deadline is absolute; cancellation closes blocked I/O. Every exit closes the stream, so a late reply cannot enter a new poll. A short request write fails. Each range must fit 16-bit addressing and contain 1–125 registers; the reply PDU buffer is 252 bytes. Read the full header and declared PDU, checking transaction (1 then 2), protocol zero, unit, exact length, function and byte count. An exception must have function `83` hex and one nonzero code; no exception produces measurements.

| Result | Source and processor behavior |
| --- | --- |
| Complete block | Timestamp once after full validation using host receipt time, not an assumed device clock. Decode whole fields only. Valid zero and false survive. An invalid sample replaces prior data, unlike an absent field. |
| B fails after A | Stop, return A with nil error, health online. B is absent, not refreshed. Its previous values age independently or remain unavailable if never observed. No combining cached words. Repeated partial success does not trigger failure backoff. |
| Dial or A fails | No later request. Return error; `Processor.Poll` discards the acquisition, reports communication lost and ages previous readings. Explicit shutdown cancellation aborts even after A. |
| Retry and recovery | One five-second completion-relative loop; retry failures after 2, 4, then 8 slots capped, calling `Age` between attempts. Default freshness expires at 15 seconds; stale history retains its timestamp. Success restores cadence. |

Only the shared processor validates engineering ranges, evaluates grid evidence and confirms changes. Loss can coexist with still-fresh previous grid evidence; gaps and recovery do not confirm an outage. The service publishes [Monitor1](dbus-api.md), not Simulation1. A new owner restarts at empty sequence `1`. [Schema 1](cli-json.md) is unchanged. Unix observation times can predate evaluation within a poll. Positive age cannot distinguish latency from retained data, so non-SIM clients show age without claiming retention. There is no per-block success flag.

## Offline reproduction

From the repository root with the Go toolchain and dependencies already cached, use `GOPROXY=off` and `DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent` in the test shell. Tests create their own buses. Integration needs `dbus-daemon`, local sockets and loopback; the extension comparison also requires GJS. No desktop, unit activation, device or account is needed.

```sh
make check test-race test-integration test-integration-race
make check-extension
```

Focused equivalents without Make:

```sh
go test -count=1 -timeout=30s -run 'Test(Frames|Boundaries|Configuration)$' ./internal/modbus
go test -race -count=20 -timeout=60s -run 'Test(Acquisition|Interrupt)$' ./internal/modbus
go test -tags=integration -count=1 -timeout=90s -run TestPollingCLI ./internal/modbus
go test -tags=integration,extension -count=1 -timeout=90s -run TestPollingExtension ./internal/modbus
```

- [Frame tests](../internal/modbus/frame_test.go) compare exact requests, deliver one byte at a time, cut every prefix and mutate headers, counts and exceptions. [Source tests](../internal/modbus/source_test.go) check all expected readings, signed and multiword limits, invalidity, contradictory evidence, late responses, cancellation, expiry and recovery using virtual time and in-memory streams.
- [Private-bus integration](../internal/modbus/integration_test.go) runs the real polling service against a loopback peer and compares compiled CLI watch/status, diagnostics and [GJS](../internal/modbus/extension_test.go) by owner and sequence. It shortens freshness to half a slot to observe expiry on the next failure. It checks competing ownership, no client-driven reads, no transition on loss, empty restart and shutdown. The GJS recording sink stays silent through the timeout and stale readings. Two display edits per online check reuse the same publication, connection and subscription within the counted read window. GJS is not Shell rendering. `make review-shell` is a separate [isolated SIM review](gnome-shell-extension.md#actual-shell-review).
- A missing prerequisite is a test environment failure, not permission to try another address or the normal bus. A request mismatch means check the handwritten plan and MBAP lengths; a timeout means check the fake peer and shared budget, not the grid. Unsupported simulation controls are expected for polling. `make sim` checks playback only.

## Before enabling a profile and future 0.7.0 comparison

1. Obtain a shareable vendor reference identifying the exact model, inverter and logger firmware applicability, supported local protocol, port and unit conventions. Require revision/page evidence for permitted read functions, block boundaries, published-to-wire numbering, ordering, scales, signedness, sentinels and actual relay semantics. Leave unsupported fields absent.
2. Request only sanitized, permitted request/response bytes paired with independent display observations and relative times. Exclude network details, identifiers, secrets, unrelated registers and private captures. Check fixture redistribution rights. Review fixed ranges and configuration separately before any live option is introduced.
3. **Only after separate authorization**, compare a reviewed daemon-only read plan against the installed inverter. No probing, writes, configuration changes or induced outages. Verify framing, budget, safe polling rate, freshness, phase order, input measurement location, inverter-visible load coverage, CT direction, zero flow, import/export, PV, SOC, battery current and charge/discharge in naturally observed states.
4. Independently compare relay open/closed, voltage return before reconnection, absent phases and communication gaps when observable. Reassess illustrative 10/180 V thresholds, confirmation and recovery; keep unobserved states explicitly provisional. Record sanitized results by model and firmware, not as blanket Deye support.
