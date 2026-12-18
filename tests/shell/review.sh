#!/usr/bin/env bash
# Run from the project root, after building both commands. No host session fallback.
set -eu
export DBUS_SESSION_BUS_ADDRESS=unix:path=/nonexistent
case ${1:-dark} in
    dark|light|contrast|uk|uk-dark|uk-light|uk-contrast) ;;
    *) echo 'Usage: bash tests/shell/review.sh [dark|light|contrast|uk|uk-dark|uk-light|uk-contrast]' >&2; exit 2 ;;
esac
for file in .build/deye-monitor .build/deye-monitord extension/prefs.js extension/schemas/gschemas.compiled; do
    test -r "$file" || { echo "Missing review prerequisite: $file" >&2; exit 1; }
done
for command in bwrap timeout; do
    command -v "$command" >/dev/null || { echo "Missing review command: $command" >&2; exit 1; }
done
out=$(mktemp -d .build/shell-XXXXXX)
trap 'echo "Review failed; see $out/shell.log" >&2; tail -n 12 "$out/shell.log" >&2' ERR
echo "Review captures and shell.log in $out"
# This layout targets the development machine's merged /usr. Only a fresh
# output directory is writable outside the namespace. No system bus mount,
# Wayland socket, home directory, service activation or network access.
timeout -k 3 80 bwrap --unshare-all --die-with-parent --new-session --clearenv \
    --ro-bind /usr /usr --symlink usr/lib /lib --symlink usr/lib64 /lib64 --symlink usr/bin /bin \
    --ro-bind /etc/fonts /etc/fonts --ro-bind /etc/ld.so.cache /etc/ld.so.cache \
    --proc /proc --dev /dev --tmpfs /tmp --dir /run --dir /var --setenv DEYE_ISOLATED_REVIEW 1 \
    --ro-bind extension /extension --ro-bind tests/shell/probe.js /probe.js \
    --ro-bind tests/shell/preferences.js /preferences.js \
    --ro-bind .build/deye-monitor /cli --ro-bind .build/deye-monitord /daemon \
    --bind "$out" /out --chdir /tmp --setenv HOME /tmp/home --setenv XDG_RUNTIME_DIR /tmp/runtime \
    --setenv LANG en_US.UTF-8 --setenv GSETTINGS_BACKEND keyfile --setenv GIO_USE_VFS local \
    --setenv LIBGL_ALWAYS_SOFTWARE 1 --setenv XDG_CURRENT_DESKTOP GNOME --setenv XDG_SESSION_TYPE wayland \
    /bin/bash -seu -- "${1:-dark}" >"$out/shell.log" 2>&1 <<'ISOLATED'
ulimit -c 0
gnome-shell --version | grep -F 'GNOME Shell 51.2' || { echo 'Expected GNOME Shell 51.2' >&2; exit 1; }
command -v gjs || { echo 'Missing gjs for GTK preferences review' >&2; exit 1; }
export prefs_resource=/usr/share/gnome-shell/org.gnome.Shell.Extensions.src.gresource
test -r "$prefs_resource" || { echo "Missing $prefs_resource" >&2; exit 1; }
base=$HOME/.local/share/gnome-shell/extensions
mkdir -m700 -p "$base/probe@test" "$XDG_RUNTIME_DIR"
printf 'test:x:%s:%s:test:/tmp/home:/bin/bash\n' "$(id -u)" "$(id -g)" >/etc/passwd
printf 'test:x:%s:\n' "$(id -g)" >/etc/group
dbus-uuidgen --ensure=/etc/machine-id
cat >bus.conf <<'CONFIG'
<busconfig><type>session</type><listen>unix:path=/tmp/runtime/bus</listen>
<policy context="default"><allow send_destination="*"/><allow receive_sender="*"/><allow own="*"/></policy></busconfig>
CONFIG
cp -r /extension "$base/deye-monitor@sdyachok.dev"
cp /probe.js "$base/probe@test/extension.js"
cp /extension/snapshot.js "$base/probe@test/snapshot.js"
echo '{"uuid":"probe@test","name":"Probe","description":"Isolated review","shell-version":["51"]}' > "$base/probe@test/metadata.json"
export DBUS_SYSTEM_BUS_ADDRESS=unix:path=/tmp/runtime/system
dbus-daemon --config-file=/tmp/bus.conf --address="$DBUS_SYSTEM_BUS_ADDRESS" --fork
exec dbus-run-session --config-file=/tmp/bus.conf -- /bin/bash -seu -- "$1" <<'SESSION'
uuid=deye-monitor@sdyachok.dev
gsettings set org.gnome.shell enabled-extensions "['probe@test', '$uuid']"
gsettings set org.gnome.shell welcome-dialog-last-shown-version '51.2'
gsettings set org.gnome.desktop.interface enable-animations false
# Keep the sandbox's no-GDM lock warning off the preferences window.
gsettings set org.gnome.desktop.notifications show-banners false
size=1280x720
if [[ $1 == uk || $1 == uk-* ]]; then
    export LANG=uk_UA.UTF-8 LANGUAGE=uk
    locale charmap | grep -F UTF-8
