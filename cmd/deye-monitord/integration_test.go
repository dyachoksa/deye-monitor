//go:build integration

package main

import (
	"bufio"
	"context"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/session"
	"sdyachok.dev/deye-monitor/internal/simulator"
)

func TestDaemonHelper(t *testing.T) {
	if len(os.Args) > 3 && os.Args[2] == "--" && os.Getenv("DEYE_TEST_CHILD") == "1" {
		os.Exit(run(os.Args[3:]))
	}
}

type privateBus struct {
	t                *testing.T
	ctx              context.Context
	address, runtime string
	process          *os.Process
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newBus(t *testing.T) *privateBus {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	b := &privateBus{t: t, ctx: ctx, runtime: "XDG_RUNTIME_DIR=" + dir}
	cmd := exec.CommandContext(ctx, "dbus-daemon", "--session", "--address=unix:path="+dir+"/bus", "--nofork", "--print-address=1")
	cmd.Env = append(os.Environ(), b.runtime)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	check(t, err)
	check(t, cmd.Start())
	b.process = cmd.Process
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	line, err := bufio.NewReader(out).ReadString('\n')
	check(t, err)
	b.address = strings.TrimSpace(line)
	if !strings.HasPrefix(b.address, "unix:") {
		t.Fatalf("unexpected private bus address %q", b.address)
	}
	return b
}

func (b *privateBus) start() *exec.Cmd {
	cmd := exec.CommandContext(b.ctx, os.Args[0], "-test.run=^TestDaemonHelper$", "--", "--simulate", "reference", "--paused", "--interval", "1h")
	cmd.Env = append(os.Environ(), b.runtime, "DBUS_SESSION_BUS_ADDRESS="+b.address, "DEYE_TEST_CHILD=1")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	check(b.t, cmd.Start())
	b.t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return cmd
}

type client struct {
	*privateBus
	conn    *dbus.Conn
	signals chan *dbus.Signal
	obj     dbus.BusObject
}

const ownerChanged = "org.freedesktop.DBus.NameOwnerChanged"
const updated = session.Monitor + ".SnapshotUpdated"
const getSnapshot = session.Monitor + ".GetSnapshot"

func (b *privateBus) client() *client {
	conn, err := dbus.Connect(b.address, dbus.WithContext(b.ctx))
	check(b.t, err)
	b.t.Cleanup(func() { _ = conn.Close() })
	c := &client{privateBus: b, conn: conn, signals: make(chan *dbus.Signal, 32)}
	conn.Signal(c.signals)
	check(b.t, conn.AddMatchSignalContext(b.ctx, dbus.WithMatchSender("org.freedesktop.DBus"), dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, session.Name)))
	return c
}

func (c *client) next(name string) *dbus.Signal {
	c.t.Helper()
	for {
		select {
		case s := <-c.signals:
			if s == nil {
				c.t.Fatal("bus closed waiting for ", name)
			}
			if s.Name == name {
				return s
			}
			if s.Name == updated || s.Name == ownerChanged {
				c.t.Fatalf("waiting for %s, got %+v", name, s)
			}
		case <-c.ctx.Done():
			c.t.Fatal("timeout waiting for ", name)
		}
	}
}

func (c *client) owner(old string) string {
	var name, from, to string
	check(c.t, dbus.Store(c.next(ownerChanged).Body, &name, &from, &to))
	if name != session.Name || from != old || (old == "") == (to == "") {
		c.t.Fatalf("unexpected owner change %s: %q -> %q", name, from, to)
	}
	return to
}

func (c *client) subscribe(owner string) {
	c.obj = c.conn.Object(owner, session.Path)
	check(c.t, c.conn.AddMatchSignalContext(c.ctx, dbus.WithMatchSender(owner), dbus.WithMatchObjectPath(session.Path), dbus.WithMatchInterface(session.Monitor), dbus.WithMatchMember("SnapshotUpdated")))
}

