# Read-only Modbus TCP adapter: evidence and limits

**No supported Deye profile yet.** The target is a SUN-12K-SG05LP3-EU through its Wi-Fi logger. The [installation report](hardware-validation.md#installation-report-2026-12-17) identifies logger firmware `DYDA_WiBLE_1.7.2`. One [approved TCP connection](hardware-validation.md#approved-tcp-connection-2026-12-17) succeeded on port 502 without sending application data. A separate [Modbus TCP version read](hardware-validation.md#approved-protocol-version-read-2026-12-17) succeeded with unit 1. The [outage sample](hardware-validation.md#approved-outage-sample-2026-12-17) looked correct to the owner; the owner confirmed approximate [restoration readings](hardware-validation.md#approved-restoration-sample-2026-12-17) and connected status. The bits moved together initially. A later [natural outage](hardware-validation.md#natural-grid-loss-2026-12-18) separated grid bit 2 from GEN bit 3. The [plan](plans/0.5.0-read-only-modbus-tcp-adapter.md) separates the transport milestone from enabling a logger.

## Source selection and safety

- [Explicit daemon selection](daemon.md#live-monitoring) binds the [live source](../internal/modbus/live.go) only to a numeric RFC 1918 IPv4 address, TCP 502, unit 1. Configuration does not dial. No discovery, arbitrary ranges, identity probing or automatic fallback. Only the paced path can use the private address. The synthetic two-block fixture remains loopback-only.
- The [shared transport](../internal/modbus/source.go) requires a caller deadline and complete block definitions. The live source always applies the [publication allowlist](#restricted-publication-boundary). `LIVE:SG05LP3` contains no address or serial. Both clients consume the same daemon grid evaluation; only GNOME may notify on enabled, confirmed changes.
- [Framing](../internal/modbus/frame.go) uses only the Go standard library. The only request is FC03 Read Holding Registers, never a write, diagnostic or control function. No arbitrary client API. A poll makes at most one connection. The original loopback fixture issues two serial requests; the candidate paced plans issue at most six. No retries inside the adapter, alternate protocols, ranges, ports or unit IDs. No address, credentials or serial in `MODBUS-TCP`, the source ID used by polling tests.

## What the references establish

| Evidence | Scope and limit |
| --- | --- |
| [MODBUS Application Protocol Specification V1.1b3](https://www.modbus.org/file/secure/modbusprotocolspecification.pdf), §§4.2–4.4, 6.3 p.15 and 7; [MODBUS Messaging on TCP/IP Implementation Guide V1.0b](https://www.modbus.org/file/secure/messagingimplementationguide.pdf), §3.1.3 p.5 | Standard encoding, zero-based PDU addresses, FC03 quantities, exceptions and MBAP envelope. Not a device map or multi-register word-order specification. |
| [Deye SUN-3/4/5/6/8/10/12K-SG05LP3-EU-SM2 datasheet](https://www.deyeinverter.com/deyeinverter/2026/09/14/BDatasheetSUN-3-12K-SG05LP3-EU-SM220260911en.pdf), filename date 20260911, technical data, Communication Interface | Lists WIFI, RS485 and CAN. Different suffix; no proof of logger protocol or register semantics for the target. |
| [Community-hosted Deye Modbus RTU Protocol V118](https://github.com/user-attachments/files/16597960/Deye.Modbus.protocol.V118.pdf), cover, PDF pp.5 and 20 | Generic three-phase entry and grid-side relay material, not an established match for SG05LP3-EU or its Wi-Fi transport. No relay bit adopted. |
| [ha-solarman deye_hybrid.yaml](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_hybrid.yaml), revision `84982c5be1cda2c9642d87dd37e2bffd4aef6b83`, lines 1–7, 790–798 and 889–896 | Community V118 reference and model-dependent grid/load scaling. Not evidence to select a variant. [MIT](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/license) requires retaining notices for copies or substantial portions. No implementation or tables imported. |
| [Discussion 1159](https://github.com/davidrapan/ha-solarman/discussions/1159), 15 and 20 September and October 2026 | Different 8K single-phase device, reports involving 1.6.2, 1.7.1 and 1.7.2 and TCP availability. `DYDA_WiBLE_1.6.2` is historical, not a current firmware measurement. This discussion alone does not establish the port. |

The specifications and vendor PDFs are references, not bundled assets or permission to redistribute them. No third-party code, new module, private capture or local configuration is part of the fixtures.

Standard TCP uses a seven-byte MBAP header including the unit, followed by the PDU. Serial RTU uses address and CRC framing; carrying an RTU frame over TCP does not make it MBAP. A proprietary logger envelope may wrap another protocol. None of these alternatives is detected or attempted. TCP alone does not authenticate a device.

The [relay and grid exchange review](hardware-validation.md#relay-and-grid-exchange-review) distinguishes the grid and GEN port flags and the three candidate power totals. The [625/690 comparison](hardware-validation.md#approved-grid-exchange-sample-2026-12-17) matched the displayed 2.74 kW import. Zero and export are unverified. Only the previously sampled exchange bracket is used.

## Provisional SG05LP3 replay

The [adapter decoder](../internal/modbus/sg05lp3.go) consumes one cycle of FC03 payloads, not network frames. Both fixed plans decode the grid relay and three phase voltages before reading other blocks. The [replay tests](../internal/modbus/sg05lp3_replay_test.go) use the outage, restoration and first and last charging trial samples from the [installation observations](hardware-validation.md). Timestamps model the one-second request spacing, not the real intervals between sessions. No endpoint, serial, packet capture or selectable read plan is included.

- Interpret big-endian words 598–600 as ordered input voltages in tenths of V, 588 as SOC in percent and 590 as signed W (negative charge, positive discharge). The processor validates SOC. Synthetic arithmetic boundaries do not establish device sentinel rules.
- For the provisional load estimate, require 653 and 659 in the same cycle, low word first, high word zero and low sign bit clear. Use the earlier receipt for age. This does not establish atomicity, full-width encoding or whole-home coverage.
- The live mapping uses only bit 2 of 552 for the grid relay. Ignore bit 3 (GEN/Smart Load) for grid decisions. The [flag tests](../internal/modbus/sg05lp3_test.go) cover dry contacts at bits 7 and 8: neither affects bit 2. Wrong-length replies or bits outside `0x019F` invalidate the decoded relay, superseding cached evidence. See the [public SG05LP3 evidence](hardware-validation.md#public-sg05lp3-relay-evidence) and [relay decision review](hardware-validation.md#relay-decision-review-offline). The [grid tests](../internal/modbus/sg05lp3_grid_test.go) vary the two bits independently using synthetic cases, not additional hardware evidence. The shared processor still owns grid decisions: contradictory evidence gives unknown, and a timeout cannot confirm an outage.
- Replay the separate grid comparison as three strictly ordered receipts, 690 → 625 → 690. Require both high words to be zero and the low sign bit clear; use the earliest receipt for age. The positive sample yields 2742 W import. Zero is tested synthetically and never means grid loss. Nonzero high words, ambiguous signs and incomplete reads yield no import update. Export is unavailable, not inferred zero.
- Missing blocks do not refresh cached measurements. Wrong-sized non-relay payloads are omitted by the decoder. Solar and other unsupported fields stay unavailable. Independent observation sessions start fresh baselines, not artificial alerts.

The [private-bus replay](hardware-validation.md#private-bus-sg05lp3-replay) exercises these conversions through the paced scheduler, processor, CLI and GJS without opening a logger socket. The existing loopback tests separately cover framing and TCP failure.

The [publication filter](#restricted-publication-boundary) passes the relay independently of whether passive recording is enabled. The two-block loopback guard and default four-second deadline are unchanged. The separate [paced schedule](daemon.md#lifecycle-and-scheduling) bounds each live cycle. Nine one-second-spaced requests would already consume eight seconds before the final reply, so the exchange sample is not appended to that cycle.

## Alternating acquisition plans

The private [paced executor](../internal/modbus/paced.go) and [transport](../internal/modbus/source.go) share the existing MBAP validator. The [fixed plans](../internal/modbus/sg05lp3.go) serve the restricted live source and an injected [SIM fixture](../internal/modbus/sg05lp3_plan_test.go). Both plans decode register 552 from the existing first request, retaining its receipt time independently of the later phase readings. A separate [six-cycle hardware trial](hardware-validation.md#approved-alternating-trial-2026-12-17) validated 33 replies with the earlier, narrower plans. The [additional comparison](hardware-validation.md#additional-measurement-comparison-2026-12-18) sampled the new blocks separately. The combined schedule below has been verified offline only.

| Plan | FC03 requests in order (decimal wire offsets) | Normal cadence |
| --- | --- | --- |
| Core | 552, 598–600, 650–653, 656–659, 586–588, 590–591 | First and every other slot |
| Exchange | 552, 598–600, 690, 625, 690, 609 | Next slot after a complete core read with usable load |

Each range denotes one contiguous request. Both plans use six requests. Grid frequency follows the import bracket so its failure cannot discard a completed import. No gap filling or speculative reads. Load precedes battery in this design, unlike the original hardware trial. The two plans each start with relay and all three phases; they are not two concurrent schedulers.

- The paced daemon starts slots at least 10 s apart. The adapter spaces request starts at least 1 s apart and limits the dial and each request to 3 s or the remaining overall deadline, whichever is shorter. The full attempt, including waits, is capped at 8 s. Cancellation interrupts spacing or blocked I/O and discards the cycle.
- Failure before both initial replies validate returns a failed acquisition. Never publish a fresh relay by itself against cached phase values after a failed phase read. After both replies, a later wire failure stops the plan, preserving complete fields only. The processor treats this as online partial data. Repeated partial reads can starve exchange; old import still expires.
- Each attempt builds fresh decoder state. An incomplete load pair or inconsistent exchange bracket cannot refresh the respective timestamp. Retain earlier values only through the processor. At normal cadence relay and phases refresh about every 10 s, total and phase loads, battery, import and grid frequency about every 20 s. These are independently timed samples, not a simultaneous power balance. Freshness remains 30 s per field.
- After exchange, a failed or incomplete core attempt, or a gap of at least two nominal slots since core start, prioritize core. There is no retry inside a slot. Backoff and recovery remain daemon responsibilities.

[Wire tests](../internal/modbus/paced_test.go) run `NewPacedPolling` with the unscaled schedule under virtual time. They check literal requests and timestamps, reject non-loopback configuration, interrupt pacing and blocked reads, preserve good fields after a later exception and verify aging, backoff and core-first recovery. The independent [client replay](hardware-validation.md#private-bus-sg05lp3-replay) tests display and alert decisions without a transport. Neither enables a hardware profile or production notifications.

## Restricted publication boundary

The private [SG05LP3 filter](../internal/modbus/restricted.go) sits between the candidate source and the shared processor. The live constructor returns only this filtered path. It preserves source identity, transport errors and original receipt times. It starts with an empty measurement set, so adding a decoder field cannot silently expose it to clients.

- Pass through inverter-visible total and phase loads, SOC, battery temperature, voltage and signed current, L1–L3 grid voltages, grid frequency and positive import. A missing block ages independently. A decoded zero or negative import is explicitly invalid in this restricted path, not evidence of a verified zero, export or outage. This supersedes a prior positive value rather than displaying it as current. The unrestricted synthetic replay still exercises valid zero flow.
- Pass through the grid relay with a complete same-cycle phase block. Invalid relay flags replace older evidence. GEN and dry contacts are not grid inputs. The daemon applies the [shared policy](deye-monitor-architecture.md#reading-the-top-bar); a failed prefix is communication loss, not an open relay. No additional requests are needed.
- Pass through both battery power magnitudes from register 590 with the same receipt time. The [full-SOC comparison](hardware-validation.md#approved-battery-pairs-2026-12-17) supports discharge even at 100% SOC. Do not apply an idle threshold or infer grid state from battery direction. Export, PV and all other unlisted fields remain unavailable.

The [restricted integration test](../internal/modbus/restricted_integration_test.go) uses the real pacing intervals, in-memory FC03 frames and a private bus. It verifies the compiled CLI and recording GJS client together. It exercises the live constructor with an injected in-memory dialer, never the physical network.

## Additional SG05LP3 readings under review

The [detail decoder](../internal/modbus/sg05lp3_details.go) supplies the grouped core readings and exchange frequency. It uses the existing six-request FC03 transport in [synthetic wire tests](../internal/modbus/sg05lp3_details_test.go) and a [private-bus client comparison](../internal/modbus/sg05lp3_details_integration_test.go). No new D-Bus fields are needed. The [one-shot comparison](hardware-validation.md#additional-measurement-comparison-2026-12-18) returned six replies. The owner confirmed the readings approximately. Another physical read requires fresh approval.

Candidate decimal offsets from [V105.1, pp. 32–37](https://github.com/user-attachments/files/16798469/MODBUS.RTU.V105.1-20231006.pdf) and the [pinned three-phase community definition](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_p3.yaml), not verified firmware behavior:

| FC03 block | Comparison only |
| --- | --- |
| 552 | Raw relay flags in the historical detail comparison; the live plans also read the required phase block. |
| 609 | Grid-side frequency, unsigned × 0.01 Hz per the community definition, not load frequency 655 or a configured setpoint. |
| 650–653 then 656–659 | L1, L2, L3 and total active load consumption in W, corresponding low and high words six offsets apart. Not UPS output or inferred shares of total. Require zero high word and nonnegative signed low word for each pair; timestamp each from the first block. |
| 587–588 | Battery 1 voltage × 0.01 V (low-voltage hypothesis, not the 0.1 V high-voltage scale) and SOC %. |
| 590–591 | Signed battery power W and signed battery 1 current × 0.01 A. Check positive discharge and negative charge independently; do not compute current from power. |

The two load blocks are not atomic. Missing pairs cannot refresh old samples. The display comparison supports the observed scales and positive discharge sign. Charging current direction, nonzero L3 load, measurement boundary, sentinel codes and frequency with absent input remain unverified. Solar and export are outside this comparison. The normal daemon retains its existing publication allowlist.

## Battery temperature

[V105.1 p. 32](https://github.com/user-attachments/files/16798469/MODBUS.RTU.V105.1-20231006.pdf) identifies battery 1 temperature at 586, range 0–3000, resolution 0.1 °C. The [pinned community definition](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_p3.yaml) suggests subtracting 1000 before dividing by 10. The owner confirmed 18.8 °C in a separate [one-shot comparison](hardware-validation.md#battery-temperature-sample-2026-12-18). The live adapter rejects raw values above 3000 and converts to a signed integer before subtracting 1000. It publishes `BatteryTemperatureC` from the same reply as voltage and SOC. Sensor location and absent-sensor codes remain unknown.

## Mapping and fixture provenance

**Every Deye row below is unsupported for production.** The following synthetic layout is separate from the provisional SG05LP3 replay. Its addresses, scales, signs and sentinel rules are not device evidence.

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

## Two-block loopback acquisition and publication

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
go test -count=1 -timeout=30s -run TestSG05LP3 ./internal/modbus
go test -race -count=20 -timeout=60s -run TestSG05LP3Paced ./internal/modbus
go test -race -tags=integration,extension -count=1 -timeout=50s -run 'Test(RestrictedSG05LP3|SG05LP3FullSOC)' ./internal/modbus
go test -count=1 -timeout=30s -run 'Test(Frames|Boundaries|Configuration)$' ./internal/modbus
go test -race -count=20 -timeout=60s -run 'Test(Acquisition|Interrupt)$' ./internal/modbus
go test -tags=integration -count=1 -timeout=90s -run TestPollingCLI ./internal/modbus
go test -tags=integration,extension -count=1 -timeout=90s -run TestPollingExtension ./internal/modbus
```

- [Frame tests](../internal/modbus/frame_test.go) compare exact requests, deliver one byte at a time, cut every prefix and mutate headers, counts and exceptions. [Source tests](../internal/modbus/source_test.go) check all expected readings, signed and multiword limits, invalidity, contradictory evidence, late responses, cancellation, expiry and recovery using virtual time and in-memory streams.
- [Private-bus integration](../internal/modbus/integration_test.go) runs the real polling service against a loopback peer and compares compiled CLI watch/status, diagnostics and [GJS](../internal/modbus/extension_test.go) by owner and sequence. It shortens freshness to half a slot to observe expiry on the next failure. It checks competing ownership, no client-driven reads, no transition on loss, empty restart and shutdown. The GJS recording sink stays silent through the timeout and stale readings. Two display edits per online check reuse the same publication, connection and subscription within the counted read window. GJS is not Shell rendering. `make review-shell` is a separate [isolated SIM review](gnome-shell-extension.md#actual-shell-review).
- A missing prerequisite is a test environment failure, not permission to try another address or the normal bus. A request mismatch means check the handwritten plan and MBAP lengths; a timeout means check the fake peer and shared budget, not the grid. Unsupported simulation controls are expected for polling. `make sim` checks playback only.

## Before claiming production support

The [0.7.0 validation record](hardware-validation.md) tracks offline checks, suspend handling and outstanding installation evidence. Documentation is not permission to contact a device. The restricted opt-in does not establish production support.

1. Obtain a shareable vendor reference identifying the exact model, inverter and logger firmware applicability, supported local protocol, port and unit conventions. Require revision/page evidence for permitted read functions, block boundaries, published-to-wire numbering, ordering, scales, signedness, sentinels and actual relay semantics. Leave unsupported fields absent.
2. Request only sanitized, permitted request/response bytes paired with independent display observations and relative times. Exclude network details, identifiers, secrets, unrelated registers and private captures. Check fixture redistribution rights. Review fixed ranges and configuration separately before expanding the live scope.
3. **Only after separate authorization**, compare a reviewed daemon-only read plan against the installed inverter. No probing, writes, configuration changes or induced outages. Verify framing, budget, safe polling rate, freshness, phase order, input measurement location, inverter-visible load coverage, CT direction, zero flow, import/export, PV, SOC, battery current and charge/discharge in naturally observed states.
4. Independently compare relay open/closed, voltage return before reconnection, absent phases and communication gaps when observable. Reassess illustrative 10/180 V thresholds, confirmation and recovery; keep unobserved states explicitly provisional. Record sanitized results by model and firmware, not as blanket Deye support.
