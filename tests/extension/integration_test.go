//go:build integration && extension

package extension_test

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"sdyachok.dev/deye-monitor/internal/protocol"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestExtension(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", dir, "../../cmd/deye-monitor", "../../cmd/deye-monitord")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	t.Run("playback", func(t *testing.T) { newHarness(t, dir).playback() })
	t.Run("replacement", func(t *testing.T) { newHarness(t, dir).replacement() })
}

type harness struct {
	*testing.T
	bus         *testbus.Bus
	dir, socket string
	env         []string
	consumer    *exec.Cmd
	input       io.WriteCloser
	views       *bufio.Reader
}

func newHarness(t *testing.T, dir string, env ...string) *harness {
	b := testbus.New(t)
	// A stable path without a bus GUID lets the same GJS process reconnect.
	socket := filepath.Join(strings.TrimPrefix(b.Runtime, "XDG_RUNTIME_DIR="), "session")
	must(t, os.Symlink("bus", socket))
	h := &harness{T: t, bus: b, dir: dir, socket: socket, env: env}
	address := "unix:path=" + socket
	cmd := exec.CommandContext(b.Ctx, "gjs", "-m", "consumer.js", address)
	cmd.Env = append(env, b.Runtime, "DBUS_SESSION_BUS_ADDRESS="+address, "GSETTINGS_BACKEND=memory", "GIO_USE_VFS=local")
	h.consumer = cmd
	input, err := cmd.StdinPipe()
	must(t, err)
	h.input = input
	h.views = h.stream(cmd)
	h.event("absent")
	return h
}

func (h *harness) command(name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(h.bus.Ctx, filepath.Join(h.dir, name), args...)
	cmd.Env = append(h.env, h.bus.Runtime, "DBUS_SESSION_BUS_ADDRESS="+h.bus.Address)
	cmd.Stderr = os.Stderr
	return cmd
}

func (h *harness) start(cmd *exec.Cmd) {
	cmd.Stderr = os.Stderr
	must(h.T, cmd.Start())
	h.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
}

func (h *harness) daemon() *exec.Cmd {
	cmd := h.command("deye-monitord", "--simulate", "reference", "--paused", "--interval", "1h")
	h.start(cmd)
	return cmd
}

func (h *harness) stream(cmd *exec.Cmd) *bufio.Reader {
	pipe, err := cmd.StdoutPipe()
	must(h.T, err)
	h.start(cmd)
	return bufio.NewReader(pipe)
}

func (h *harness) line(reader *bufio.Reader) []byte {
	h.Helper()
	data, err := reader.ReadBytes('\n')
	must(h.T, err)
	return data
}

func (h *harness) event(want string, interim ...string) object {
	h.Helper()
	for {
		view := decode[object](h.T, h.line(h.views))
		state, _ := view["state"].(string)
		if state != "snapshot" {
			if view["sim"] == true || view["load"] != nil {
				h.Fatalf("retained telemetry: %v", view)
			}
			h.alert(view, "")
		}
		if state == want {
			return view
		}
		if state != "connecting" && !slices.Contains(interim, state) {
			h.Fatalf("expected %s, got %v", want, view)
		}
	}
}

func (h *harness) cli(args ...string) []byte {
	h.Helper()
	out, err := h.command("deye-monitor", args...).Output()
	if err != nil {
		h.Fatalf("%v: %v", args, err)
	}
	return out
}

func (h *harness) state(name string, allowed ...string) string {
	h.Helper()
	s := decode[struct{ Scenario, State string }](h.T, h.cli("sim", "status", "--json"))
	for _, state := range allowed {
		if s.Scenario == name && s.State == state {
			return state
		}
	}
	h.Fatalf("expected %s %v, got %+v", name, allowed, s)
	return ""
}

