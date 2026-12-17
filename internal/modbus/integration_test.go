//go:build integration

package modbus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/protocol"
	"sdyachok.dev/deye-monitor/internal/session"
	"sdyachok.dev/deye-monitor/internal/telemetry"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

type cliReading struct {
	Value    any
	Quality  string
	Observed *int64 `json:"observed_ms"`
}

type cliRecord struct {
	Schema                                      int
	Type, Owner, Sequence, Source, Health, Grid string
	Baseline                                    bool
	Transition                                  json.RawMessage
	Published                                   int64  `json:"published_ms"`
	Evaluated                                   *int64 `json:"evaluated_ms"`
	Measurements                                map[string]cliReading
}

func integrationOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func busCommand(b *testbus.Bus, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(b.Ctx, name, args...)
	cmd.Env = []string{b.Runtime, "DBUS_SESSION_BUS_ADDRESS=" + b.Address, "GSETTINGS_BACKEND=memory", "GIO_USE_VFS=local"}
	cmd.Stderr = os.Stderr
	cmd.WaitDelay = time.Second
	return cmd
}

func jsonStream(t *testing.T, cmd *exec.Cmd) *json.Decoder {
	out, err := cmd.StdoutPipe()
	integrationOK(t, err)
	integrationOK(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return json.NewDecoder(out)
}

type countedSource struct {
	*source
	reads atomic.Int32
}

func (s *countedSource) Read(ctx context.Context) (telemetry.Measurements, error) {
	s.reads.Add(1)
	return s.source.Read(ctx)
}

func serveLogger(t *testing.T, b *testbus.Bus, src *countedSource) func() {
	policy := telemetry.DefaultPolicy()
	// Expire the previous sample on the first failed scheduled poll.
	policy.FreshFor = telemetry.PollInterval / 2
	svc, err := daemon.NewPolling(src, policy)
	integrationOK(t, err)
	return servePolling(t, b, svc)
}

func servePolling(t *testing.T, b *testbus.Bus, svc *daemon.Service) func() {
	ctx, cancel := context.WithCancel(b.Ctx)
	done := make(chan error, 1)
	go func() { done <- session.Serve(ctx, svc) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("Serve did not stop")
		}
	})
	t.Cleanup(stop)
	return stop
}

func expectRequest(t *testing.T, conn net.Conn, request string) {
	t.Helper()
	want := raw(request)
	got := make([]byte, len(want))
	_, err := io.ReadFull(conn, got)
	integrationOK(t, err)
	if !bytes.Equal(got, want) {
		t.Fatalf("request %x, want %x", got, want)
	}
}

func TestPollingCLI(t *testing.T) { testPollingClients(t, nil) }

type consumerFactory func(*testing.T, *testbus.Bus) (func(cliRecord, string), func())

func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "deye-monitor")
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/deye-monitor")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v: %s", err, out)
	}
	return bin
}

