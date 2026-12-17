# Deye Monitor for GNOME Shell

The right-hand panel button shows the inverter-visible active load and **evaluated grid connection**. Open it for battery charge, power flows and the evidence behind each reading. It does not claim whole-home coverage. **SIM means simulation**, including before the first observation, after a reset, at completion and during telemetry loss. The daemon currently supports simulation only.

Target and tested environment: GNOME Shell and `gnome-extensions` 51.2, GJS 1.90.2, Gio/GLib 2.90.2, Linux, session D-Bus (dbus-daemon 1.16.6). The [metadata](../extension/metadata.json) declares Shell **major 51**, not other majors or a tested range of minor releases. `deye-monitor@sdyachok.dev` comes from the Go module domain. **0.4.0** is the project milestone, not an extension catalog build number or a release. No optional metadata version is assigned.

## Read the panel and menu

| Panel symbol or text | Meaning in the menu |
| --- | --- |
| AC adapter | Connected. Zero grid import can be normal. |
| Barred circle | Grid unavailable. |
| Lightning bolt | Voltage present, disconnected. The relay has not closed. |
| Stop square | Disconnected, cause unknown. |
| Question mark | Connection unknown; also the icon fallback. Read the text for the actual state. |
| `Partial` | Online with at least one missing, rejected or expired field, or a retained simulation field. Inspect individual rows. |
| `Link lost` | Communication lost, **not** a grid determination. Valid retained values can still be shown. |
| `—` instead of watts | No current load. A real zero is `0 W`. |

The symbolic icons use the Shell theme; color is not required. The accessible name includes source, health, grid, load and battery. The panel uses locale-formatted whole W below 1,000 W and tenths of kW above or at that boundary. Sub-watt values keep fractions, with scientific notation for very small nonzero values. The menu uses W, up to three decimals, not rounded panel kW. For example, `SIM 1.2 kW` corresponds to `SIM:reference`, `Connected`, `1,200 W`, `65%` at sequence 2 in English.

- **Overview:** full source, telemetry, grid, total active load, battery charge (%) and solar generation (W).
- **Load by phase:** L1, L2, L3 active W. **Grid:** separate nonnegative import/export W, open/closed relay, L1/L2/L3 input V and Hz. The client applies no voltage thresholds.
- **Battery:** V, signed A (positive discharge, negative charge), separate nonnegative charging and discharging W.
- **Snapshot:** evaluation time (virtual seconds for simulation, Unix milliseconds for polling) and the service sequence. Compare the same sequence and service instance with `deye-monitor status --verbose`. The publication time in that command is Unix wall time, not the simulation clock.

[Loopback polling tests](modbus-tcp-adapter.md) compare the production GJS view model to CLI JSON, not rendered Shell pixels. For non-SIM snapshots a positive age alone does not imply partial data: sequential reads can finish milliseconds apart. The menu shows `age` instead of inferring retention.

Valid means current by the daemon's rules. `retained 5 s` means evaluated 5 seconds after that field was observed, not 5 seconds since opening the menu. Only the difference of those two snapshot timestamps is used. `0 s` is real; `-1` on the wire means missing. Missing fields show `—`, invalid fields `Rejected`, stale fields `Expired` without historical payload. Other fields remain independent. No ticking ages, local expiration or guessed playback state. A paused or completed simulator can be silent indefinitely.

Click the button, or use Ctrl+Alt+Tab to focus the top bar, move to the indicator and press Space. Scroll with the wheel, arrows, Page Up/Down or Home/End; Escape dismisses the menu. Information is not a set of clickable actions. Rows update in place even while open. Opening the menu does not request new data.

## When readings are absent

Connecting shows loading dots and a dash. A missing service shows an offline icon and asks you to start `deye-monitord` in the same session. A missing bus shows a network error and retries; a failed request shows a warning while reconnecting. An incompatible response shows an error and suggests checking the service version. None of these states reuses old measurements or claims a grid outage. An owned but empty simulation instead shows `SIM —`, waiting for data and unknown connection. Subsequent compatible snapshots replace the status automatically.

## Design and lifecycle

The [plan](plans/0.4.0-gnome-shell-extension.md) explains the scope. Install **only** [extension/](../extension/). No CLI, Node, build step, preferences, controls, history, alerts, logger access or daemon activation in the extension.

