//go:build integration

package client_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"sdyachok.dev/deye-monitor/internal/cli"
	"sdyachok.dev/deye-monitor/internal/client"
	"sdyachok.dev/deye-monitor/internal/protocol"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

// Each getter blocks independently, even after losing the name. Tests decide
// exactly when a reply may race a signal or the next service instance.
type monitor struct {
	ctx   context.Context
	calls chan chan protocol.Snapshot
}

func (m *monitor) GetSnapshot() (protocol.Snapshot, *dbus.Error) {
	reply := make(chan protocol.Snapshot, 1)
	select {
	case m.calls <- reply:
	case <-m.ctx.Done():
		return protocol.Snapshot{}, dbus.MakeFailedError(m.ctx.Err())
	}
	select {
	case s := <-reply:
		return s, nil
	case <-m.ctx.Done():
		return protocol.Snapshot{}, dbus.MakeFailedError(m.ctx.Err())
	}
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func receive[T any](t *testing.T, ctx context.Context, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-ctx.Done():
		t.Fatal("waiting for private bus event: ", ctx.Err())
		panic("unreachable")
	}
}

func serve(t *testing.T, b *testbus.Bus) (*dbus.Conn, *monitor) {
	t.Helper()
	conn, err := dbus.Connect(b.Address, dbus.WithContext(b.Ctx))
	check(t, err)
	t.Cleanup(func() { conn.Close() })
	m := &monitor{conn.Context(), make(chan chan protocol.Snapshot, 8)}
	check(t, conn.Export(m, protocol.Path, protocol.Monitor))
	result, err := conn.RequestName(protocol.Name, dbus.NameFlagDoNotQueue)
	check(t, err)
	if result != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(result)
	}
	return conn, m
}

func watch(t *testing.T, b *testbus.Bus) (<-chan client.Event, func()) {
	ctx, cancel := context.WithCancel(b.Ctx)
	t.Cleanup(cancel)
	events := make(chan client.Event, 16)
	done := make(chan error, 1)
	go func() {
		done <- client.Watch(ctx, func(e client.Event) error {
			select {
			case events <- e:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	return events, func() {
		cancel()
		if err := receive(t, b.Ctx, done); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestSignalBeforeReply(t *testing.T) {
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	conn, m := serve(t, b)
	events, stop := watch(t, b)
	pending := receive(t, b.Ctx, m.calls)
	emit := func(seq string) {
		check(t, conn.Emit(protocol.Path, protocol.Monitor+"."+protocol.Updated, protocol.Snapshot{Sequence: seq, From: "connected", To: "grid unavailable"}))
	}
	emit("10")
	first := receive(t, b.Ctx, events)
	if first.Snapshot.Sequence != "10" || !first.Baseline || first.Live {
		t.Fatal(first)
	}
	pending <- protocol.Snapshot{Sequence: "9"}
	emit("10")
	emit("8")
	emit("11")
	emit("11")
	emit("12")
	for _, seq := range []string{"11", "12"} {
		if e := receive(t, b.Ctx, events); e.Snapshot.Sequence != seq || e.Baseline || !e.Live {
			t.Fatal(e)
		}
	}
	stop()
}

func TestReplacementDuringGetter(t *testing.T) {
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	old, m := serve(t, b)
	events, stop := watch(t, b)
	pending := receive(t, b.Ctx, m.calls)
	_, err := old.ReleaseName(protocol.Name)
	check(t, err)
	_, fresh := serve(t, b)
	if e := receive(t, b.Ctx, events); e.Type != "service_unavailable" {
		t.Fatal(e)
	}
	current := receive(t, b.Ctx, fresh.calls)
	pending <- protocol.Snapshot{Sequence: "999"}
	check(t, old.Emit(protocol.Path, protocol.Monitor+"."+protocol.Updated, protocol.Snapshot{Sequence: "1000"}))
	current <- protocol.Snapshot{Sequence: "1", From: "connected", To: "grid unavailable"}
	if e := receive(t, b.Ctx, events); !e.Baseline || e.Live || e.Snapshot.Sequence != "1" {
		t.Fatal(e)
	}
	stop()
}

func TestUnsupportedAndDeadline(t *testing.T) {
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	_, m := serve(t, b)
	var out, stderr bytes.Buffer
	if code := cli.Run(b.Ctx, []string{"sim", "play"}, &out, &stderr); code != 4 || out.Len() != 0 || stderr.String() != "deye-monitor: "+client.ErrUnsupported.Error()+"\n" {
		t.Fatal(code, out.String(), stderr.String())
	}
	c, err := client.Open(b.Ctx)
	check(t, err)
	defer c.Close()
	ctx, cancel := context.WithTimeout(b.Ctx, 100*time.Millisecond)
	defer cancel()
	if _, err = c.Snapshot(ctx); err != client.ErrTimeout {
		t.Fatal(err)
	}
	receive(t, b.Ctx, m.calls) <- protocol.Snapshot{Sequence: "1"}
	for _, malformed := range []bool{false, true} {
		ctx, cancel := context.WithCancel(b.Ctx)
		done := make(chan error, 1)
		go func() { _, err := c.Snapshot(ctx); done <- err }()
		pending := receive(t, b.Ctx, m.calls)
		if malformed {
			pending <- protocol.Snapshot{Sequence: "1.0"}
		} else {
			cancel()
		}
		err = receive(t, b.Ctx, done)
		cancel()
		if malformed && err != client.ErrProtocol || !malformed && err != context.Canceled {
			t.Fatal(err)
		}
	}
}

func TestBusReplacement(t *testing.T) {
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	_, m := serve(t, b)
	events, stop := watch(t, b)
	receive(t, b.Ctx, m.calls) <- protocol.Snapshot{Sequence: "99"}
	if e := receive(t, b.Ctx, events); e.Snapshot.Sequence != "99" {
		t.Fatal(e)
	}
	check(t, b.Process.Kill())
	if e := receive(t, b.Ctx, events); e.Type != "bus_unavailable" {
		t.Fatal(e)
	}
	replacement := testbus.New(t)
	_, other := serve(t, replacement)
	check(t, os.Setenv("DBUS_SESSION_BUS_ADDRESS", replacement.Address))
	receive(t, b.Ctx, other.calls) <- protocol.Snapshot{Sequence: "1"}
	if e := receive(t, b.Ctx, events); !e.Baseline || e.Snapshot.Sequence != "1" {
		t.Fatal(e)
	}
	stop()
}

func TestCancellationReleasesConnection(t *testing.T) {
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	conn, m := serve(t, b)
	const bus = "org.freedesktop.DBus"
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	check(t, conn.AddMatchSignalContext(b.Ctx, dbus.WithMatchSender(bus), dbus.WithMatchInterface(bus), dbus.WithMatchMember("NameOwnerChanged")))
	next := func() (string, string, string) {
		for {
			s := receive(t, b.Ctx, signals)
			if s == nil {
				t.Fatal("bus closed")
			}
			if s.Name != bus+".NameOwnerChanged" {
				continue
			}
			var name, old, current string
			check(t, dbus.Store(s.Body, &name, &old, &current))
			return name, old, current
		}
	}
	for range 3 {
		_, stop := watch(t, b)
		pending := receive(t, b.Ctx, m.calls)
		name, from, to := next()
		if name == "" || from != "" || to != name {
			t.Fatal(name, from, to)
		}
		stop()
		if lost, old, current := next(); lost != name || old != name || current != "" {
			t.Fatal(lost, old, current)
		}
		pending <- protocol.Snapshot{Sequence: "1"}
	}
}