func testPollingClients(t *testing.T, extension consumerFactory) {
	bin := buildCLI(t)
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	bus, err := dbus.Connect(b.Address, dbus.WithContext(b.Ctx))
	integrationOK(t, err)
	t.Cleanup(func() { bus.Close() })
	logger, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	integrationOK(t, err)
	t.Cleanup(func() { logger.Close() })
	accept := func() net.Conn {
		t.Helper()
		integrationOK(t, logger.SetDeadline(time.Now().Add(8*time.Second)))
		c, err := logger.Accept()
		integrationOK(t, err)
		t.Cleanup(func() { c.Close() })
		integrationOK(t, c.SetDeadline(time.Now().Add(5*time.Second)))
		expectRequest(t, c, requestA)
		return c
	}

	compare, finish := func(cliRecord, string) {}, func() {}
	if extension != nil {
		compare, finish = extension(t, b)
	}
	watch := busCommand(b, bin, "watch", "--json")
	stream := jsonStream(t, watch)
	absent := func() {
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		if r.Type != "service_unavailable" || r.Owner != "" || r.Measurements != nil || r.Transition != nil {
			t.Fatalf("service loss: %+v", r)
		}
		compare(r, "")
	}
	absent()
	var previous string
	for pass := range 2 {
		src := &countedSource{source: fixtureSource(logger.Addr().String())}
		started := time.Now().UnixMilli()
		stop := serveLogger(t, b, src)
		// Hold the first reply until every subscriber has the new owner's baseline.
		conn := accept()
		var owner, xml string
		integrationOK(t, bus.BusObject().CallWithContext(b.Ctx, "org.freedesktop.DBus.GetNameOwner", 0, protocol.Name).Store(&owner))
		if !strings.HasPrefix(owner, ":") || owner == previous {
			t.Fatalf("bad replacement owner %q", owner)
		}
		previous = owner
		other := &countedSource{source: fixtureSource(logger.Addr().String())}
		contender, err := daemon.NewPolling(other, telemetry.DefaultPolicy())
		integrationOK(t, err)
		if err := session.Serve(b.Ctx, contender); !errors.Is(err, session.ErrOwned) || other.reads.Load() != 0 {
			t.Fatalf("contender: %v, reads %d", err, other.reads.Load())
		}
		obj := bus.Object(owner, protocol.Path)
		integrationOK(t, obj.CallWithContext(b.Ctx, "org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml))
		if !strings.Contains(xml, protocol.Monitor) || strings.Contains(xml, protocol.Simulation) {
			t.Fatal(xml)
		}
		if err := obj.CallWithContext(b.Ctx, protocol.Simulation+".GetSimulationStatus", 0).Err; err == nil {
			t.Fatal("Simulation1 callable")
		}

		check := func(seq, health, grid string) cliRecord {
			t.Helper()
			var live, status cliRecord
			integrationOK(t, stream.Decode(&live))
			if live.Schema != 1 ||
				live.Type != "snapshot" ||
				live.Owner != owner ||
				live.Sequence != seq ||
				live.Source != "MODBUS-TCP" ||
				live.Baseline != (seq == "1") ||
				string(live.Transition) != "null" ||
				live.Health != health ||
				live.Grid != grid ||
				live.Published < started ||
				live.Published > time.Now().UnixMilli() {
				t.Fatalf("unexpected watch record: %+v", live)
			}
			out, err := busCommand(b, bin, "status", "--json").Output()
			integrationOK(t, err)
			integrationOK(t, json.Unmarshal(out, &status))
			live.Baseline = true
			if !reflect.DeepEqual(status, live) {
				t.Fatalf("status %s differs from watch %+v", out, live)
			}
			compare(status, "")
			return status
		}
		initial := check("1", "", "unknown")
		if initial.Evaluated != nil || initial.Measurements["LoadW"].Quality != "unavailable" {
			t.Fatalf("dirty baseline: %+v", initial)
		}
		replied := time.Now().UnixMilli()
		_, err = conn.Write(raw(replyA))
		integrationOK(t, err)
		expectRequest(t, conn, requestB)
		_, err = conn.Write(raw(replyB))
		integrationOK(t, err)
		if n, err := conn.Read(make([]byte, 1)); n != 0 || err != io.EOF {
			t.Fatalf("expected logger EOF: %d, %v", n, err)
		}
		ok := check("2", "online", "connected")
		if ok.Evaluated == nil || *ok.Evaluated > ok.Published || ok.Measurements["LoadW"].Value != float64(1200) || ok.Measurements["RelayClosed"].Value != true {
			t.Fatalf("bad fixture: %+v", ok)
		}
		for name, m := range ok.Measurements {
			if m.Quality != "valid" || m.Observed == nil || *m.Observed < replied || *m.Observed > *ok.Evaluated {
				t.Fatalf("%s: %+v", name, m)
			}
		}
		text, err := busCommand(b, bin, "status").Output()
		integrationOK(t, err)
		if bytes.Contains(text, []byte("SIM")) {
			t.Fatalf("simulation marker: %s", text)
		}
		diagnostic, err := busCommand(b, bin, "diagnostics", "--json").Output()
		integrationOK(t, err)
		var info struct {
			Owner, Sequence string
			Simulation      json.RawMessage
		}
		integrationOK(t, json.Unmarshal(diagnostic, &info))
		if info.Owner != owner || info.Sequence != ok.Sequence || string(info.Simulation) != "null" {
			t.Fatalf("unexpected simulation controls: %s", diagnostic)
		}
		if src.reads.Load() != 1 {
			t.Fatal("clients triggered extra polls")
		}
		if pass == 0 {
			integrationOK(t, accept().Close())
			lost := check("3", "communication lost", "unknown")
			if lost.Evaluated == nil || *lost.Evaluated <= *ok.Evaluated || *lost.Evaluated > lost.Published {
				t.Fatalf("bad loss time: %+v", lost)
			}
			for name, m := range ok.Measurements {
				m.Quality = "stale"
				if !reflect.DeepEqual(lost.Measurements[name], m) {
					t.Fatalf("%s refreshed or discarded on loss: %+v", name, lost.Measurements[name])
				}
			}
		}
		stop()
		absent()
		if n := src.reads.Load(); n != int32(2-pass) {
			t.Fatalf("unexpected poll count: %d", n)
		}
	}
	integrationOK(t, watch.Process.Signal(os.Interrupt))
	integrationOK(t, watch.Wait())
	finish()
}