func (h *harness) alert(view object, want string) {
	h.Helper()
	alerts, ok := view["alerts"].([]any)
	if !ok || (want == "" && len(alerts) != 0) || (want != "" && len(alerts) != 1) {
		h.Fatalf("%s #%v: alerts %v, want %q", view["state"], view["sequence"], view["alerts"], want)
	}
	if want == "" {
		return
	}
	alert, _ := alerts[0].(object)
	title, _ := alert["title"].(string)
	body, _ := alert["body"].(string)
	if alert["category"] != want || title == "" || body == "" || !strings.Contains(title+" "+body, "SIM") {
		h.Fatalf("%s #%v: got %v, want SIM %s", view["owner"], view["sequence"], alert, want)
	}
}

func (h *harness) check(owner, scenario string, seq int, reset bool, want string) snapshot {
	h.Helper()
	view := h.event("snapshot")
	s := decode[snapshot](h.T, h.cli("status", "--json"))
	s.compare(h.T, view, owner, scenario, seq)
	h.alert(view, want)
	if reset {
		if s.Evaluated != nil || s.Grid != "unknown" || s.Health != "" || s.Transition != nil {
			h.Fatalf("not reset: %+v", s)
		}
		for name, r := range s.Measurements {
			if r.Value != nil || r.Observed != nil || r.Quality != "unavailable" {
				h.Fatalf("%s survived reset: %+v", name, r)
			}
		}
	} else if s.Evaluated == nil {
		h.Fatalf("missing frame: %+v", s)
	}
	return s
}

func (h *harness) playback() {
	h.daemon()
	const ref = "reference"
	owner := h.check("", ref, 1, true, "").Owner
	h.state(ref, "paused")
	watch := h.command("deye-monitor", "watch", "--json", "--count", "15")
	records := h.stream(watch)
	baseline := decode[snapshot](h.T, h.line(records))
	if !baseline.Baseline || baseline.Owner != owner || baseline.Sequence != "1" {
		h.Fatalf("bad watch baseline: %+v", baseline)
	}
	alerts := map[int]string{
		4: "outage", 6: "voltage", 8: "reconnected",
		19: "outage", 21: "voltage", 23: "reconnected",
	}
	seq := 1
	for pass := range 2 {
		if pass == 1 {
			h.cli("sim", "play")
			seq++
			h.check(owner, ref, seq, true, "")
			h.state(ref, "playing")
			h.cli("sim", "pause")
			h.state(ref, "paused")
		}
		for frame := 1; frame <= 14; frame++ {
			h.cli("sim", "step")
			seq++
			s := h.check(owner, ref, seq, false, alerts[seq])
			s.reference(h.T, frame)
			if pass == 0 {
				live := decode[snapshot](h.T, h.line(records))
				s.Baseline = false
				if s.Transition != nil {
					s.Transition.Live = true
				}
				if !reflect.DeepEqual(live, s) {
					h.Fatalf("watch mismatch #%d: %+v transition=%+v", seq, live, live.Transition)
				}
			}
		}
		h.state(ref, "completed")
		if pass == 0 {
			must(h.T, watch.Wait())
		}
	}
	h.cli("sim", "restart")
	seq++
	h.check(owner, ref, seq, true, "")
	h.state(ref, "paused")
	list := decode[struct{ Scenarios []string }](h.T, h.cli("sim", "list", "--json"))
	if len(list.Scenarios) < 15 {
		h.Fatalf("missing scenarios: %v", list.Scenarios)
	}
	// Frame numbers are relative to each scenario's empty reset.
	transitions := map[string]map[int]string{
		"outage":         {3: "outage"},
		"voltage-return": {3: "voltage"},
		"phase-loss":     {3: "voltage"},
		"reconnection":   {3: "outage", 5: "voltage", 7: "reconnected"},
		"reference":      {3: "outage", 5: "voltage", 7: "reconnected"},
	}
	for _, name := range list.Scenarios {
		h.cli("sim", "select", name)
		seq++
		h.check(owner, name, seq, true, "")
		h.state(name, "paused")
		for frame := 1; ; frame++ {
			h.cli("sim", "step")
			seq++
			h.check(owner, name, seq, false, transitions[name][frame])
			if h.state(name, "paused", "completed") == "completed" {
				break
			}
		}
	}
	h.control("stop")
}

func (h *harness) control(command string) {
	_, err := io.WriteString(h.input, command+"\n")
	must(h.T, err)
	if command == "stop" {
		h.event("stopped")
	}
}

