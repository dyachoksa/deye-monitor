# Deye Monitor — per-user development bundle

Linux x86-64, one logged-in user and a session D-Bus. The two binaries need no Go toolchain. GNOME Shell 51 and a systemd user manager are optional. This is a development build, not a signed release. **Use your own account only.** No administrator privileges, machine-wide service or system extension is needed.

## Verify before use

Obtain the `.tar.gz` and matching `.tar.gz.sha256` from a trusted source. In their directory run `sha256sum -c deye-monitor-0.9.0-dev-linux-amd64.tar.gz.sha256`. A checksum detects corruption; it does not authenticate the publisher. Extract the archive into a new, empty directory. From the extracted `deye-monitor-0.9.0-dev-linux-amd64` directory:

```sh
sha256sum -c SHA256SUMS
cat BUILD.txt
./bin/deye-monitor version
./bin/deye-monitord --version
```

Both commands identify the same development version, OS/architecture and source revision. `-dirty` indicates local changes; `unknown` means the build has no revision information. The optional extension ZIP carries the same `version-name` and `revision` in `metadata.json`.

## Try it without installing

Use two terminals in the same session, from the extracted directory. If a daemon is already running, do not replace it. The first command deliberately selects simulation and never contacts a logger:

```sh
./bin/deye-monitord --simulate reference
```

```sh
./bin/deye-monitor watch
```

Expect `SIM:reference`. Stop each command with Ctrl+C. No source is selected by default. The CLI and extension never start the daemon.

## Passive relay comparison (optional, foreground only)

You can run this bundle's daemon with the existing CLI and GNOME extension. No installation, login-startup change or extension reload is needed. **Only start with fresh approval for continuous live reads** on the intended logger. Stop the installed user service and any foreground daemon first. Use the saved logger preference; a systemd-only environment fallback is not inherited by a terminal. Do not start a second instance or put this command in a service override.

From the verified extracted directory, in a Bash terminal:

```bash
record_dir=$(mktemp -d "$HOME/deye-relays.XXXXXXXX") &&
printf 'Recording: %s/relay.jsonl\n' "$record_dir" &&
./bin/deye-monitord --live-sg05lp3 --record-relays "$record_dir/relay.jsonl"
```

This starts normal live polling immediately after bus ownership, including retries and resume. It creates a new private file; use a fresh directory for each run. The first valid sample and changes of either bit are written as JSON lines. A quiet file is normal. Check the regular menu for current telemetry. When a natural event occurs, note the display time, grid connection and Smart Load status if available. Do not switch settings or provoke an outage. **Ctrl+C stops monitoring and recording.** Inspect `cat "$record_dir/relay.jsonl"` in the same terminal. Review and delete the local recording when no longer needed.

`at` is UTC (relay receipt for samples); `phase_at` is the separate voltage receipt. `bit2` is the grid relay, `bit3` the GEN/Smart Load flag, `volts` is L1/L2/L3. `change` means the sampled bits differed, not a confirmed grid event. `read_gap`, `invalid_flags` and `clock_gap` break continuity. The next `baseline` is not a transition. Recording does not change normal grid evaluation or notification preferences. No address, serial or battery readings are recorded. The file can reveal power history; keep it private. A write error or 4096 records stops recording with a warning, **not polling**. No automatic restart or file rotation.

## Optional per-user placement

From the verified extracted directory, use Python 3.12+ as your own non-root user. Keep this directory intact for removal. Check the destinations first; if anything is already installed, follow **Upgrade and rollback** below. Review any existing service drop-ins and login enablement first: they can still take effect at the next login.

```sh
python3 -I install.py install --unit --extension
```

Omit `--unit` or `--extension` to skip that component. With neither option only the two commands are installed. Use the same options, HOME and XDG paths throughout. The helper rejects relative overrides, symlinked paths, unsafe permissions and differing destination files. Use private, user-owned roots. Do not run concurrent installers or edit destinations during the operation.