fi
appearance=${1#uk-}
case $appearance in
    light) gsettings set org.gnome.desktop.interface color-scheme prefer-light
           gsettings set org.gnome.desktop.interface text-scaling-factor 1.4 ;;
    contrast) export ADW_DEBUG_HIGH_CONTRAST=1
              gsettings set org.gnome.desktop.a11y.interface high-contrast true
              gsettings set org.gnome.desktop.interface text-scaling-factor 1.25; size=1024x700 ;;

    dark) gsettings set org.gnome.desktop.interface color-scheme prefer-dark ;;
esac
gnome-shell --wayland --no-x11 --headless --virtual-monitor "$size" &
shell=$!
trap 'kill "$shell" || :; wait "$shell" || :' EXIT
probe() {
    local i
    rm -f done
    echo "$*" >message; mv message request
    for i in {1..100}; do
        if test -f done; then return; fi
        kill -0 "$shell"; sleep .1
    done
    echo "Probe timeout: $*" >&2; exit 1
}
start() {
    /daemon --simulate reference --paused --interval 1h &
    daemon=$!
    probe "$1" 1
    /cli status
}
probe hide
schema=org.gnome.shell.extensions.deye-monitor
settings=(gsettings --schemadir /extension/schemas)
# Shell alone owns the Wayland socket in this empty private runtime directory.
sockets=("$XDG_RUNTIME_DIR"/wayland-[0-9]*)
for socket in "${sockets[@]}"; do
    if test -S "$socket"; then export WAYLAND_DISPLAY=${socket##*/}; break; fi
done
: "${WAYLAND_DISPLAY:?Missing isolated Shell Wayland socket}"
for phase in edit reset; do
    GDK_BACKEND=wayland timeout -k 1 15 gjs -m /preferences.js "$uuid" "$phase" "$appearance"
done
gsettings set org.gnome.desktop.notifications show-banners true
"${settings[@]}" set "$schema" notifications true
"${settings[@]}" set "$schema" notify-simulation true
probe open
probe absent
probe key:Escape
start startup
/cli sim step
/cli status --verbose
probe focus
probe key:space
probe connected 2
"${settings[@]}" set "$schema" show-solar-generation true
probe solar-only 2
"${settings[@]}" set "$schema" show-grid-export true
probe both-flows 2
"${settings[@]}" reset "$schema" show-solar-generation
probe export-only 2
"${settings[@]}" reset "$schema" show-grid-export
probe key:End
probe bottom 2
probe key:Home
probe top 2
probe key:Escape
probe closed 2
probe open
for i in {3..15}; do
    case $i in
        4|6|8) probe key:Escape; probe closed-before-banner "$((i-1))" ;;
    esac
    /cli sim step; /cli status
    case $i in
        4|6|8) probe "banner$i" "$i"; probe open ;;
    esac
    probe "frame$i" "$i"
done
/cli sim select partial
for i in {1..4}; do /cli sim step; done
/cli status; probe partial 20
seq=20
for scenario in charging discharging low-battery phase-loss; do
    /cli sim select "$scenario"
    /cli sim step; /cli sim step
    seq=$((seq+3))
    /cli status --verbose
    probe "$scenario" "$seq"
done
# Only the disposable keyfile backend. Re-render the same paused publication.
"${settings[@]}" set "$schema" low-battery-threshold 65
probe threshold 32
"${settings[@]}" set "$schema" show-battery false
probe hidden 32
"${settings[@]}" reset "$schema" show-battery
"${settings[@]}" reset "$schema" low-battery-threshold
probe restored 32
probe fixture:relay-open; probe relay-open
probe fixture:grid-unknown; probe grid-unknown
kill "$daemon"; wait "$daemon"; probe gone
start restarted
for i in 1 2 3; do
    name=$(cat connection)
    gnome-extensions disable "$uuid"
    probe "off$i"
    gdbus call --session --dest org.freedesktop.DBus --object-path /org/freedesktop/DBus \
        --method org.freedesktop.DBus.NameHasOwner "$name" | grep -F '(false,)'
    /cli sim step; /cli status
    gnome-extensions enable "$uuid"
    probe "on$i" "$((i+1))"
done
probe open; probe final 4
# The retained outage on reload must be silent. Submit the next confirmation
# under Do Not Disturb: Shell should retain it without showing a banner.
probe key:Escape; probe closed-before-banner 4
gsettings set org.gnome.desktop.notifications show-banners false
/cli sim step; probe before-dnd 5
/cli sim step; probe dnd 6
gnome-extensions disable "$uuid"
probe off-dnd
kill "$daemon"; wait "$daemon"
SESSION
ISOLATED
if grep -E 'notification delivery failed|Deye truncated panel label|JS ERROR|deye-monitor@.*\.js:|probe@test/extension.js:|Clutter-CRITICAL|St-CRITICAL|Gtk-CRITICAL|Adwaita-CRITICAL|GLib-GIO-CRITICAL' "$out/shell.log"; then
    exit 1
fi
echo 'Shell exercise passed. Inspect the PNGs and log before accepting visual behavior.'