1. [extension.js](../extension/extension.js) constructs a fresh `PanelMenu.Button`, `PopupMenu` content and keyboard-scrollable `St.ScrollView` on enable. [Scoped CSS](../extension/stylesheet.css) uses relative spacing and inherited colors. Text is plain, not markup. Strings use extension gettext; no translation catalogs ship yet.
2. [monitor.js](../extension/monitor.js) opens its own asynchronous Gio connection to the explicit local `DBUS_SESSION_BUS_ADDRESS` (`unix:path=` or `unix:abstract=`, one address). It watches `dev.sdyachok.DeyeMonitor` without activation. For each unique owner it subscribes to `Monitor1.SnapshotUpdated` at `/dev/sdyachok/DeyeMonitor` before sending that owner one `GetSnapshot`. Setup and getter each have a five-second bound. Absent owners require no polling. Transient failures reconnect using one timer, starting at 250 ms and doubling up to 5 s. A winning signal survives a failed getter. Incompatible bodies wait for a compatible signal or owner change.
3. [snapshot.js](../extension/snapshot.js) checks the [wire contract](dbus-api.md), including Gio's outer tuple `((sxsxssssa{s(sxd)}(sxb)))`. One main-loop stream accepts strictly increasing canonical positive uint64 decimal strings using `BigInt`. A signal can establish the baseline. Resets clear readings, not sequence ordering. The [presenter](../extension/presentation.js) uses `Grid`, never `From` or `To`. There is no lossless history or reconstruction across gaps.
4. Owner loss invalidates callbacks before cancellation and unsubscribe. Bus replacement starts a fresh lifetime even if the same unique name is reused. Disable also removes the name watch, closed handler and timeout, closes only the owned connection, destroys the button/menu and releases references. No shared Shell bus changes. If the actual address changes outside Shell's environment, a new session may be necessary.

## Verify without touching your desktop

Run from the repository root. Ordinary Go checks do **not** exercise GJS. Use Go 1.27.5+, GJS with Gio, GioUnix and GLib, dbus-daemon and local Unix sockets. Missing prerequisites are failures. No systemd, real session bus, inverter or graphical login required.

```sh
make check-extension           # test-extension + test-extension-integration
make review-shell              # separate: build, then dark, light and high contrast
```

Without Make:

```sh
GIO_USE_VFS=local DBUS_SESSION_BUS_ADDRESS= gjs -m tests/extension/unit.js
go test -tags=integration,extension -count=1 -timeout=90s ./tests/extension
mkdir -p .build
go build -o .build/ ./cmd/...
bash tests/shell/review.sh dark
bash tests/shell/review.sh light
bash tests/shell/review.sh contrast
```

[Unit fixtures](../tests/extension/unit.js) check metadata, actual variants, ordering above 2^53, quality, formatting, late callbacks and teardown. The [integration harness](../tests/extension/integration_test.go) runs both compiled commands and a [GJS consumer](../tests/extension/consumer.js) on temporary buses. It [compares presentation semantics](../tests/extension/view_test.go) against CLI JSON by owner and sequence, including all 17 fields, every frame of all 15 discovered scenarios, replay, service replacement during a getter and a new bus behind the same address. JSON is a test oracle only. Repeat with `go test -race -tags=integration,extension -count=5 -timeout=90s ./tests/extension ./internal/client ./cmd/deye-monitor`.

### Actual Shell review

[review.sh](../tests/shell/review.sh) is opt-in. Read it before running. It expects Bash, GNU coreutils, Bubblewrap with unprivileged namespaces, the development host's merged `/usr` layout (`/usr/lib64`, `/etc/ld.so.cache`, fonts), English locale, software rendering, GNOME Shell 51.2, gsettings, gnome-extensions, gdbus and D-Bus tools. It runs the installed Shell with `--wayland --no-x11 --headless --virtual-monitor` **inside** a disposable namespace with empty home and runtime paths, keyfile settings, separate private session and system buses without activation, and no host display, network or home mount. Only a fresh `.build/shell-*` output directory is mounted writable from the host. It never replaces your Shell. Do not run the inner commands on their own, install [the probe](../tests/shell/probe.js) on a desktop or remove isolation to work around permission errors. Use a disposable GNOME VM instead if unsupported. The old `--nested` flag is not in this version's help.

The probe waits for the expected sequence, uses virtual keys and captures the isolated stage after painting. Each run checks three disable/enable cycles, including `NameHasOwner` returning false for the old private connection. **Inspect** the PNGs and `shell.log` in each printed directory. They are ignored review artifacts, not installed files; remove only the specific review directories you created. Check the table below, aligned labels, scrollbar access, theme contrast, one indicator, no stale updates or extension/actor exceptions. Shell can report unavailable CalendarServer, GDM, audio, accessibility and other system services in this deliberately minimal environment. A Shell screen-lock notice is not a Deye alert.

