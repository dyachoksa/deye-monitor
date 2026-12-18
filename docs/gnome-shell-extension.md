# Deye Monitor for GNOME Shell

The single right-hand panel button shows **grid or communication status**, inverter-visible active load and battery charge. Open it for power flows and the evidence behind each reading. It does not claim whole-home coverage. **SIM means simulation**, including before the first observation, after a reset, at completion and during telemetry loss. For [live monitoring](daemon.md#live-monitoring), the menu identifies `LIVE:SG05LP3` without SIM. The daemon supplies relay and grid state. Confirmed live changes use the existing notification switches, off by default; SIM permission is not required.

Target and tested environment: GNOME Shell and `gnome-extensions` 51.2, GJS 1.90.2, Gio/GLib 2.90.2, Linux, session D-Bus (dbus-daemon 1.16.6). The [metadata](../extension/metadata.json) declares Shell **major 51**, not other majors or a tested range of minor releases. `deye-monitor@sdyachok.dev` comes from the Go module domain. **0.6.0** is the project milestone, not an extension catalog build number or a release. No optional metadata version is assigned.

## Read the panel and menu

| Panel symbol or text | Meaning in the menu |
| --- | --- |
| Yellow `SIM` | Simulation only. Disappears when the service is gone. |
| Green plug / red slashed plug | Connected / grid unavailable. Zero grid import can be normal. |
| Amber clock | Voltage present, disconnected. The relay has not closed. |
| Amber triangle | Phase loss. See the named phases in the menu or `status --verbose`. Older daemons without `MissingPhaseMask` still show the clock. |
| Amber open switch / question mark | Disconnected with unknown cause / connection unknown. |
| Blue circular arrows | Connecting or awaiting the first reading. |
| Orange crossed link | Logger communication lost, **not** a grid determination. Valid retained values can still be shown. |
| Orange minus in circle | No usable service connection. Open the menu for the specific error. |
| Lightning bolt | Load, independent of battery discharge. |
| Horizontal battery | Fill and percentage show SOC. Up means charging, down means discharging, `!` means low charge. |
| `—` | That measurement is unavailable, invalid or expired. A real zero is `0 W` or `0%`. Other fields remain independent. |

The packaged symbolic SVGs use filled outlines (Shell recolors fills, not strokes). Shapes remain distinguishable without color. The menu identifies partial data; the panel avoids long text badges. The accessible name includes source, health, grid, load and, when shown, battery. The panel uses locale-formatted whole W below 1,000 W and hundredths of kW above or at that boundary. Sub-watt values keep fractions, with scientific notation for very small nonzero values. The menu uses W, up to three decimals, not rounded panel kW. For example, `SIM 1.20 kW 65%` corresponds to `SIM:reference`, `Connected`, `1,200 W`, `65%` at sequence 2 in English.

- **Overview:** full source, telemetry, grid, total active load, battery charge (%) and optional solar generation (W).
- **Load by phase:** L1, L2, L3 active W. **Grid:** import and optional export (W), open/closed relay, L1/L2/L3 input V and Hz. The client applies no voltage thresholds.
- **Battery:** V, signed A (positive discharge, negative charge), temperature in °C if supplied, separate nonnegative charging and discharging W.
- **Last updated at:** local clock time of the newest usable or expired observation on the polling path. A failed poll does not advance it. Simulation uses the publication time because observation times are virtual. No readings means `—`. Use `deye-monitor status --verbose` for sequence, individual ages and diagnostic timestamps.

[Loopback polling tests](modbus-tcp-adapter.md) compare the production GJS view model to CLI JSON, not rendered Shell pixels. For `LIVE:SG05LP3`, **Online** requires valid total and per-phase load, three phase voltages, battery percentage, voltage, current, charge and discharge. Temperature must be valid when supplied; older snapshots can omit it. Zero load is valid, including on L3. Frequency first appears on the exchange cycle; waiting for that first sample does not cause a warning. An invalid or stale relay warns; older daemons can omit it. Unsupported readings stay blank without causing a permanent partial-data warning. Import is positive-only and optional; a stale reading still triggers the warning. For non-SIM snapshots a positive age alone does not imply partial data: sequential reads can finish milliseconds apart.

Valid means current by the daemon's rules. The single timestamp does not mean that every measurement was sampled together. Missing fields show `—`, invalid fields `Rejected`, stale fields `Expired` without historical payload. Other fields remain independent. No ticking ages, local expiration or guessed playback state. A paused or completed simulator can be silent indefinitely.

Click the button, or use Ctrl+Alt+Tab to focus the top bar, move to the indicator and press Space. Scroll with the wheel, arrows, Page Up/Down or Home/End; Escape dismisses the menu. Information is not a set of clickable actions. Rows update in place even while open. Opening the menu does not request new data.

## When readings are absent

Connecting shows circular arrows and dashes. A missing service asks you to start `deye-monitord` in the same session. The menu distinguishes a missing bus from a failed request while reconnecting. An incompatible response shows an error and suggests checking the service version. None of these states reuses old measurements or claims a grid outage. An owned but empty simulation instead shows `SIM —`, waiting for data and unknown connection. Subsequent compatible snapshots replace the status automatically.

## Battery warning and language

Both power readings must be valid, with one positive and the other zero, to show direction. No direction is inferred from grid status. Without SOC the marker is hidden. Charging takes precedence over a low-charge warning, which takes precedence over discharge. The threshold is inclusive, default 15%, range 0–100. This is a visual warning, not a notification or inverter setting.

After installation, optionally change the threshold in your own session (example: 20%). The panel redraws immediately without polling. Use `reset` instead of `set` and omit the number to restore 15%.

```sh
gsettings --schemadir "${XDG_DATA_HOME:-$HOME/.local/share}/gnome-shell/extensions/deye-monitor@sdyachok.dev/schemas" set org.gnome.shell.extensions.deye-monitor low-battery-threshold 20
```

English is the source language. Ukrainian sessions use the bundled [catalog](../extension/po/uk.po), including `Вт` and `кВт`. Number formatting follows the locale. Source IDs and the `SIM` badge do not change.

## Preferences and notifications

Use the preferences button for Deye Monitor in GNOME Extensions. The native [Libadwaita window](../extension/prefs.js) works without a daemon.

**Live Monitoring → Logger IPv4 address** accepts a private IPv4 literal without a port. Choose **Save** or press Enter. This writes a private [daemon preference](daemon.md#live-monitoring), not a GSettings key. It takes precedence over `DEYE_LOGGER_IPV4` at the next explicit live start. Clear the field and save to return to the environment fallback. The address is visible in the editor; keep screenshots private. Saving does not start, stop or redirect a running daemon, select a source or contact the logger.

Tab through the controls, use Space to toggle or reset and the arrow keys to adjust the percentage. Display and notification changes apply immediately. **Reset to Defaults** clears just these extension overrides, not the logger address. The [local schema](../extension/schemas/org.gnome.shell.extensions.deye-monitor.gschema.xml) keeps its ID, path and integer threshold; existing values survive an upgrade. Recompile and deploy the whole extension including the new schema and catalog, then start a fresh Shell session. No data migration or daemon restart is needed.

| Key | Default | Effect |
| --- | --- | --- |
| `show-battery` | on | Top bar charge and warning. Off hides the battery group, not the menu readings, grid/link symbol, load or SIM. |
| `show-direction` | on | Charge/discharge arrows. Hiding arrows does not turn charging into a low warning. |
| `low-battery-threshold` | 15% | Inclusive 0–100, visual only. Both battery options depend on showing charge. |
| `show-solar-generation` | off | Show solar generation in the menu. |
| `show-grid-export` | off | Show export under Grid. Both menu switches work independently and do not enable new logger reads. Unsupported values show `—`. |
| `notifications` | off | Master switch. While off, choices below are insensitive but retained. |
| `notify-outage` | on | Confirmed **grid unavailable**: open relay, voltage absent on all inputs. |
| `notify-voltage` | on | Confirmed **voltage present, disconnected**: at least one phase, relay open. No claim about other phases. |
| `notify-reconnected` | on | Confirmed **connected**: the relay closed, including a direct return without a voltage alert. |
| `notify-simulation` | off | Additional permission required for `SIM:` sources. Every simulated title begins with **SIM**. |

[Decision logic](../extension/controller.js) uses a confirmed `From` → `To`, never differences between display states. Both endpoints must be distinct, known grid states and `To` must match the online `Grid`. Any other known origin qualifies, including **disconnected, cause unknown**; that state as a destination is silent. **Unknown** breaks continuity. A phase warning by itself never notifies; a simultaneous confirmed transition can. No battery, link or service alerts.

A signal must follow a usable online publication from the same source, unique owner and connection generation, with the next decimal sequence. The first signal can beat the getter but cannot notify. A getter is always historical. Loss, reset, incompatible data, skipped publications, owner/bus replacement or reload require a new baseline. There is no backfill. Changing settings only repaints cached display data or changes future permissions. The stream consumes muted or failed deliveries too. Normal-urgency Shell notifications obey GNOME policy and Do Not Disturb; submission does not guarantee a visible banner. Disable tears down the source and its notifications.

## Design and lifecycle

See the [original plan](plans/0.4.0-gnome-shell-extension.md) and [panel refinement](plans/0.5.1-panel-refinement.md). Run `make extension-resources`, then install **only** [extension/](../extension/), including generated resources. No CLI, Node, acquisition controls, history, logger access or daemon activation in the extension.

1. [extension.js](../extension/extension.js) constructs a fresh `PanelMenu.Button`, `PopupMenu` content and keyboard-scrollable `St.ScrollView` on enable. [Scoped CSS](../extension/stylesheet.css) uses relative spacing and inherited colors. Text is plain, not markup. Strings use extension gettext. Disable disconnects the controller’s settings listener. Display callbacks reuse the last event and cannot enter the delivery path.
2. [monitor.js](../extension/monitor.js) opens its own asynchronous Gio connection to the explicit local `DBUS_SESSION_BUS_ADDRESS` (`unix:path=` or `unix:abstract=`, one address). It watches `dev.sdyachok.DeyeMonitor` without activation. For each unique owner it subscribes to `Monitor1.SnapshotUpdated` at `/dev/sdyachok/DeyeMonitor` before sending that owner one `GetSnapshot`. Setup and getter each have a five-second bound. Absent owners require no polling. Transient failures reconnect using one timer, starting at 250 ms and doubling up to 5 s. A winning signal survives a failed getter. Incompatible bodies wait for a compatible signal or owner change.
3. [snapshot.js](../extension/snapshot.js) checks the [wire contract](dbus-api.md), including Gio's outer tuple `((sxsxssssa{s(sxd)}(sxb)))`. One main-loop stream accepts strictly increasing canonical positive uint64 decimal strings using `BigInt`. A signal can establish the baseline. Resets clear readings, not sequence ordering. The [presenter](../extension/presentation.js) uses `Grid`, never `From` or `To`. There is no lossless history or reconstruction across gaps.
4. Owner loss invalidates callbacks before cancellation and unsubscribe. Bus replacement starts a fresh lifetime even if the same unique name is reused. Disable also removes the name watch, closed handler and timeout, closes only the owned connection, destroys the button/menu and releases references. No shared Shell bus changes. If the actual address changes outside Shell's environment, a new session may be necessary.

## Verify without touching your desktop

Run from the repository root. Ordinary Go checks do **not** exercise GJS. Use Go 1.27.5+, GJS with Gio, GioUnix and GLib, `glib-compile-schemas`, gettext `msgfmt`, `xgettext`, `msgcmp`, dbus-daemon and local Unix sockets. Missing prerequisites are failures. No systemd, real session bus, inverter or graphical login required.

```sh
export DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent
export GOCACHE="$PWD/.build/go-cache" GOPROXY=off # requires cached Go modules
make check-extension           # test-extension + test-extension-integration
make review-shell              # separate: dark, light and high contrast in English and Ukrainian
```

Without Make, keep the same exports:

```sh
glib-compile-schemas --strict extension/schemas
mkdir -p extension/locale/uk/LC_MESSAGES
msgfmt --check -o extension/locale/uk/LC_MESSAGES/deye-monitor.mo extension/po/uk.po
mkdir -p .build
xgettext -L JavaScript --from-code=UTF-8 -k_ -o .build/deye.pot extension/*.js
xgettext -j --from-code=UTF-8 -o .build/deye.pot extension/schemas/*.gschema.xml
msgcmp extension/po/uk.po .build/deye.pot
GIO_USE_VFS=local GSETTINGS_BACKEND=memory gjs -m tests/extension/unit.js
go test -tags=integration,extension -count=1 -timeout=90s ./tests/extension ./internal/modbus
go build -o .build/ ./cmd/...
bash tests/shell/review.sh dark
bash tests/shell/review.sh light
bash tests/shell/review.sh contrast
bash tests/shell/review.sh uk-dark
bash tests/shell/review.sh uk-light
bash tests/shell/review.sh uk-contrast
```

[Unit fixtures](../tests/extension/unit.js) check metadata, actual variants, ordering above 2^53, quality, formatting, late callbacks and teardown. The [integration harness](../tests/extension/integration_test.go) runs both compiled commands and a [GJS consumer](../tests/extension/consumer.js) on temporary buses. It [compares presentation semantics](../tests/extension/view_test.go) against CLI JSON by owner and sequence, including all 17 fields, every frame of all 15 discovered scenarios, replay, service replacement during a getter and a new bus behind the same address. JSON is a test oracle only. Repeat with `go test -race -tags=integration,extension -count=5 -timeout=90s ./tests/extension ./internal/client ./cmd/deye-monitor`.

The recording sink expects exactly one outage at #4, voltage at #6 and reconnection at #8; silence everywhere else including #10–15. Replay after #16 reset yields #19/#21/#23 only. [Loopback checks](../internal/modbus/extension_test.go) toggle battery visibility during counted acquisition and compare the connection, subscription, publication and readings. These checks send no desktop notifications. The delivery failure warning in `test-extension` is intentional.

The separate [SG05LP3 private-bus replay](hardware-validation.md#private-bus-sg05lp3-replay) exercises the same GJS consumer against the compiled CLI using sanitized payloads and a paced in-memory source. Its SIM alerts occur at #5, #7 and #9. No alerts are expected on timeout, expiry, recovery or battery visibility redraw. This test is not a selectable desktop scenario.

The [restricted replay](hardware-validation.md#restricted-integration-evidence) instead uses full-speed pacing and in-memory Modbus frames. The recording client must show 100% SOC with a discharge arrow for 113 W discharge, 0 W on L3, 18.8 °C, 54.09 V and +2.13 A, followed by 49.95 Hz on exchange, connected grid and no startup alert. A separate accelerated replay exercises the live source label with GEN still on during the outage, one notification per confirmed change and no duplicates on redraw.

### Actual Shell review

[0.9.0 review results](plans/0.9.0-packaging-and-stabilization.md#phase-5b--isolated-desktop-review) cover six language and appearance combinations. The older `uk` argument remains available for the unscaled Ukrainian default appearance.

[review.sh](../tests/shell/review.sh) is opt-in. Read it before running. It expects Bash, GNU coreutils, Bubblewrap with unprivileged namespaces, the development host's merged `/usr` layout (`/usr/lib64`, `/etc/ld.so.cache`, fonts), English and Ukrainian UTF-8 locales, software rendering, GNOME Shell 51.2, gsettings, gnome-extensions, gdbus and D-Bus tools. It runs the installed Shell with `--wayland --no-x11 --headless --virtual-monitor` **inside** a disposable namespace with empty home and runtime paths, keyfile settings, separate private session and system buses without activation, and no host display, network or home mount. Only a fresh `.build/shell-*` output directory is mounted writable from the host. It never replaces your Shell. Do not run the inner commands on their own, install [the probe](../tests/shell/probe.js) on a desktop or remove isolation to work around permission errors. Use a disposable GNOME VM instead if unsupported. The old `--nested` flag is not in this version's help.

Review also needs GTK 4, Libadwaita and the matching Shell Extensions GResource and Shew typelib. [Preferences review](../tests/shell/preferences.js) loads the actual extension entry point into an `Adw.PreferencesWindow` before the daemon starts, explicitly sets GTK appearance without a portal, checks sensitivity and edits, reopens in a second process and resets with Space. This tests the window, not the Extensions application launcher. Inspect `prefs-defaults.png`, `prefs-edited.png`, `prefs-reset-focus.png` and `prefs-reset.png`. Shell captures `banner4.png`, `banner6.png` and `banner8.png` with the menu closed, dismissing each native SIM alert before continuing. Inspect `threshold.png`, `hidden.png` and `restored.png` at the same paused #32. After the reload at #4, `dnd.png` checks a new voltage notification retained under Do Not Disturb without a banner. `off-dnd.png` follows source destruction on disable. No personal settings or host notifications are used.

The `relay-open` and `grid-unknown` captures use isolated presentation fixtures (`SIM:panel-fixture`), not daemon evaluations. Other snapshots come from the daemon, including phase loss, direction and low SOC. Threshold set/reset checks reuse one paused publication in the disposable keyfile backend.

The probe waits for the expected sequence, uses virtual keys and captures the isolated stage after painting. Each run checks three disable/enable cycles, including `NameHasOwner` returning false for the old private connection. **Inspect** the PNGs and `shell.log` in each printed directory. They are ignored review artifacts, not installed files; remove only the specific review directories you created. Check the table below, aligned labels, scrollbar access, theme contrast, one indicator, no stale updates or extension/actor exceptions. Shell can report unavailable CalendarServer, GDM, audio, accessibility and other system services in this deliberately minimal environment. A Shell screen-lock notice is not a Deye alert.

**Panel refinement:** Shell 51.2 review includes an additional Ukrainian session, the new grid, communication and battery symbols, a narrow layout at 1024 pixels, and a check for truncated panel labels. Review the actual textures as well as the logs: symbolic SVG strokes need to be converted to filled outlines in the installed copies. A more crowded desktop or larger font can still constrain the indicator.

**0.4.0 evidence:** ran and inspected real Shell 51.2 virtual displays, dark 1280×720, light 1280×720 with 140% text and high contrast 1024×700 with 125% text. Space, End, Home and Escape exercised with the button focused; open-menu updates, service loss/restart and repeated teardown verified. A separate long-label stress check wrapped the text. This is neither standalone GJS alone nor a test of a normal logged-in desktop. Full RTL layout, fractional/HiDPI monitor scaling, screen-reader output, translated catalogs and coexistence with a crowded customized panel still need desktop review. An Arabic language override alone did not establish RTL. Hardware assumptions remain [unverified](deye-monitor-architecture.md#hardware-validation-boundary).

## Optional per-user development installation

For the packaged ZIP, see [per-user placement](user-bundle.md#optional-per-user-placement). Its `metadata.json` reports the same development `version-name` and `revision` as the bundled commands. The source metadata carries the version name; packaging adds the revision without modifying the source. Neither method requires system-wide installation.

Only if you want to change a session, preferably in a disposable GNOME 51.2 VM. Check for existing copies first. The commands assume Bash, a standard XDG data path and the repository root. The final `mkdir` must succeed; it refuses existing files, directories and symlinks.

```sh
make extension-resources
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
| 2 | 0 s | 1.20 kW, connected, relay closed, 0 W import, 1,200 W solar if enabled, 65% |
| 3–4 | 5–10 s | Grid unavailable immediately, open, battery +24 A / 1,200 W discharge. Frequency retained from 0 s, hence Partial. CLI confirms only at #4. |
| 5–6 | 15–20 s | Voltage present, still open. #6 confirms voltage return, not connection. |
| 7–9 | 25–35 s | Closed and connected. #8 confirms once. |
| 10–11 | 40–45 s | Link lost; connected, readings retained from 35 s, with ages available in verbose CLI output. |
| 12–13 | 50–55 s | Link lost, dash, expired, connection unknown. No outage. |
| 14–15 | 60–65 s | Fresh and connected; no new confirmation. Completed, no aging. |

With defaults, expect SIM throughout and **no extension alerts**. Check open updates without focus jumps. Then in terminal 3:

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

Missing preferences or keys? Check the complete extension copy and compiled schema. Missing banners? Check the master, category, SIM permission and GNOME Do Not Disturb; enable before the live confirmation, not after it. If isolated review fails, inspect the printed `shell.log` for missing dependencies; never rerun inner commands on the host.

Check the version, UUID directory (metadata directly inside), `gnome-extensions info`, whether user extensions are allowed, then `.build/deye-monitor diagnostics` and foreground daemon stderr. An absent CLI is not an extension error. For local log review use `journalctl --user -b _COMM=gnome-shell --grep='deye-monitor@sdyachok.dev' -n 40 --no-pager`; check the session journal if Shell is not logged there. Do not publish unrelated logs, addresses or identifiers.

To remove **only your own copy** after verifying its path, disable it, then use the user-extension uninstaller. No daemon or systemd change is needed.

```sh
gnome-extensions info deye-monitor@sdyachok.dev
gnome-extensions disable deye-monitor@sdyachok.dev
gnome-extensions uninstall deye-monitor@sdyachok.dev
```
