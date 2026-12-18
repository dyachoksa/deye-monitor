# Hardware validation and reliability

**0.8.0 closed with limitations (2026-12-18).** The [bounded live observation](#bounded-live-observation-2026-12-18) and [post-wake recovery](#post-wake-network-recovery-2026-12-18) support restricted live monitoring on this installation. Neither proves relay semantics or recovery from a logger-side timeout. Live grid evaluation and alerts were disabled at closure. The later [natural grid loss](#natural-grid-loss-2026-12-18) corroborated the relay mapping on this installation. All approvals are exhausted.

## 0.7.0 validation summary

**2026-12-17 · Modbus TCP version read verified · Not ready for production.** Target: SUN-12K-SG05LP3-EU with Wi-Fi logger. One protocol version matched. Two six-request samples succeeded during reported outage and restoration; the owner reported qualitative agreement for the outage and confirmed the approximate restoration readings and display status. No production profile. The 0.7.0 executable required explicit simulation. See the [plan](plans/0.7.0-hardware-validation-and-reliability.md) and [adapter evidence](modbus-tcp-adapter.md). This is not a release or a compatibility claim.

## 0.8.0 offline follow-up

The [live daemon option](daemon.md#live-monitoring) reuses the previously sampled plans and restricted fields. These offline tests did not use hardware. The historical SIM fixture results below are distinct from the current [CLI/GJS comparison](../internal/modbus/restricted_integration_test.go), which injects in-memory replies into the live source on a private bus. The [recovery rehearsal](#recovery-rehearsal-and-proposed-checks) now also uses that binding offline. A [short clock interruption](../internal/daemon/resume_test.go) resets the pending exchange even when the gap is shorter than two slots.

[Post-wake network recovery](#post-wake-network-recovery-2026-12-18) was observed on this installation. Relay identification was open at this stage. Follow the [separate approval procedure](#hardware-procedure-requires-fresh-approval); continuous operation cannot enforce those session ceilings.

## Bounded live observation (2026-12-18)

**Normal polling and client agreement observed; recovery inconclusive.** The owner approved one [natural communication gap session](#hardware-procedure-requires-fresh-approval), including one conditional recovery attempt. A temporary daemon build based on `0a62a7d` enforced the limits with Linux boot time and used the alternating FC03 plans (TCP 502, unit 1). It stopped at 12 attempts after 114.110 s of acquisition, below 120 s and 72 requests. All 66 replies validated on 12 closed connections. No failures, retries, writes, induced faults or suspend. The temporary build was removed; approval is exhausted.

| Core completed (s) | Load (W) | SOC (%) | Discharge (W) | Following exchange completed (s) |
| ---: | ---: | ---: | ---: | ---: |
| 5.095 | 298 | 99 | 404 | 14.076 |
| 25.410 | 292 | 99 | 398 | 34.098 |
| 45.088 | 287 | 99 | 407 | 54.089 |
| 65.109 | 292 | 99 | 392 | 74.100 |
| 85.228 | 283 | 99 | 391 | 94.099 |
| 105.146 | 304 | 99 | 390 | 114.110 |

The compiled CLI and recording GJS client agreed on the empty baseline and 12 online publications over a private bus, including sequence, values, quality and observation times. Load remained valid on exchanges (11.979–12.020 s old). All three phase inputs read 0 V throughout. Import was initially unavailable and then invalid under the positive-only policy, not a confirmed zero or export. Relay stayed unavailable, grid unknown, no transitions or recorded alerts. The recording client did not exercise native Shell delivery.

**Owner confirmation after the session:** Utility power had recently failed and the inverter was operating off-grid. The owner confirmed approximately 0.3 kW load, 99% SOC and 0.4 kW discharge, consistent with the sampled ranges. These were rounded comparisons, not time-aligned display samples. The logger remained reachable during the reported outage. The session did not capture the transition or independently identify the grid relay bit.

## Owner-initiated suspend (2026-12-18)

**Sleep detected and old readings cleared; reconnection not verified.** A separately approved temporary daemon build used the [normal owner-initiated sleep procedure](#hardware-procedure-requires-fresh-approval) on a private bus. Limits: 180 s including sleep, 8 attempts, 48 FC03 requests, at most two attempts after wake and stop on the first transport error. No settings changes or induced faults. The temporary build was removed and approval is exhausted.

| Elapsed (s) | Observation |
| ---: | --- |
| 5.153 | Core closed, 6/6 replies validated. Load 400 W, SOC 98%, discharge 511 W, all three phase inputs 0 V. |
| 14.074 | Exchange closed, 5/5 replies validated. Import invalid under the positive-only policy. Load still valid at 11.926 s old. |
| 64.393 | Detected 42.290 s of sleep between acquisitions. The first post-wake attempt failed before another FC03 request. Stopped at 3 attempts and 11 requests without retrying. |

CLI and recording GJS client agreed on all four publications under the same owner: empty baseline, two online snapshots, then `communication lost` with measurements unavailable. Grid remained unknown, with no transitions or recorded alerts. The failure log does not identify the cause. The bounded stop prevented observing normal backoff and recovery. Sleep during an acquisition and native Shell delivery were not tested here.

## Post-wake network recovery (2026-12-18)

**The daemon recovered on its first scheduled retry without restarting.** The owner separately approved the [extended sleep recovery procedure](#hardware-procedure-requires-fresh-approval). A temporary daemon build capped the session at 180 s including sleep, 8 attempts and 48 FC03 requests. Only transient post-wake dial failures could retry, at most twice. The daemon's normal poller scheduled the retry. The temporary guard enforced the limits and stopped on the first successful post-wake core.

| Elapsed (s) | Observation |
| ---: | --- |
| 0.006–14.079 | Publications 1–3: empty baseline, core and exchange. All 11 replies validated. Load 359 W, SOC 97%, discharge 469 W. Import invalid on exchange. |
| 59.702 | Detected 38.242 s of sleep between acquisitions. The first post-wake TCP dial failed with `network-unreachable` before sending any request. Publication 4 reported communication lost with all measurements unavailable. |
| 69.718 | Publication 5 aged the empty cache. No dial, request or timestamp refresh. |
| 79.721–85.898 | Retry started 20.019 s after the failed attempt. All six core replies validated. Publication 6 was online with fresh load 333 W, SOC 97%, discharge 447 W and no retained import. |

The CLI and recording GJS client matched on all six publications under one private-bus owner. Grid stayed unknown, with no transition or recorded alert. All phase inputs read 0 V before and after sleep. The session ended after 4 attempts and 17 validated replies to 17 requests, with no writes, forced sleep or induced faults. The temporary build was removed and approval is exhausted.

This verifies recovery from one real post-wake network failure, not a logger-side timeout, a second retry, sleep during acquisition, sustained operation after recovery or native Shell delivery. The error category applies only to this run; the [earlier failure](#owner-initiated-suspend-2026-12-18) was not classified.

## First local preview

The offline build round is complete. [make preview](../README.md#first-local-preview) produced Linux amd64 binaries and a GNOME Shell 51 ZIP without installation or publication. The packaged daemon rejected an omitted source, served `SIM:reference` to the packaged CLI over a private bus and shut down cleanly. The ZIP passed integrity and content checks for the modules, metadata, stylesheet, icons, schema and Ukrainian translation. `make check test-race sim`, `make test-integration`, `make test-integration-race` and `make check-extension` passed. The notification failure warning is an intentional test. No new native Shell review was performed.

**Milestone closed with limitations (2026-12-18).** Closure covers the validation work, not a production release. This preview does not monitor hardware. Independent relay identification, recovery after a real communication failure and physical suspend/resume carry into [0.8.0](roadmap.md). The [planned reopening](#approved-planned-pause-2026-12-17) and controlled-clock tests do not replace those observations. No earlier approval carries forward.

## Installation report (2026-12-17)

Owner-reported versions, not independently read by the daemon:

| Component | Displayed version |
| --- | --- |
| Wi-Fi logger module | `DYDA_WiBLE_1.7.2` |
| Inverter protocol | `0104` |
| MAIN | `2107-1175-1809` |
| HMI | `1001-C05F` |
| Lithium battery | `0000` |
| LCD type | `0102` |
| Arc board firmware | `D20A` |

The owner reported no electricity at the time. No simultaneous phase voltages, relay indication or logger samples were recorded. This report alone does not establish grid state, logger reachability or a transition. Protocol version `0104` does not identify the logger transport or Modbus unit.

### Approved TCP connection (2026-12-17)

One connection to the owner-specified local endpoint on TCP port 502 succeeded in 96.9 ms and closed cleanly (3 s timeout). A temporary build overlay for `deye-monitord` performed only a numeric IPv4 dial and close. No application payload, retry, discovery or other port. The overlay and binary were removed. This establishes reachability at that instant only, not device identity, Modbus framing, unit, grid state or register-read latency. Approval was limited to this attempt and is exhausted.

### Approved protocol version read (2026-12-17)

The community-hosted [Modbus RTU V105.1, §5.1, pp. 4–5](https://github.com/user-attachments/files/16798469/MODBUS.RTU.V105.1-20231006.pdf) lists FC03 for intrinsic attributes, address 001 as Modbus address (1–247), 002 as protocol version and 003 onward as serial data. The [three-phase community profile, lines 1–78](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_p3.yaml#L1-L78) uses wire offset `0x0002` for the version. Its stated tests cover SG04LP3 and SG01HP3, not this SG05LP3. These references are related, not independent hardware evidence. RTU documentation does not establish TCP support.

The owner reported `Modbus SN: 0` and separately approved one request using TCP unit `1`. A temporary `deye-monitord` build used the existing [MBAP validator](../internal/modbus/frame.go) on port 502: transaction 1, FC03, offset `0x0002`, count 1, shared 3 s deadline. The validated reply returned `0x0104`, matching the owner-reported `0104`. Elapsed time including connect: 965.8 ms. No retry, alternate unit, serial-number read or write. The connection closed and the temporary build was removed. Approval is exhausted.

Unit `1` worked for this request. This does not explain the displayed `0`, prove how the logger routes units or establish a safe polling cadence or telemetry map.

### Approved outage sample (2026-12-17)

The owner reported another utility outage and no current solar generation. Neither is a logger measurement. Omit PV from this check; do not substitute a measured zero or claim PV validation. Compare with the inverter display only while conditions are stable. Record display units, arrows and relative timing. If the grid returns, do not mix states or repeat the run automatically.

Candidate FC03 wire offsets in decimal from [V105.1](https://github.com/user-attachments/files/16798469/MODBUS.RTU.V105.1-20231006.pdf), not an established SG05LP3 map:

- p. 32: 552 (one word), AC relay flags, bit 2 candidate grid relay. An outage report alone cannot verify this bit.
- p. 33: 598–600 (three words), grid A/B/C at 0.1 V per count. Three zeros cannot establish phase order or scale. 588 (one word), battery 1 SOC; 590 (one word), signed battery power, scale and direction unresolved.
- pp. 36–37: 653 and 659 (one word each), candidate total active load low/high words in W, not UPS load at 643. Inspect separately acquired words as provisional only; not an atomic sample. Do not infer whole-home coverage.

A temporary daemon build used the existing MBAP validator on one approved TCP 502 connection, unit 1. All six FC03 requests succeeded, spaced at least one second between starts (3 s request limit, 20 s overall including dial). No retries, alternative ranges, writes or follow-up polling. Connection closed, temporary build removed and approval exhausted.

| Receipt since start | Offset | Raw hex | Candidate interpretation |
| --- | --- | --- | --- |
| 0.066 s | 552 | `0001` | Bit 2 clear, possibly grid relay open |
| 1.068 s | 598–600 | `0000 0000 0000` | 0 V on all inputs if valid |
| 2.062 s | 588 | `005C` | 92% SOC |
| 3.061 s | 590 | `0346` | +838 counts; 838 W if 1 W/count, direction unverified |
| 4.058 s | 653 | `02D8` | Load low word 728 |
| 5.066 s | 659 | `0000` | High word 0; tentative combined load 728 W |

Individual request times were 50.5–62.4 ms. This is one sequence, not a sustained polling test. The readings are consistent with the reported outage, not proof of relay semantics or a confirmed transition. The owner said the results looked correct but supplied no time-aligned values or independent relay indication. Do not infer conversion losses from non-simultaneous power samples.

### Approved restoration sample (2026-12-17)

After the owner reported restored utility power, a separately approved temporary daemon build repeated the same six FC03 requests once under the outage run's limits. All succeeded on one connection (54.2–63.9 ms per request, 5.132 s overall). No retries or writes. Connection closed, temporary build removed and approval exhausted.

| Receipt since start | Offset | Raw hex | Candidate interpretation |
| --- | --- | --- | --- |
| 0.129 s | 552 | `000D` | Bits 2 and 3 both set, previously clear |
| 1.131 s | 598–600 | `081E 0858 0851` | 207.8 / 213.6 / 212.9 V at 0.1 V/count |
| 2.126 s | 588 | `005C` | 92% SOC |
| 3.124 s | 590 | `F612` | Signed −2542 counts; possible 2.542 kW charge |
| 4.123 s | 653 | `028A` | Load low word 650 |
| 5.132 s | 659 | `0000` | High word 0; tentative combined load 650 W |

The owner confirmed the approximate readings presented for comparison: **grid connected**, L1/L2/L3 about **208/214/213 V**, **0.65 kW** load, **92%** SOC and **2.54 kW charging**. This supports 0.1 V/count and signed battery power at 1 W/count with negative meaning charge at this operating point. The outage's +838 is consistent with discharge. These were rounded values confirmed by the owner, not separately timestamped display measurements; no error bounds can be calculated.

The relay word changed by XOR `000C`. Both bits changed together, so these samples cannot isolate the grid relay bit or establish reconnection timing. Nonzero input voltage alone is not proof of relay closure. No PV, grid exchange, sustained polling or alert delivery was measured.

### Bounded polling trial (2026-12-17)

A separately approved temporary `deye-monitord` build repeated the same six FC03 requests (eight words) on TCP 502, unit 1. Each cycle opened one connection, spaced request starts at least one second apart and closed the connection. Limits: 30 cycles, 10 s minimum between cycle starts, 3 s per dial/request, 300 s overall, stop on first failure. All 30 cycles completed in 295.182 s including the first immediate cycle. All 180 replies validated, 30 connections closed, no timeouts, exceptions, retries or writes. The temporary build was removed; no polling continues. Approval is exhausted.

| Duration (ms) | Count | Min | Median | p95 (nearest rank) | Max |
| --- | ---: | ---: | ---: | ---: | ---: |
| Connect | 30 | 3.31 | 8.98 | 11.16 | 23.25 |
| FC03 exchange | 180 | 50.58 | 60.25 | 80.18 | 332.47 |
| Cycle including pacing | 30 | 5062.93 | 5070.32 | 5085.78 | 5089.52 |
| Start interval | 29 | 10000.29 | 10004.47 | 10005.03 | 10005.06 |

Register 552 stayed `000D`. Candidate phase ranges were 207.6–212.9, 212.8–217.5 and 211.8–217.2 V respectively. SOC rose from 93% to 95% while signed battery power stayed between −2541 and −2539 W, consistent with charging. Estimated active load was 450–629 W, with the separately read high word always zero. These are register-derived estimates, not new display comparisons.

This trial exercised the framing code, not the normal daemon scheduler or clients. Six reads with one-second spacing cannot fit the default four-second acquisition budget. The separate [paced constructor](daemon.md#lifecycle-and-scheduling) was later exercised on this installation in the [planned pause trial](#approved-planned-pause-2026-12-17). Its eight-second deadline covers the measured six-read duration, not a combined nine-request cycle. Do not assume a higher rate is safe. No communication gap, suspend or grid transition occurred during the sampled cycles to test live recovery or notifications. This short run does not establish long-term reliability.

## Relay and grid exchange review

Public references, not a verified map for the installed firmware:

- [V105.1](https://github.com/user-attachments/files/16798469/MODBUS.RTU.V105.1-20231006.pdf) p. 32 and [V104.3.1 for SG01-HP3-AM2](https://github.com/user-attachments/files/16597916/MODBUSRTU.V104.3.1.1111_SG01-HP3-AM2.pdf) p. 31 label register 552 bit 0 inverter, bit 2 grid and bit 3 generator (1 on). The [community three-phase profile](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_p3.yaml#L1955-L1995) uses separate masks `0x0004` and `0x0008`. It references those documents and is not independent device evidence.
- The [related SG05LP3-EU-SM2 manual](https://www.deyeinverter.com/deyeinverter/2026/12/02/B-Manual-SUN--3-12-K-SG05LP3-EU-SM2-30240301004732-20261202-en-vnAx.pdf#page=44) describes **Gen Port Use → SmartLoad Output → On Grid always on**. The owner confirmed Smart Load mode with **On Grid always on** checked. The GEN port can therefore be energized as an output when on-grid. This is consistent with both flags changing (`0001` → `000D`); bit 3 does not establish generator production or independently identify the grid relay. A [later outage](#natural-grid-loss-2026-12-18) separated the two bits. Never compare the whole word to `000D` as a connection test.

### Relay decision review (offline)

The observed change is `0x0001 XOR 0x000D = 0x000C`. Either bit alone fits both observations. More samples with both bits equal cannot distinguish the two interpretations. With the other bits as observed:

| 552 | Bit 2 | Bit 3 | Evidence |
| --- | --- | --- | --- |
| `0001` | 0 | 0 | Observed during reported outage |
| `000D` | 1 | 1 | Observed after restoration |
| `0005` | 1 | 0 | Pair observed at [local restoration](#natural-grid-restoration-2026-12-18); full word only in the [related SM2 dump](#public-sg05lp3-relay-evidence) |
| `0009` | 0 | 1 | Illustrative word; the [local recording](#natural-grid-loss-2026-12-18) captured this bit pair, not the full word |

A naturally occurring mismatch requires an independent, time-aligned indication of actual grid connection and ideally Smart Load output status. Voltage return before closure could help test the timing, but voltage alone cannot identify either relay. If the flags never separate, seek a firmware-applicable vendor map rather than changing settings or inducing an outage. Any new reads require separate approval.

The [restricted matrix](../internal/modbus/restricted_test.go) repeats all four combinations plus `FFFF` against zero, mixed and present phase voltages (30 synthetic polls). It checks the same state for both GEN positions, L2 missing with an open relay, unknown grid on contradictions or invalid flags and no baseline transitions. The [provisional replay](../internal/modbus/sg05lp3_grid_test.go) previously combined a cached open relay and fresh voltages after `FFFF`, incorrectly showing voltage present and disconnected. Rejected relay words now invalidate the cached observation; the next valid state establishes a silent baseline. These tests verify software behavior, not the bit mapping.

### Grid exchange references

V105.1 pp. 34–35 and 39–40 and V104.3.1 pp. 33–34 and 37–38 distinguish three totals (decimal offsets, low/high, 1 W units):

| Words | Candidate measurement | Comparison |
| --- | --- | --- |
| 625 / 690 | Grid-side total active power, also [community Grid Power](https://github.com/davidrapan/ha-solarman/blob/84982c5be1cda2c9642d87dd37e2bffd4aef6b83/custom_components/solarman/inverter_definitions/deye_p3.yaml#L2400-L2410) | First choice for displayed grid total. Nearby phase values depend on internal/external settings; confirm measurement boundary. |
| 607 / 703 | Internal grid-side total | Compare only with internal LD readings, not interchangeable with external CT. |
| 619 / 708 | External grid-side total | Depends on external sensing and CT orientation; not a fallback. |

The related manual pp. 33 and 35 distinguishes external CT from internal LD and displays positive grid power for import, negative for export. Battery signs are different: negative charge, positive discharge. Display conventions alone do not establish raw encoding. Do not infer import from load plus battery, export from an unobserved sign, or disconnection from zero flow.

### Approved grid exchange sample (2026-12-17)

A temporary daemon build made three approved single-word FC03 requests on one TCP 502 connection, unit 1, at least 1 s between starts, 3 s per dial/request and 15 s overall. All validated. Connection closed and temporary build removed; no retries, other ranges, writes or follow-up polling. Approval is exhausted.

| Receipt since start | Decimal offset | Raw hex | Role |
| --- | --- | --- | --- |
| 0.275 s | 690 | `0000` | High before |
| 1.274 s | 625 | `0AB6` | Low |
| 2.273 s | 690 | `0000` | High after |

**Display match at the reported precision.** The owner confirmed **2.74 kW flowing from the grid into the inverter** during the check. At 1 W/count, `(high << 16) | low` gives +2742 W (2.742 kW), which rounds to 2.74 kW. This supports positive import at this operating point, not watt-level accuracy. Matching high words do not guarantee atomicity. With both high words zero, this sample cannot distinguish signed from unsigned encoding, verify zero or export, establish high-word behavior at larger magnitudes or confirm CT placement. The production profile remains disabled.

### Approved alternating trial (2026-12-17)

A temporary `deye-monitord` build used the [fixed plans](modbus-tcp-adapter.md#alternating-acquisition-plans), candidate decoder and MBAP validator with a bounded, fail-fast loop. TCP 502, unit 1, FC03 only. Six connections opened and closed, 33/33 replies validated in 54.080 s of a 60 s limit. Cycle starts were at least 10 s apart with 1 s minimum request spacing, 3 s dial/request limits and 8 s per cycle. No errors, retries, writes or continuing polling. The temporary build was removed and approval exhausted.

| Cycle | Start (s) | Duration (s) | Candidate L1/L2/L3 (V) | Core: load / signed battery (W) | Exchange: import (W) |
| --- | ---: | ---: | --- | --- | ---: |
| 1 | 0.000 | 5.156 | 221.1 / 220.8 / 218.2 | 285 / +115 | — |
| 2 | 10.004 | 4.063 | 221.0 / 220.4 / 220.0 | — | 283 |
| 3 | 20.006 | 5.060 | 220.7 / 221.1 / 221.0 | 289 / +114 | — |
| 4 | 30.010 | 4.068 | 221.3 / 221.0 / 219.7 | — | 300 |
| 5 | 40.010 | 5.068 | 220.7 / 221.0 / 218.8 | 293 / +103 | — |
| 6 | 50.013 | 4.067 | 220.8 / 219.7 / 219.3 | — | 285 |

Request min/median/p95/max: 50.219/56.908/67.198/73.606 ms. Register 552 stayed `000D`. All load and exchange high words were zero. SOC was 100% in all core samples. The owner later reported that the display consistently indicates discharge at full SOC. This supports the positive sign of register 590 qualitatively. Inverter self-consumption is a possible explanation, not a verified use of the battery power. Dashes mean not sampled, never zero. These staggered observations cannot establish a simultaneous power balance. The run verifies sequence compatibility and timing for this short window, not the normal daemon scheduler, live failure recovery, alerts or independent relay semantics.

### Approved battery pairs (2026-12-17)

A temporary `deye-monitord` overlay used the existing MBAP validator on one TCP connection (port 502, unit 1). Six single-word FC03 reads succeeded, alternating 588 and 590 with at least 1 s after each reply, 2 s dial/request limits and a 20 s overall limit. The last reply arrived at 5.532 s. No retries or writes. The connection closed, the temporary files were removed and approval is exhausted.

| SOC receipt (s) | 588 raw / SOC | Power receipt (s) | 590 raw / candidate signed W |
| ---: | --- | ---: | --- |
| 0.208 | `0064` / 100% | 1.267 | `0063` / +99 |
| 2.328 | `0064` / 100% | 3.385 | `0063` / +99 |
| 4.473 | `0064` / 100% | 5.532 | `0073` / +115 |

The owner confirmed 100% SOC and approximate consumption corresponding to the reported 99–115 W (about 0.10–0.12 kW), with the previously reported discharge indication. This supports positive register 590 values as discharge at full SOC. The comparison was approximate across the window, not three timestamped display values; it establishes no error bound. Neither the power destination nor grid state was measured.

## Resume behavior

Linux monotonic time may pause in sleep, so a timeout alone cannot exclude a buffered pre-sleep reply. The [poller](../internal/daemon/poller.go) samples wall and monotonic time together before and after acquisition and at skipped slots. A wall gap of at least three nominal slots (15 s default, 30 s paced), or an absolute difference of at least 100 ms between elapsed clocks, breaks continuity. The latter allows small clock differences but treats substantial clock corrections like sleep. These are conservative software thresholds, not measurements of the logger.

- Between slots: clear cached fields, confirmation history and retry delay. Make one read at the next scheduled opportunity, not a burst of missed reads.
- Across an acquisition: discard even a successful reply. Publish communication lost, unknown grid, no readings or transition. Retry at the next normal slot. A fresh grid observation establishes a silent baseline. Service sequence numbers continue across both cases.
- Ordinary timeout: keep independent timestamps, age through 2/4/8-slot retry spacing and resume normal cadence on success. A completed first block can survive a second-block timeout as described in the adapter guide. A failed read is not evidence of absent voltage.

This is detection at poll boundaries, not a wake hook. Until the loop runs again clients may still have the previous snapshot. Very short sleeps below the thresholds can go undetected. A clock correction can discard a good read. SIM uses its own virtual clock; pausing it never ages readings.

## Recovery rehearsal and proposed checks

**Offline only.** [TestRestrictedSG05LP3Recovery](../internal/modbus/paced_test.go) runs the actual paced service, restricted filter and in-memory FC03 peer under virtual time. Each connection must end in EOF at the peer without extra bytes. The pause blocks publication handling after the third acquisition has closed; it is neither a failed request nor a physical suspend. The later unanswered request is synthetic and must not be reproduced by disrupting a logger.

| Virtual seconds | Expected result |
| --- | --- |
| 0, 10, 20 | Core, exchange, core starts. Final core publication at 25 s. |
| 25–60 | No acquisition or publication during a 35 s scheduler pause. |
| 62, 72 | After the 2 s minimum rest, one core starts, not a catch-up burst. Online at 67 s with old import absent, then fresh exchange at 76 s. |
| 82, 85, 92 | First request unanswered; communication lost after 3 s. Age only at 92 s, no dial or timestamp refresh. |
| 102, 112 | New core, online at 107 s with old import stale. Exchange refreshes it at 116 s. Stop. |

The original narrower plans used eight connections, 40 request starts (39 replies) and nine publications after startup. The current replay retains a fresh closed relay through the brief timeout, reports communication loss separately and emits no transitions. The [controlled-clock tests](../internal/daemon/resume_test.go) cover both default and paced polling during backoff and interrupted reads, including a silent new baseline and one later confirmed reconnection. The separate [client replay](#private-bus-sg05lp3-replay) checks notification decisions; this wire rehearsal does not deliver notifications.

```sh
GOTOOLCHAIN=local GOPROXY=off go test -race -count=20 -timeout=60s -run 'Test(RestrictedSG05LP3Recovery|ResumeDuring)' ./internal/modbus ./internal/daemon
```

### Approved planned pause (2026-12-17)

One separately approved run of the planned pause row below completed in **76.236 s**. A temporary `deye-monitord` overlay used the real paced service, restricted filter, provisional decoder, fixed blocks and FC03 validator. A bounded one-off reader selected core/exchange/core/core/exchange explicitly, not the automatic alternating selector. It enforced the session, clock, request and connection limits and stopped on errors rather than retrying. Publications were inspected directly in the daemon, without D-Bus, CLI, Shell or a notification sink. The temporary build was removed. Approval is exhausted.

All five TCP connections closed successfully. All 28 replies validated (51.6–73.7 ms per request, excluding dial). Times below are relative seconds. Register 552 was `000D` throughout. Every load high word (659) and both readings of 690 bracketing each 625 were zero. Dashes mean not requested.

| Cycle | Start / close (s) | 598–600 raw | 653 / 588 / 590 raw | 625 raw | Decoded observations |
| --- | --- | --- | --- | --- | --- |
| Core | 0.000 / 5.251 | `08AE 089D 08C5` | `010E 0064 006F` | — | 270 W load, 100%, 111 W discharge |
| Exchange | 10.005 / 14.090 | `08B3 089E 08BF` | — | `00FA` | 250 W import |
| Core | 20.011 / 25.105 | `08B3 08AA 08AF` | `0101 0064 0074` | — | 257 W load, 100%, 116 W discharge |
| Core | 62.138 / 67.228 | `08A4 08B3 08C3` | `00FF 0064 005A` | — | 255 W load, 100%, 90 W discharge |
| Exchange | 72.144 / 76.236 | `08A8 08B0 08CF` | — | `00FA` | 250 W import |

A 35 s pause after close plus the scheduler's minimum rest produced a 37.033 s connection-free interval. No catch-up burst. Publications 2–6 were online, grid unknown, relay unavailable and transition-free. Publication 5 omitted the old 250 W import (unavailable, not zero); publication 6 restored it from a new bracket. This validates normal reopening and cache reset only. No physical communication failure, suspend, independent relay comparison or native notification test occurred.

### Hardware procedure (requires fresh approval)

Each row below is a **separate** possible session, not a command or standing permission. First review a temporary daemon-only build and obtain explicit approval naming the single private numeric logger endpoint, row, limits and stop rules. No production binding, scans, alternate units, settings changes, fault injection, forced sleep or outage. Use TCP 502, unit 1, FC03 only: core `552, 598–600, 653, 659, 588, 590`; exchange `552, 598–600, 690, 625, 690`. Only 598–600 reads three words. One connection per attempt, close after each, no overlapping or immediate retries. Minimum 10 s between starts, 2 s rest, 1 s between request starts; maximum 3 s per dial/request, 8 s per acquisition, clipped to remaining session time.

| Session | Maximum scope | What can be established |
| --- | --- | --- |
| Planned monitoring pause | 90 s, 5 connections, 28 requests | Core, exchange, core; wait 35 s after close, then core and exchange. Stop on any error or plan deviation. Verify the first post-gap frame omits pre-gap import and no requests were queued. This checks reopening only, not failure recovery. |
| Natural communication gap | 120 s, 12 attempts, 72 requests | Observe ordinary cadence. Only if separately approved for retry, allow one naturally occurring required-prefix timeout or connection loss, one aging slot, then one recovery attempt at the 20 s start interval. Stop after recovery or a second error. No gap means inconclusive. |
| Normal owner-initiated sleep | 180 s including sleep, 8 attempts, 48 requests | Only if the owner already intends to suspend. Observe between-slot resume or discard a sleep-spanning acquisition. Stop after two post-resume attempts or first transport error. If sleep exceeds the approved window, no post-wake request. No sleep means inconclusive. |
| Extended owner-initiated sleep recovery | 180 s including sleep, 8 attempts, 48 requests | Separate approval only. After one manual sleep, stop on the first successful core or after three post-wake attempts. Only transient post-wake TCP dial failures before sending any request may retry, at 20 then 40 s between starts. Stop on pre-sleep errors, any exchange error, second sleep or expiry. No post-expiry dial or request. Log error categories without endpoints. |

Before any live rehearsal, enforce request/connection ceilings and elapsed limits including sleep (Linux boot-time clock, not just Go monotonic time). Check again after waits and before every dial and request. Stop on cancellation, expiry, unexpected response, exception, display disagreement or any failure outside the approved row. Close connections, remove temporary builds and record sanitized relative timings, counts, freshness, health, grid state and transitions. Use a private bus and recording sink only; require no grid alerts on pauses, loss, recovery or resume. Without a verified relay the restricted profile cannot validate live outage notifications.

## Additional measurement comparison (2026-12-18)

**One approved session completed; approval exhausted.** The [candidate detail plan](modbus-tcp-adapter.md#additional-sg05lp3-readings-under-review) ran once in a temporary daemon build after confirming the user service was inactive, no daemon process or bus owner existed and the saved endpoint matched the approval. The connection closed and the temporary build was removed. The service was not restarted. Any further comparison requires fresh approval. Reuse the timing and stop rules above: one TCP 502 connection, unit 1, at most six FC03 requests in order `552`, `609`, `650–653`, `656–659`, `587–588`, `590–591`, at least 1 s between request starts, 3 s per dial/request and 8 s overall including sleep. No retries, scans, settings changes, solar or export reads. No automatic follow-up or production enablement.

The session ran from 12:12:33 to 12:12:38 UTC. Six valid replies, no retries. Sanitized FC03 payloads:

| Receipt | Start | Raw words (hex) | Candidate reading |
| --- | --- | --- | --- |
| +0.058 s | 552 | `000d` | Bits 2 and 3 both set; still ambiguous |
| +1.126 s | 609 | `1383` | 49.95 Hz |
| +2.200 s | 650 | `0102 004d 0000 014c` | L1/L2/L3 258/77/0 W; total 332 W |
| +3.278 s | 656 | `0000 0000 0000 0000` | All four high words zero |
| +4.342 s | 587 | `14e9 0064` | 53.53 V, 100% SOC |
| +5.419 s | 590 | `0071 00d5` | 113 W discharge, +2.13 A |

The phase sum is 335 W, 3 W above the reported total. Preserve both; the reason for the difference is unknown. Battery V × A is about 114 W, close to the power reading but not independent evidence. [Payload replay](../internal/modbus/sg05lp3_details_test.go) checks arithmetic only. The owner subsequently confirmed the displayed readings and that L3 normally has little or no load. Treat zero as a measured value, not missing data. This is an approximate comparison, not an instrument calibration. The live allowlist now includes phase loads, grid frequency, battery voltage and signed current. Only the discharge direction was observed for current. The combined expanded alternating schedule has been tested offline, not on the device.

Compare stable, time-aligned display readings for individual and total consumption (not UPS), grid Hz, battery V and A, direction and SOC. Record display precision and refresh interval first; use half a display increment plus half a register increment for rounded steady values in matching units. Changing or ambiguous readings need separate evidence. Verify direction under naturally occurring charging and discharging; do not force either. For relay evidence seek a separate indication of grid and Smart Load status, not another voltage-only comparison. Keep grid unknown and alerts off until corroborated.

## Battery temperature sample (2026-12-18)

At 12:52:26 UTC, a temporary one-shot daemon made one approved connection to the configured logger (TCP 502, unit 1) and one FC03 read of 586–588. The installed service was inactive with no bus owner. The reply arrived 112 ms after start, within the six-second ceiling. The connection closed without retries or writes, the temporary build was removed and the service was not restarted. Approval is exhausted.

The payload `04a4 1521 0064` gives raw 1188, 54.09 V and 100% SOC. The [conversion](modbus-tcp-adapter.md#battery-temperature) yields 18.8 °C. The [offline replay](../internal/modbus/sg05lp3_details_test.go) checks this arithmetic. The owner confirmed all three displayed values. The live core plan now includes 586 in the voltage and SOC request and publishes temperature without adding a seventh request. This single point does not establish accuracy at other temperatures, sensor location or absent-sensor codes. The combined schedule has only been tested offline.

## Public SG05LP3 relay evidence

A [public diagnostic fixture](https://github.com/maxbanton/hass-deye-local/blob/9db92ea94e3f0729893da14fa5e531d2c47216f3/tests/three_phase_dumps.py#L105-L141) from a **SUN-12K-SG05LP3-EU-SM2**, not this installation, separates the flags. In `SG05LP3_12K`, offset `0x0228` is the fifth word of the `0x0224` row: `0005` (bit 2 set, bit 3 clear). The dump also contains 232.6/235.1/230.1 V at 598–600, 50.00 Hz at 609 and 2766 at 625 with 690 zero. These are consistent with grid import, not a simultaneous import bracket or independent relay measurement. Protocol `0104` matches, but the model suffix differs and word 15 is `1170`, not the reported `1175` component.

[Hass Deye Local](https://github.com/maxbanton/hass-deye-local/blob/9db92ea94e3f0729893da14fa5e531d2c47216f3/custom_components/deye_local/models.py#L1055) uses bit 2. A [12K SM2 owner](https://github.com/maxbanton/hass-deye-local/issues/9#issuecomment-7125550802) separately confirmed a closed indication while connected, not a time-aligned comparison with this dump or a local disconnection test. [Barnex](https://github.com/bobyk/barnex-maps/blob/90b2ee5051da854e6abb24577962c284cc0c0dc5/maps/deye_sg04lp3.json#L15-L23) also uses bit 2 but [cites overlapping references](https://github.com/bobyk/barnex-maps/pull/5). This strengthens the bit 2 interpretation without verifying the installed firmware.

No independent instantaneous connection flag was established. V105.1 labels 500 as operating state, 551 as power switch status and 503 as daily grid-connected seconds. A cumulative counter is not a relay indication; 503 is zero even in the above dump. Do not add it to polling. Seek firmware-specific confirmation of 552 or a natural, time-aligned local comparison as described in the [decision review](#relay-decision-review-offline). The initial implementation decoded the candidate internally but withheld it from the live processor pending local evidence. The public evidence review involved no device access.

## Bounded relay comparison (2026-12-18)

After separate approval, the installed user service was stopped and absence of a daemon process and bus owner verified. A temporary daemon read 552 and 598–600 over TCP 502, unit 1, FC03 only. Three connections, six successful replies, no retries or writes. Cycle starts were spaced 10 s apart; receipt times below are relative to start, not request times. The run lasted 21.087 s of a 22 s budget (13:39:14–13:39:35 UTC). Connections closed, the temporary build was removed and the service was confirmed inactive. Approval exhausted.

| Relay receipt | 552 | Phase receipt | 598–600 | L1 / L2 / L3 (V) |
| --- | --- | --- | --- | --- |
| +0.146 s | `000D` | +1.160 s | `081C 0844 0828` | 207.6 / 211.6 / 208.8 |
| +10.075 s | `000D` | +11.078 s | `081C 082E 0836` | 207.6 / 209.4 / 210.2 |
| +20.085 s | `000D` | +21.087 s | `081A 0839 0841` | 207.4 / 210.5 / 211.3 |

The owner confirmed the inverter was on-grid during the comparison and the display showed approximately 207 / 210 / 210 V on L1 / L2 / L3. This is a rounded comparison across the observation window, not three individually timed display samples. Bits 2 and 3 stayed set, consistent with a closed grid relay and the configured Smart Load output. The run did not distinguish the bits or capture a transition. The temporary daemon published no snapshots or alerts; live grid evaluation was still gated during that comparison.

## Passive transition comparison

The [opt-in foreground recorder](user-bundle.md#passive-relay-comparison-optional-foreground-only) is for a separately authorized continuous session, not an extension of the bounded trial. No session is authorized by building or installing it. Record the inverter display time and timezone, independent connection indication, Smart Load output if available and phase voltages around naturally occurring transitions. Do not force a transition. Compare only within a continuous recording segment. A bit change may precede the voltage sample by about a second; polling can miss intermediate states. Equal bits throughout still cannot distinguish their roles. Do not infer a grid transition across a gap or from voltage, import or GEN alone.

[Offline wire tests](../internal/modbus/relay_trace_test.go) exercise both six-request plans, independent flags, dry contacts, invalid replies, baseline recovery and bounded output. The [private-bus comparison](../internal/modbus/restricted_integration_test.go) records internally while checking both clients for connected grid, closed relay and no startup alerts. These are not new hardware observations.

## Natural grid loss (2026-12-18)

The owner supplied a passive recording from the SUN-12K-SG05LP3-EU and reported that the inverter had just gone off-grid. Times below are UTC, rounded to milliseconds. The recorder stored changes and baselines, not full register words or every poll.

| Event | Relay or gap time | Bit 2 | Bit 3 | Phase receipt | L1 / L2 / L3 (V) |
| --- | --- | --- | --- | --- | --- |
| Baseline | 13:52:15.972 | 1 | 1 | 13:52:16.985 | 207.2 / 219.2 / 212.5 |
| Read gap | 15:15:30.441 | — | — | — | — |
| Fresh baseline | 15:17:50.694 | 1 | 1 | 15:17:51.555 | 211.4 / 214.9 / 213.7 |
| Change | 16:30:08.887 | 0 | 1 | 16:30:09.900 | 0 / 0 / 0 |

At 18:30:08 local time (UTC+2) bit 2 was clear while bit 3 remained set. The three zero voltages were sampled about one second later. This distinguishes the flags on the monitored installation. Together with the owner report, prior connected comparisons, [protocol references](#relay-and-grid-exchange-review) and [SM2 evidence](#public-sg05lp3-relay-evidence), it supports using **552 bit 2** as the grid relay. The GEN flag alone does not establish physical Smart Load output. The earlier read gap was separate; its cause and exact duration are unknown.

The [live allowlist](modbus-tcp-adapter.md#restricted-publication-boundary) now passes the relay to the existing grid evaluator. The [private-bus replay](../internal/modbus/restricted_integration_test.go) reconstructs the recorded bit pairs and phase voltages, with synthetic timing, other fields, repeated observations, voltage return and reconnection. It checks CLI and GJS parity and one recording-sink alert per confirmed change. The file does not establish physical switching times, two consecutive outage samples, restoration sequence, live banner delivery or thresholds near 10/180 V. No new logger access was needed.

## Natural grid restoration (2026-12-18)

The owner reported restored electricity and supplied a second recording. Its baseline starts a new segment, not evidence of continuous coverage since the first file. UTC receipts rounded to milliseconds:

| Event | Relay time | Bit 2 | Bit 3 | Phase receipt | L1 / L2 / L3 (V) |
| --- | --- | --- | --- | --- | --- |
| Off-grid baseline | 16:41:19.627 | 0 | 1 | 16:41:20.641 | 0 / 0 / 0 |
| GEN clears | 17:04:59.977 | 0 | 0 | 17:05:00.992 | 0 / 0 / 0 |
| Grid closes | 17:31:30.656 | 1 | 0 | 17:31:31.662 | 211.7 / 207.0 / 213.3 |
| GEN sets | 17:32:30.574 | 1 | 1 | 17:32:31.608 | 209.0 / 208.9 / 215.8 |

**Relay identification closed for this installation.** All four bit pairs were observed locally. Bit 2 set with GEN clear and three energized inputs; bit 3 set about 60 seconds later without another grid change. This supports using bit 2 alone for relay closure. The interval is between samples, not a verified Smart Load timer. The cause of either GEN change, voltage return before closure, precise switching times and native alert delivery remain unverified.

The [private-bus regression](../internal/modbus/restricted_integration_test.go) combines the two recorded sequences on a compressed synthetic timeline. It reconstructs only bits 2 and 3, repeats samples to exercise confirmation, and expects one outage and one reconnection alert, none for either GEN change. A separate synthetic scenario retains voltage-before-closure coverage. No new device reads or changes to the live mapping were needed.

## Private-bus SG05LP3 replay

The [end-to-end harness](../internal/modbus/sg05lp3_integration_test.go) feeds sanitized payloads directly to the shared decoder without the live publication filter. The real paced polling loop, processor and session service publish to compiled CLI `watch --json` and, with the extension tag, the [GJS recording consumer](../tests/extension/consumer.js). The source is explicitly `SIM:sg05lp3-replay` on a disposable private bus. It has no network acquisition, selectable scenario, playback controls or desktop notification sink. Unlike virtual playback, this polling fixture uses wall-clock timestamps. An integration-only constructor scales the schedule to 1 s slots, an 800 ms deadline, 200 ms minimum pause and 3 s freshness. Within-cycle timestamps are modeled, not new measurements.

| Publication | Scripted evidence | Expected result |
| --- | --- | --- |
| 1–3 | Empty baseline, independent 2742 W import, restored sample | Import alone leaves the grid unknown; establish connected baseline silently. |
| 4–5 | Repeat outage words | Show 728 W, 92% and discharge; one outage alert at 5. |
| 6–7 | Synthetic restored voltages with relay still open | One voltage alert at 7, not a reconnection. |
| 8–9 | Charging trial start and end words | One reconnection alert at 9; 498 W load and 95% charging at 9. |
| 10–15 | Deadlines at 10 and 12; aging only at 11 and 13–15 | Communication lost, no new measurement times, stale and unknown grid from 12. No alerts. |
| 16–17 | Recover into repeated outage words | Fresh measurements and a silent new baseline despite the different grid state. |

The ordering and repeated samples are synthetic; they do not reconstruct a real transition. The test checks 12 acquisition attempts, owner and sequence parity, reading values, quality and observation times, SIM labels, battery direction, silence on settings redraw and service disappearance. This checks GJS presentation and alert decisions, not native Shell rendering, the physical logger, or Modbus framing. Run `go test -tags=integration,extension -count=1 -timeout=60s -run '^TestSG05LP3Extension$' ./internal/modbus` for the focused comparison, or `-tags=integration -run '^TestSG05LP3CLI$'` without GJS.

## Restricted integration evidence

The [restricted filter](modbus-tcp-adapter.md#restricted-publication-boundary) was exercised offline. [Decoder tests](../internal/modbus/restricted_test.go) preserve +115, +114 and +103 counts from the three full-SOC observations. A 100% reading alone cannot distinguish discharge, idle or measurement offset. The separate [battery pairs](#approved-battery-pairs-2026-12-17) support the approximate magnitude. Restricted tests now cover those pairs and the earlier 2542 W charging observation. No idle threshold was added.

The [private-bus test](../internal/modbus/restricted_integration_test.go) now combines separate comparison payloads on a synthetic timeline through the live constructor with an in-memory dialer. CLI and GJS agreed on 258/77/0 W phase loads, 332 W total, 18.8 °C, 54.09 V and +2.13 A, then 49.95 Hz and 283 W import. The expanded replay passed with race detection; this combination was never sampled simultaneously on hardware.

The earlier test replayed the first two alternating cycles as `SIM:sg05lp3-plan` through the real 10 s scheduler, in-memory FC03 replies and restricted source. CLI and GJS agreed on 285 W load, 100% SOC and 115 W discharge with a discharging marker, then 283 W import with unchanged load and battery observation times. Phase voltages updated; grid remained unknown. No unsupported fields, grid transitions or recorded alerts were exposed. The updated restricted replay passed with race detection. This is not a second hardware trial or native Shell review.

## Offline evidence

The [alternating acquisition plans](modbus-tcp-adapter.md#alternating-acquisition-plans) exercise the full 10 s scheduler and 8 s budget using in-memory FC03 peers and virtual time. These tests are separate from the two bounded physical trials and the accelerated client replay.

The [provisional SG05LP3 replay](modbus-tcp-adapter.md#provisional-sg05lp3-replay) checks sanitized payloads against the observed candidate readings, including the first and last charging cycles (93% / 2540 W charging / 623 W load and 95% / 2541 W charging / 498 W load). A separate [grid replay](../internal/modbus/sg05lp3_grid_test.go) checks 2742 W import, rejects inconsistent or incomplete word sequences and tests synthetic zero import, independent GEN toggles, contradictory inputs and loss during pending confirmation. The bit 2 hypothesis now yields grid unavailable and connected for the two independent samples. Replay verifies conversion and processor behavior only. It cannot independently validate the register meanings.

Go 1.27.5 on Linux, cached dependencies, `GOTOOLCHAIN=local GOPROXY=off`, `DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent` for bus tests. Integration uses disposable private buses and a loopback fixture, not the household network.

| Check | Result and scope |
| --- | --- |
| `go build ./...`, `make check test-race` | Passed. [Daemon tests](../internal/daemon/service_test.go) cover bounded serial reads, cancellation, capped retries, expiry and recovery. |
| `go test -race -count=20 -timeout=60s -run TestSG05LP3Paced ./internal/modbus` | Passed as part of the focused transport run. Exact frames, deadline caps, cancellation, partial reads, aging and recovery without a spurious transition. |
| [Resume regressions](../internal/daemon/resume_test.go) | Before the fix a one-hour gap still skipped the retry, and a delayed reply was online. Controlled clocks now check a single retry, interrupted reads, forward/backward clock steps, silent outage baseline and one later confirmed reconnection. No host suspend performed. |
| `make test-integration test-integration-race` | Passed. Synthetic Modbus TCP, private-bus ownership, CLI parity, shutdown and restart. Not a latency or rate measurement on hardware. |
| `make sim`, `make sim SCENARIO=phase-loss` | Passed. Reference: zero import connected; confirmations at virtual 10/20/30 s; loss at 40 s, stale at 50 s, recovery at 60 s without an alert. L2 absent with L1/L3 present did not become a total outage. |
| `make check-extension` | Passed. [Recording client](../tests/extension/integration_test.go) checks SIM alerts at publications 4/6/8 and silence on loss and recovery. The failing-sink warning is intentional. No new native Shell banner or desktop sleep review. |

## Hardware gate and observation record

1. Confirm the exact model variant and obtain the applicable vendor protocol/map revision and pages for the reported firmware. The protocol version matched exactly and grid import matched at the reported display precision. Do not try fixture ranges. Review fixed read-only ranges, allowed function, rate and deadline in a daemon-only validation path before use. Normal live polling is not a bounded validation command.
2. Obtain explicit approval for one privately specified local logger, protocol, port, unit, exact ranges, maximum attempts, interval and duration. No scans, alternate addresses or units, cloud access, writes, setting changes or induced faults. Stop on unexpected framing, exception, disagreement or scope expiry; do not search for a working configuration.
3. For each naturally observed state, pair daemon receipt time with the independent display reading and its refresh delay. Use stable windows and repeat comparisons. Define tolerance from documented precision, display rounding and observed timing **before** scoring. Mark changing or ambiguous samples inconclusive. Record only sanitized relative times, model/firmware, reference revision/page, permitted raw field words, conversion, decoded and displayed values with units, difference, tolerance and verdict. Keep identifiers, endpoints and private captures out of the repository.

| Required comparison | Evidence needed | Result |
| --- | --- | --- |
| Transport and mapping | Matched request/reply framing, function, port and unit; published vs wire numbering, width, byte/word order, signedness, scaling, invalid codes for each field | Version matched; 12 outage/restoration, 3 grid comparison, 180 paced, 33 alternating, 6 battery comparison and 28 planned-pause requests succeeded, mapping incomplete |
| Load and generation | Active W vs kW, total and L1–L3, measurement boundary and excluded circuits, PV generation | Total and individual phase loads confirmed approximately; coverage and PV unverified |
| Grid and battery | CT orientation, import/zero/export, SOC %, V, current A and charge/idle/discharge W; compare arrows as well as magnitude | SOC, charging power, full-SOC discharge, battery V and discharge A matched approximately; temperature matched at 18.8 °C; 2.74 kW import confirmed at display precision; zero/export and charging A unverified |
| Grid connection | Independent grid relay indication open/closed, input L1/L2/L3 order and V, Hz, natural phase loss, voltage return before closure; reassess illustrative 10/180 V bands | Connected indication, rounded phase readings and grid frequency confirmed approximately; bit 2 corroborated by natural loss with bit 3 still set; absent-input Hz, phase loss and transition timing unresolved |
| Reliability and alerts | Count attempts, timeouts, partial blocks, latency and recovery intervals during approved observation. Correlate natural gaps and normal suspend/resume with sequences, CLI, Shell and display. Verify no catch-up burst, loss alert masquerading as outage, replay or duplicate, and one enabled alert per subsequent confirmed transition | 30/30 core, 6/6 alternating, 5/5 planned-pause and 12/12 live observation cycles completed; [physical sleep](#owner-initiated-suspend-2026-12-18) cleared cached readings. A [separate recovery run](#post-wake-network-recovery-2026-12-18) restored telemetry on the first retry without a grid event |

If the display cannot independently establish a value (especially relay position), seek applicable independent evidence and leave it unknown. Never infer it from net flow. Do not provoke a transition to fill a row. Keep unsupported fields absent and the production profile disabled until reviewed comparisons substantiate the mapping and behavior for this installation.