**0.4.0 evidence:** ran and inspected real Shell 51.2 virtual displays, dark 1280×720, light 1280×720 with 140% text and high contrast 1024×700 with 125% text. Space, End, Home and Escape exercised with the button focused; open-menu updates, service loss/restart and repeated teardown verified. A separate long-label stress check wrapped the text. This is neither standalone GJS alone nor a test of a normal logged-in desktop. Full RTL layout, fractional/HiDPI monitor scaling, screen-reader output, translated catalogs and coexistence with a crowded customized panel still need desktop review. An Arabic language override alone did not establish RTL. Hardware assumptions remain [unverified](deye-monitor-architecture.md#hardware-validation-boundary).

## Optional per-user development installation

Only if you want to change a session, preferably in a disposable GNOME 51.2 VM. Check for existing copies first. The commands assume Bash, a standard XDG data path and the repository root. The final `mkdir` must succeed; it refuses existing files, directories and symlinks.

```sh
gnome-shell --version
uuid=deye-monitor@sdyachok.dev
base=${XDG_DATA_HOME:-$HOME/.local/share}/gnome-shell/extensions
gnome-extensions info "$uuid"   # stop if already installed
ls -ld "$base/$uuid" /usr/share/gnome-shell/extensions/"$uuid"  # expect neither
mkdir -p "$base" && mkdir "$base/$uuid" && cp -R extension/. "$base/$uuid/"
```

Shell discovers a new directory at session startup. On Wayland, save work and log out/in at your convenience, or start a fresh disposable session. Do not use `--replace` or Alt+F2 `r`. Disabling and re-enabling does not reliably reload changed ES modules; use a fresh session for code edits. In the target session:

```sh
gnome-extensions info deye-monitor@sdyachok.dev
gnome-extensions enable deye-monitor@sdyachok.dev
gnome-extensions info deye-monitor@sdyachok.dev
```

### Manual comparison in the test session

Use three terminals on **the same bus as the test Shell**, with no competing daemon. A separate `dbus-run-session` in a terminal will not feed an already-running Shell. The simulation controls affect all its clients. Run `make build` first. Initially expect the absent-service message, no SIM and no readings.

**Terminal 1 — start paused:**

```sh
.build/deye-monitord --simulate reference --paused --interval 1h
```

**Terminal 2 — leave running:**

```sh
.build/deye-monitor watch
```

**Terminal 3 — one frame per Enter:**

```sh
.build/deye-monitor status --verbose
for n in $(seq 2 15); do
    read -r -p "Advance to #$n? " || break
    .build/deye-monitor sim step && .build/deye-monitor status --verbose
done
.build/deye-monitor sim status
```

| Sequence | Virtual time | Compare with the open menu and panel |
| --- | --- | --- |
| 1 | — | `SIM:reference`, waiting, no zero-filled data |
| 2 | 0 s | 1.2 kW, connected, relay closed, 0 W import, 1,200 W solar, 65% |
| 3–4 | 5–10 s | Grid unavailable immediately, open, battery +24 A / 1,200 W discharge. Frequency retained from 0 s, hence Partial. CLI confirms only at #4. |
| 5–6 | 15–20 s | Voltage present, still open. #6 confirms voltage return, not connection. |
| 7–9 | 25–35 s | Closed and connected. #8 confirms once. |
| 10–11 | 40–45 s | Link lost; connected, readings retained from 35 s with ages 5 and 10 s. |
| 12–13 | 50–55 s | Link lost, dash, expired, connection unknown. No outage. |
| 14–15 | 60–65 s | Fresh and connected; no new confirmation. Completed, no aging. |

Expect SIM throughout and **no extension alerts**. Check open updates without focus jumps. Then in terminal 3:

```sh
.build/deye-monitor sim play
.build/deye-monitor sim pause
.build/deye-monitor sim select partial
for n in 1 2 3 4; do .build/deye-monitor sim step; done
.build/deye-monitor status --verbose
.build/deye-monitor sim restart
```

Replay clears the previous frame. Partial expires battery alone; restart clears readings again. Stop terminal 1 with Ctrl+C: expect no SIM and no retained values. Repeat terminal 1 for a new #1. Disable and re-enable three times with `gnome-extensions disable deye-monitor@sdyachok.dev` and `gnome-extensions enable deye-monitor@sdyachok.dev`; step while disabled. The CLI continues, and one indicator returns on the latest sequence. Stop both foreground jobs with Ctrl+C. Check keyboard access, larger fonts, narrow panels, light/dark/high contrast and different monitor scales where available.

### Troubleshooting and removal

Check the version, UUID directory (metadata directly inside), `gnome-extensions info`, whether user extensions are allowed, then `.build/deye-monitor diagnostics` and foreground daemon stderr. An absent CLI is not an extension error. For local log review use `journalctl --user -b _COMM=gnome-shell --grep='deye-monitor@sdyachok.dev' -n 40 --no-pager`; check the session journal if Shell is not logged there. Do not publish unrelated logs, addresses or identifiers.

To remove **only your own copy** after verifying its path, disable it, then use the user-extension uninstaller. No daemon or systemd change is needed.

```sh
gnome-extensions info deye-monitor@sdyachok.dev
gnome-extensions disable deye-monitor@sdyachok.dev
gnome-extensions uninstall deye-monitor@sdyachok.dev
```