func (c *client) sim(method string, args ...any) *dbus.Call {
	return c.obj.CallWithContext(c.ctx, session.Simulation+"."+method, 0, args...)
}

func (c *client) control(method string, args ...any) {
	c.t.Helper()
	check(c.t, c.sim(method, args...).Store())
}

func (c *client) wantError(method, suffix string, args ...any) {
	c.t.Helper()
	err := c.sim(method, args...).Err
	var e dbus.Error
	if !errors.As(err, &e) || e.Name != "org.freedesktop.DBus.Error."+suffix {
		c.t.Fatalf("%s: want %s, got %#v", method, suffix, err)
	}
}

func (c *client) status(scenario, state string) {
	c.t.Helper()
	var s, p string
	check(c.t, c.sim("GetSimulationStatus").Store(&s, &p))
	if s != scenario || p != state {
		c.t.Fatalf("status %s/%s, want %s/%s", s, p, scenario, state)
	}
}

func (c *client) read() session.Snapshot {
	var s session.Snapshot
	check(c.t, c.obj.CallWithContext(c.ctx, getSnapshot, 0).Store(&s))
	return s
}

func (c *client) update(seq int) session.Snapshot {
	c.t.Helper()
	sig := c.next(updated)
	var s session.Snapshot
	check(c.t, dbus.Store(sig.Body, &s))
	if sig.Sender != c.obj.Destination() || sig.Path != session.Path || s.Sequence != strconv.Itoa(seq) {
		c.t.Fatalf("want update %d from %s, got %+v", seq, c.obj.Destination(), sig)
	}
	if got := c.read(); !reflect.DeepEqual(got, s) {
		c.t.Fatalf("read %+v differs from signal %+v", got, s)
	}
	return s
}

func empty(t *testing.T, s session.Snapshot, seq int, scenario string) {
	t.Helper()
	if s.Sequence != strconv.Itoa(seq) || s.PublishedMS <= 0 || s.Source != "SIM:"+scenario || s.AtMS != -1 || s.Health != "" || s.Grid != "unknown" || s.From != "" || s.To != "" || s.Relay.Quality != "unavailable" || s.Values["LoadW"].Quality != "unavailable" {
		t.Fatalf("expected empty baseline %d: %+v", seq, s)
	}
	for key, v := range s.Values {
		if v.Quality != "unavailable" {
			t.Fatalf("%s survived reset: %+v", key, v)
		}
	}
}

func TestReference(t *testing.T) {
	b := newBus(t)
	c := b.client()
	cmd := b.start()
	c.subscribe(c.owner(""))
	c.status("reference", "paused")
	empty(t, c.read(), 1, "reference")
	const connected, outage, returned = "connected", "grid unavailable", "voltage present, disconnected"
	changes := map[int][2]string{2: {connected, outage}, 4: {outage, returned}, 6: {returned, connected}}
	for i := range 14 {
		c.control("Step")
		s := c.update(i + 2)
		at := int64(i) * 5000
		observed := at
		grid, health, quality := connected, "online", "valid"
		volts := [3]float64{230, 231, 229}
		battery := 0.0
		switch i {
		case 1, 2:
			grid, volts, battery = outage, [3]float64{}, 1200
		case 3, 4:
			grid = returned
		case 8, 9, 10, 11:
			health, observed = "communication lost", 35000
			if i >= 10 {
				grid, quality = "unknown", "stale"
			}
		}
		if s.Source != "SIM:reference" || s.PublishedMS <= 0 || s.AtMS != at || s.Grid != grid || s.Health != health || [2]string{s.From, s.To} != changes[i] {
			t.Fatalf("frame %d: %+v", i, s)
		}
		if s.Relay != (session.Relay{Quality: quality, AtMS: observed, Value: i == 0 || i >= 5}) {
			t.Fatalf("frame %d relay: %+v", i, s.Relay)
		}
		for key, value := range map[string]float64{
			"LoadW": 1200, "GridImportW": 0, "GridExportW": 0, "SolarW": 1200 - battery,
			"GridV1": volts[0], "GridV2": volts[1], "GridV3": volts[2], "GridHz": 50,
			"BatteryPercent": 65, "BatteryV": 50, "BatteryA": battery / 50, "ChargeW": 0, "DischargeW": battery,
		} {
			want := session.Number{Quality: quality, AtMS: observed, Value: value}
			if key == "GridHz" && grid == outage {
				want.AtMS = 0
			}
			if got := s.Values[key]; got != want {
				t.Fatalf("frame %d %s: %+v, want %+v", i, key, got, want)
			}
		}
	}
	c.status("reference", "completed")
	last := c.read()
	c.wantError("Step", "Failed")
	if !reflect.DeepEqual(c.read(), last) {
		t.Fatal("EOF changed the snapshot")
	}
	c.control("Play")
	c.status("reference", "playing")
	empty(t, c.update(16), 16, "reference")
	check(t, cmd.Process.Signal(syscall.SIGTERM))
	check(t, cmd.Wait())
}

