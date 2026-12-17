# Development guidelines

Use the [architecture](deye-monitor-architecture.md) for component boundaries and the [contribution guide](../CONTRIBUTING.md) for review and release conventions.

## General approach

- Write code, comments, documentation and source strings in English. Explain decisions where the reason is easy to miss.
- Prefer small, readable changes. Introduce an abstraction when it separates responsibilities or removes meaningful duplication.
- Prefer the standard library where it fits. Explain what each new dependency provides and how it affects building and packaging.
- Keep hardware-specific details inside the adapter. Keep private configuration and real device identifiers out of source files, fixtures and logs.

## Go service and CLI

Use idiomatic Go. Follow `.editorconfig` for editor defaults; `gofmt` is authoritative for Go. Run `make check` (formatting check, vet and tests) and `make test-race` from the module root, or use the [equivalent Go commands](../CONTRIBUTING.md#build-and-verify). Keep `make check` independent of optional tools. `make lint` runs a separately installed `golangci-lint`.

- Keep [Monitor1 and Simulation1](dbus-api.md) signatures, introspection and wire tests synchronized. Treat field order and enum strings as client contracts. Run `make test-integration` and `go test -race -tags=integration -count=1 -timeout=90s ./...` for service changes. Use only private buses and temporary runtime directories in tests.
- Keep [CLI schema 1](cli-json.md) explicit and tested, including nulls, boolean false, virtual time zero and decimal sequences. Do not compute quality in clients. Test startup races, reconnect baselines and live confirmations on private buses.
- Give network operations a deadline. Prevent overlapping reads and stop retries when the service shuts down.
- Propagate errors with enough context to distinguish a transport failure, an invalid measurement and an unsupported field. Avoid logging the same failure at every layer.
- Use structured logs for source changes, state transitions and recovery. Keep routine polling quiet.
- Make shutdown predictable. Cancel background work, stop timers, release connections and wait for workers to exit.
- Keep the CLI useful when the service is unavailable. Explain the failure without opening a separate logger connection.

## Telemetry and hardware

Only the daemon may read from the logger. Do not issue inverter writes, change device settings or require cloud credentials. Select simulation explicitly and label it in both clients.

Keep units, timestamps and validity explicit. Convert raw values once at the adapter boundary. A valid zero, a missing reading and an expired reading have different meanings. Keep grid interpretation in the daemon so the CLI and extension agree even after a partial read.

Treat protocol details as provisional until verified. Record the device model, firmware, units and observed behavior when documenting a compatibility claim. Neither simulator output nor [synthetic Modbus fixtures](modbus-tcp-adapter.md) establish compatibility. Keep fixed read plans private and justify every wire range, direction, scale and invalid code independently. Test handwritten ADUs, partial acquisition and cancellation with a shared deadline. Do not add arbitrary register access or infer retention from positive wall-clock age.

## GNOME Shell

Target GNOME Shell 51.2 initially. Follow the [GNOME Human Interface Guidelines](https://developer.gnome.org/hig/) and use native Shell controls and symbolic icons. Keep GTK/Libadwaita in `prefs.js`, Shell actors and MessageTray in `extension.js`, and [alert decisions](gnome-shell-extension.md#preferences-and-notifications) testable without a desktop.

- Only accepted live confirmations can notify. Consume the publication before checking preferences. Never bypass GNOME policy, backfill, log private data or confuse SIM with real telemetry. Test a failing sink.
- Preserve the local schema path, defaults and existing user values on upgrades. Display edits only redraw cached data. Check stable publication, connection, subscription and read counts on the loopback fixture.

- Keep [GJS modules](gnome-shell-extension.md#design-and-lifecycle) separate from Shell actors. No service activation, simulation calls or client-side health, grid or expiration policies.
- Run `make check-extension` and inspect the real Shell captures from `make review-shell` or use a disposable 51.2 VM. Verify sequence parity, keyboard scrolling and teardown. Headless GJS alone does not exercise the UI.

- Keep D-Bus calls asynchronous. The panel must stay responsive while the daemon starts or reconnects.
- Release signal handlers, timers and UI objects when the extension is disabled. Repeated enable and disable cycles must produce only one update per event.
- Support light and dark appearances. Pair color with meaningful shapes, accessible labels or text.
- Mark visible strings for translation. Use locale-aware formatting and allow space for translated labels.

## Verification

| Change | Evidence to collect |
| --- | --- |
| State evaluation | Unit tests for zero import, absent voltage, partial phases, conflicting inputs and expired readings. |
| Simulator | Repeat the same sequence with a controlled clock. Check pause, single-step, restart and explicit connection loss. |
| Service and D-Bus | Integration tests on an isolated session bus. Verify initial snapshots, ordering, service restarts and client reconnection. |
| CLI and extension | Compare both clients against one scenario. Check the SIM marker, stale values and duplicate notifications. |
| Adapter | Use sanitized fixtures for decoding. Record separate read-only observations from hardware when available. |

Keep default automated checks independent of a physical inverter and the home network. Run live checks only when explicitly requested and configured. Report skipped checks and their impact.