| Bundle file | User destination |
| --- | --- |
| `bin/deye-monitor` and `bin/deye-monitord` | `~/.local/bin/` (keep executable permissions) |
| `systemd/user/deye-monitord.service` | `$XDG_CONFIG_HOME/systemd/user/` (default `~/.config/systemd/user/`) |
| Shell ZIP and `extension/gschemas.compiled` | `$XDG_DATA_HOME/gnome-shell/extensions/deye-monitor@sdyachok.dev/` (data default `~/.local/share/`); schema stays in `schemas/` inside the extension. |

The user unit expects `%h/.local/bin/deye-monitord`. Copying it does not select a source, enable login startup or start monitoring. Leave it inactive until explicitly configured. Use only `systemctl --user` for this unit. The extension may require a fresh login before it appears in Extensions. Enabling the extension is a separate user choice.

Verify with `~/.local/bin/deye-monitor version` and `~/.local/bin/deye-monitord --version`. Compare both with `BUILD.txt`. After changing the unit, run `systemctl --user daemon-reload`. Only start the service after [choosing and reviewing one source](#persistent-user-service). For changed Shell code, log out and back in before enabling it again; toggling alone may leave old modules loaded.

### Upgrade and rollback

1. Stop foreground daemons and watchers. If running as a user service, use `systemctl --user stop deye-monitord.service`. Check `systemctl --user is-enabled deye-monitord.service` if using the unit. If enabled, record that choice and disable it with `systemctl --user disable deye-monitord.service` before logging out: stopping alone does not prevent the next login from restarting a previously configured live source. Disable the extension in Extensions and close Preferences. Leave everything stopped until verification is complete.
2. Identify the previous files. The 0.8.0 manual layout has no ownership receipt. Check each destination in the table; never assume a matching name proves ownership. If unsure, stop. Move **only your old** binaries, base unit and complete UUID directory, as applicable, to fresh private backup locations outside the search paths. Keep a record of their original paths. Leave `deye-monitord.service.d/`, environment files and GSettings alone. For older managed bundles you can instead remove with the old helper and keep the verified old bundle for rollback.
3. Install and verify as above. Repeating the command skips matching files. The helper preflights selected files and uses hard links in each destination directory to publish complete files individually, not as a single transaction. After an interruption, rerun the same command to finish, or remove the partial installation with the same bundle. If a crash left temporary files or conflicting contents, inspect them before proceeding; do not force replacement.
4. To roll back, remove the new files as below, check the original paths are vacant and move the backups back exactly, or reinstall the previous verified bundle. Reload the user manager if needed, then follow the same restart and login precautions. The extension UUID and settings schema stay the same; no preferences reset is required. Restore login startup only by explicit choice after reviewing the source and its authorization.

### Removal

Stop clients and daemon and disable the extension as for an upgrade. For permanent removal, if you previously enabled login startup, run `systemctl --user disable deye-monitord.service` before removing the unit. From the **same verified build**, with the original options:

```sh
python3 -I install.py remove --unit --extension
```

The helper compares content and modes, not an ownership database. It will remove **any exact match** at the selected paths, including identical manual copies. Check those paths first. Missing files are skipped. Modified files or extra extension entries block removal. Private configuration, drop-ins, preferences and shared parent directories remain. Run `systemctl --user daemon-reload` if the unit was removed. The helper itself never invokes systemd, GNOME or either executable.

## Persistent user service

Optional, after installing with `--unit`. The installer never copies `examples/` into your configuration. The base service exits 2 without a source and does not retry configuration errors. These examples persist the choice across starts; they do **not** enable startup at login.

Stop any foreground daemon. If the unit is already running, stop it with `systemctl --user stop deye-monitord.service`. Check `systemctl --user is-enabled deye-monitord.service` before changing modes. If enabled, disable it with `systemctl --user disable deye-monitord.service` unless the new source is explicitly intended and authorized for future logins.

Use one shell in the extracted directory. Your user manager and shell must agree on the absolute XDG configuration root (`%E` in the unit). Check the directories are yours, not symlinks or writable by others:

```sh
config=${XDG_CONFIG_HOME:-$HOME/.config}
unit="$config/systemd/user/deye-monitord.service"
dropins="$unit.d"
mkdir -p -m 700 "$dropins"
ls -la "$dropins"
```

Use **one** `source.conf`. Inspect all existing overrides first, including old `simulation.conf` files. Move previous source overrides to a private backup outside the drop-in directory while stopped. Do not stack examples: systemd can silently replace an earlier `ExecStart`. Do not combine them with other overrides supplying a logger address, environment file or launch command. Stop on any error. The creation commands below use shell noclobber and expect absent destinations.

### Simulation

```sh
(set -C; umask 077; cat examples/simulation.conf.example > "$dropins/source.conf")
```

This explicitly selects `--simulate reference` and unsets the logger variable. Expect `SIM:reference`. It never reads the logger.

### Live SG05LP3

**Only with fresh authorization for the intended monitoring period.** Starting the service initiates local reads and it can retry after failures or resume. Do not enable login startup for a bounded trial. No endpoint or credentials are included. The daemon evaluates grid state from the grid relay and phase voltages. Review existing GNOME notification choices before upgrading: enabled alerts now apply to confirmed live changes. Notifications default off. Lost telemetry is not a power outage.

**Preferred: GNOME Extensions → Deye Monitor → Preferences → Live Monitoring.** Enter the logger’s private IPv4 address without a port and choose **Save**. No daemon is needed. The address is visible in Preferences, so redact it in screenshots. Saving does not select live mode, test connectivity or change a running daemon. The next explicit live start reads `$XDG_CONFIG_HOME/deye-monitor/logger.ipv4` (default `~/.config/deye-monitor/logger.ipv4`). This user-owned `0600` file contains only the address. Keep the directory private. An invalid or unsafe saved file blocks live startup; repair its permissions or move it aside while stopped.

**Alternative: environment variable.** Clear the Preferences field and save first if switching back. Only when `logger.ipv4` is absent does the daemon use `DEYE_LOGGER_IPV4`. Review any previous fallback before clearing. The following `logger.env` setup is optional and unnecessary with a saved address. Create the private file once. If it already exists, inspect and reuse it privately instead of overwriting it. Require a user-owned `0700` directory and regular `0600` file, neither symlinked. These are setup requirements for systemd, not daemon-enforced permission checks on `logger.env`.

```sh
mkdir -p -m 700 "$config/deye-monitor"
(set -C; umask 077; printf 'DEYE_LOGGER_IPV4=\n' > "$config/deye-monitor/logger.env")
```

In a private editor, fill in the value after `=` with one authorized RFC 1918 IPv4 literal, no hostname, port or `export`. Keep it out of commands, shared logs and the repository. Do not source the file into your shell.

**For either method**, select the live example **instead of** simulation:

```sh
(set -C; umask 077; cat examples/live-sg05lp3.conf.example > "$dropins/source.conf")
```

The drop-in clears an inherited address before loading `%E/deye-monitor/logger.env`. The leading `-` lets systemd continue without `logger.env` when using Preferences. Without a saved address, a missing, empty or invalid fallback fails with exit 2 before bus access. There is no fallback to simulation.

### Verify, start and switch

```sh
systemd-analyze --user verify "$unit"
systemctl --user daemon-reload
systemctl --user cat deye-monitord.service
```

Review the effective unit and drop-ins privately. Structural verification does not validate the address. Only after confirming the intended source and authorization, start it explicitly:

```sh
systemctl --user start deye-monitord.service
systemctl --user status deye-monitord.service
~/.local/bin/deye-monitor status --verbose
```

Readiness means D-Bus ownership, not fresh measurements. Expect `SIM:reference` or `LIVE:SG05LP3` as selected. On failure inspect `journalctl --user -u deye-monitord.service -n 50` privately. Exit 2 can also mean another daemon owns the name. Stop the other instance or fix the configuration; do not start repeated copies.

To switch modes or update the address, stop the service first. For an address-only change, save the new value and start again when authorized; no drop-in change is needed. For a mode change, back up the previous `source.conf` outside the drop-in directory, select just one example, then repeat verification, reload and start. A reload alone does not change a running daemon. To return to an unconfigured state, stop and disable the unit, move the source override out and reload without starting. Keep the private file secure or remove it separately when no longer needed.