func (c *client) introspection() {
	var text string
	check(c.t, c.obj.CallWithContext(c.ctx, "org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&text))
	var node introspect.Node
	check(c.t, xml.Unmarshal([]byte(text), &node))
	sig := dbus.SignatureOf(session.Snapshot{}).String()
	want := map[string]string{getSnapshot: "out:" + sig, updated: sig}
	for name, args := range map[string]string{"ListScenarios": "out:as", "GetSimulationStatus": "out:sout:s", "SelectScenario": "in:s", "Play": "", "Pause": "", "Restart": "", "Step": ""} {
		want[session.Simulation+"."+name] = args
	}
	for _, iface := range node.Interfaces {
		for _, m := range iface.Methods {
			key := iface.Name + "." + m.Name
			var args string
			for _, a := range m.Args {
				args += a.Direction + ":" + a.Type
			}
			if args == want[key] {
				delete(want, key)
			}
		}
		for _, s := range iface.Signals {
			if iface.Name+"."+s.Name == updated && len(s.Args) == 1 && s.Args[0].Type == sig {
				delete(want, updated)
			}
		}
	}
	if len(want) > 0 {
		c.t.Fatalf("missing or incorrect introspection: %v\n%s", want, text)
	}
}

func TestLifecycle(t *testing.T) {
	b := newBus(t)
	a, other := b.client(), b.client()
	cmd := b.start()
	owner := a.owner("")
	if other.owner("") != owner {
		t.Fatal("clients disagree on owner")
	}
	a.subscribe(owner)
	initial := a.read()
	empty(t, initial, 1, "reference")
	a.introspection()
	var names []string
	check(t, a.sim("ListScenarios").Store(&names))
	slices.Sort(names)
	if !slices.Equal(names, simulator.Names()) {
		t.Fatal(names)
	}
	contender := b.start()
	if err := contender.Wait(); err == nil || contender.ProcessState.ExitCode() <= 0 {
		t.Fatalf("expected competing daemon to exit unsuccessfully: %v", err)
	}
	var current string
	check(t, a.conn.BusObject().CallWithContext(b.ctx, "org.freedesktop.DBus.GetNameOwner", 0, session.Name).Store(&current))
	if current != owner {
		t.Fatal("owner replaced")
	}

	// Subscribe before fetching. Either baseline is legal; a late reply must not roll back the update.
	other.subscribe(owner)
	pending := other.obj.GoWithContext(b.ctx, getSnapshot, 0, nil)
	a.control("Step")
	first := a.update(2)
	if !reflect.DeepEqual(other.update(2), first) {
		t.Fatal("clients disagree on first frame")
	}
	var reply session.Snapshot
	check(t, (<-pending.Done).Store(&reply))
	if !reflect.DeepEqual(reply, initial) && !reflect.DeepEqual(reply, first) {
		t.Fatalf("torn baseline: %+v", reply)
	}
	other.control("Play")
	a.status("reference", "playing")
	a.control("Pause")
	other.status("reference", "paused")
	a.wantError("SelectScenario", "InvalidArgs", "not-a-scenario")
	a.wantError("NoSuchMethod", "UnknownMethod")
	a.wantError("Step", "InvalidArgs", "extra")
	a.wantError("SelectScenario", "InvalidArgs")
	if !reflect.DeepEqual(other.read(), first) {
		t.Fatal("controls changed telemetry")
	}
	a.status("reference", "paused")
	other.control("Restart")
	check(t, other.conn.Close())
	empty(t, a.update(3), 3, "reference")
	a.status("reference", "paused")
	a.control("SelectScenario", "normal")
	empty(t, a.update(4), 4, "normal")
	a.status("normal", "paused")
	a.control("Step")
	if s := a.update(5); s.Source != "SIM:normal" || s.AtMS != 0 || s.Values["GridImportW"].Value != 800 {
		t.Fatalf("wrong scenario: %+v", s)
	}

	check(t, cmd.Process.Signal(syscall.SIGTERM))
	check(t, cmd.Wait())
	a.owner(owner)
	cmd = b.start()
	fresh := a.owner("")
	if fresh == owner {
		t.Fatal("restart reused owner")
	}
	a.subscribe(fresh)
	empty(t, a.read(), 1, "reference")
	a.control("Step")
	if s := a.update(2); s.AtMS != 0 || s.Grid != "connected" || s.From != "" || s.To != "" {
		t.Fatalf("bad restart baseline: %+v", s)
	}
	a.control("Play")
	check(t, cmd.Process.Signal(os.Interrupt))
	check(t, cmd.Wait())
	a.owner(fresh)
}

func TestAutomaticPlayback(t *testing.T) {
	b := newBus(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.address)
	c := b.client()
	service, err := daemon.NewSimulation("partial", time.Millisecond, true)
	check(t, err)
	ctx, cancel := context.WithCancel(b.ctx)
	result := make(chan error, 1)
	go func() { result <- session.Serve(ctx, service) }()
	defer cancel()
	c.subscribe(c.owner(""))
	c.control("Play")
	for i := range 5 {
		var s session.Snapshot
		check(t, dbus.Store(c.next(updated).Body, &s))
		if s.Sequence != strconv.Itoa(i+2) || s.AtMS != int64(i)*5000 {
			t.Fatal(s)
		}
		if i == 3 && (s.Values["BatteryPercent"].Quality != "stale" || s.Values["LoadW"].Quality != "valid") {
			t.Fatal(s)
		}
	}
	c.status("partial", "completed")
	cancel()
	select {
	case err := <-result:
		check(t, err)
	case <-b.ctx.Done():
		t.Fatal("shutdown timeout")
	}
}

func TestConcurrentStepsAndBusLoss(t *testing.T) {
	b := newBus(t)
	a, other := b.client(), b.client()
	cmd := b.start()
	a.subscribe(a.owner(""))
	other.subscribe(other.owner(""))
	var calls []*dbus.Call
	for range 5 {
		for _, c := range []*client{a, other} {
			calls = append(calls, c.obj.GoWithContext(b.ctx, session.Simulation+".Step", 0, nil))
		}
	}
	for _, call := range calls {
		check(t, (<-call.Done).Err)
	}
	for i := range calls {
		var s session.Snapshot
		check(t, dbus.Store(a.next(updated).Body, &s))
		if s.Sequence != strconv.Itoa(i+2) || s.AtMS != int64(i)*5000 {
			t.Fatal(s)
		}
	}
	if other.read().Sequence != "11" {
		t.Fatal("lost a step")
	}
	check(t, b.process.Kill())
	if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("expected failure on bus loss: %v", err)
	}
}