// Hold a real method call across loss of the well-known name, keeping the old
// sender connected so its late reply and signal can still reach stale clients.
type delayed struct {
	ctx             context.Context
	called, release chan struct{}
	data            protocol.Snapshot
}

func (d *delayed) GetSnapshot() (protocol.Snapshot, *dbus.Error) {
	select {
	case d.called <- struct{}{}:
	default:
	}
	select {
	case <-d.release:
		return d.data, nil
	case <-d.ctx.Done():
		return protocol.Snapshot{}, dbus.MakeFailedError(d.ctx.Err())
	}
}

func (h *harness) replacement() {
	const ref = "reference"
	first := h.daemon()
	view := h.check("", ref, 1, true, "")
	owner := view.Owner
	// Keep an independent CLI subscription alive through repeated disable/enable.
	watch := h.command("deye-monitor", "watch", "--json", "--count", "8")
	records := h.stream(watch)
	for seq := 1; seq <= 8; seq++ {
		// Reload onto retained confirmations #4 and #6, then receive #8 live.
		reload := seq <= 6 && seq%2 == 0
		if seq > 1 {
			if reload {
				h.control("stop")
			}
			h.cli("sim", "step")
		}
		s := decode[snapshot](h.T, h.line(records))
		if reload {
			h.control("start")
		}
		if seq > 1 {
			want := ""
			if seq == 8 {
				want = "reconnected"
			}
			view = h.check(owner, ref, seq, false, want)
		}
		if s.Owner != owner || s.Sequence != view.Sequence || s.Published != view.Published {
			h.Fatalf("CLI watch interrupted: %+v", s)
		}
	}
	must(h.T, watch.Wait())
	b := h.bus
	old, err := dbus.Connect(b.Address, dbus.WithContext(b.Ctx))
	must(h.T, err)
	defer old.Close()
	d := &delayed{ctx: old.Context(), called: make(chan struct{}, 1), release: make(chan struct{})}
	must(h.T, old.Object(protocol.Name, protocol.Path).CallWithContext(b.Ctx, protocol.Monitor+".GetSnapshot", 0).Store(&d.data))
	must(h.T, first.Process.Signal(syscall.SIGTERM))
	must(h.T, first.Wait())
	h.event("absent")
	must(h.T, old.Export(d, protocol.Path, protocol.Monitor))
	result, err := old.RequestName(protocol.Name, dbus.NameFlagDoNotQueue)
	must(h.T, err)
	if result != dbus.RequestNameReplyPrimaryOwner {
		h.Fatal(result)
	}
	select {
	case <-d.called:
	case <-b.Ctx.Done():
		h.Fatal(b.Ctx.Err())
	}
	_, err = old.ReleaseName(protocol.Name)
	must(h.T, err)
	h.event("absent")
	h.daemon()
	fresh := h.check("", ref, 1, true, "").Owner
	if fresh == owner {
		h.Fatal("daemon reused owner")
	}
	h.cli("sim", "step")
	h.check(fresh, ref, 2, false, "")
	close(d.release)
	must(h.T, old.Emit(protocol.Path, protocol.Monitor+"."+protocol.Updated, d.data))
	h.confirmOutage(fresh)
	must(h.T, b.Process.Kill())
	h.event("bus", "absent", "retry")
	h.bus = testbus.New(h.T)
	target := filepath.Join(strings.TrimPrefix(h.bus.Runtime, "XDG_RUNTIME_DIR="), "bus")
	must(h.T, os.Remove(h.socket))
	must(h.T, os.Symlink(target, h.socket))
	h.event("absent", "bus", "retry")
	h.daemon()
	owner = h.check("", ref, 1, true, "").Owner
	h.cli("sim", "step")
	h.check(owner, ref, 2, false, "")
	h.confirmOutage(owner)
	h.control("stop")
}

func (h *harness) confirmOutage(owner string) {
	h.cli("sim", "step")
	h.check(owner, "reference", 3, false, "")
	h.cli("sim", "step")
	h.check(owner, "reference", 4, false, "outage")
}
