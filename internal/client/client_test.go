package client

import (
	"context"
	"errors"
	"math"
	"net"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/godbus/dbus/v5"

	"sdyachok.dev/deye-monitor/internal/protocol"
)

func TestOrder(t *testing.T) {
	for _, bad := range []string{"", "0", "01", "-1", "+1", "1.0", " 9", "1e3", "18446744073709551616"} {
		if _, err := sequence(bad); err != ErrProtocol {
			t.Errorf("accepted %q", bad)
		}
	}
	if n, err := sequence("18446744073709551615"); n != math.MaxUint64 || err != nil {
		t.Fatal(n, err)
	}
	var got []string
	s := stream{owner: ":1.1", emit: func(e Event) error {
		state := "update"
		if e.Baseline {
			state = "baseline"
		}
		if e.Live {
			state = "confirmed"
		}
		got = append(got, e.Owner+"/"+e.Snapshot.Sequence+"/"+state)
		return nil
	}}
	for _, tc := range []struct {
		n      string
		signal bool
	}{{"10", true}, {"9", false}, {"10", false}, {"11", true}, {"11", true}, {"2", true}, {"12", false}, {"9007199254740992", true}, {"9007199254740993", true}} {
		if err := s.accept(protocol.Snapshot{Sequence: tc.n, From: "connected", To: "grid unavailable"}, tc.signal); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.accept(protocol.Snapshot{Sequence: "bad"}, true); err != ErrProtocol {
		t.Fatal(err)
	}
	next := stream{owner: ":1.2", emit: s.emit}
	if err := next.accept(protocol.Snapshot{Sequence: "1", From: "connected", To: "grid unavailable"}, false); err != nil {
		t.Fatal(err)
	}
	want := []string{":1.1/10/baseline", ":1.1/11/confirmed", ":1.1/12/update", ":1.1/9007199254740992/confirmed", ":1.1/9007199254740993/confirmed", ":1.2/1/baseline"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestInbox(t *testing.T) {
	q := newInbox()
	change := &dbus.Signal{Name: bus + ".NameOwnerChanged", Body: []any{protocol.Name, "", ":1.1"}, Sequence: 7}
	q.DeliverSignal("", "", change)
	if q.lastChange.Load() != 0 {
		t.Fatal("accepted forged sender")
	}
	change.Sender = bus
	q.DeliverSignal("", "", change)
	if q.lastChange.Load() != 7 {
		t.Fatal("missing owner change")
	}
	for range cap(q.updates) + 1 {
		q.DeliverSignal("", "", &dbus.Signal{Name: protocol.Monitor + "." + protocol.Updated, Path: protocol.Path})
	}
	if !q.overflow.Load() || len(q.updates) != cap(q.updates) {
		t.Fatal("unbounded or silent overflow")
	}
}

func TestLocalAddress(t *testing.T) {
	for addr, want := range map[string]string{"unix:path=/run/a%20b,guid=123": "/run/a b", "unix:abstract=test": "@test", "tcp:host=localhost": "", "unix:path=%zz": "", "unix:guid=1,path=/test": "/test"} {
		if got := socket(addr); got != want {
			t.Error(addr, got)
		}
	}
}

func TestRetry(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	if _, err := Open(t.Context()); err != ErrBus {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		var got []string
		err := Watch(ctx, func(e Event) error { got = append(got, e.Type); return nil })
		if err != context.DeadlineExceeded || !reflect.DeepEqual(got, []string{"bus_unavailable"}) {
			t.Fatal(err, got)
		}
	})
	stop := errors.New("output failed")
	if err := Watch(t.Context(), func(Event) error { return stop }); err != stop {
		t.Fatal(err)
	}
}

func TestFailures(t *testing.T) {
	for name, want := range map[string]error{"NameHasNoOwner": ErrService, "ServiceUnknown": ErrService, "NoReply": ErrService, "UnknownInterface": ErrUnsupported, "UnknownMethod": ErrUnsupported, "InvalidArgs": ErrScenario, "Failed": ErrCompleted, "Other": ErrProtocol} {
		if got := failure(t.Context(), dbus.Error{Name: bus + ".Error." + name}, ErrProtocol); got != want {
			t.Error(name, got)
		}
	}
	if got := failure(t.Context(), context.DeadlineExceeded, ErrBus); got != ErrTimeout {
		t.Fatal(got)
	}
	if err := new(Client).Control(t.Context(), "anything", "x"); err != ErrUnsupported {
		t.Fatal(err)
	}
}

// Make both channels ready before merging. A newer reply must not hide an
// earlier confirmation; a later signal must not become the baseline.
func TestQueuedSignals(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	conn, err := dbus.NewConn(a)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := &Client{conn: conn, owner: ":1.1", signals: newInbox()}
	signal := func(order dbus.Sequence, seq string) *dbus.Signal {
		return &dbus.Signal{Sequence: order, Sender: c.owner, Body: []any{protocol.Snapshot{Sequence: seq, From: "connected", To: "grid unavailable"}}}
	}
	for _, first := range []bool{false, true} {
		var got []string
		s := stream{owner: c.owner, emit: func(e Event) error {
			tag := ""
			if e.Live {
				tag = " live"
			}
			if e.Baseline {
				tag = " baseline"
			}
			got = append(got, e.Snapshot.Sequence+tag)
			return nil
		}}
		var head *dbus.Signal
		if first {
			head = signal(1, "8")
			c.signals.updates <- signal(2, "9")
		}
		c.signals.updates <- signal(4, "11")
		reply := &dbus.Call{ResponseSequence: 3, Body: []any{protocol.Snapshot{Sequence: "10"}}}
		if err := c.merge(&s, reply, head); err != nil {
			t.Fatal(err)
		}
		want := []string{"10 baseline", "11 live"}
		if first {
			want = []string{"8 baseline", "9 live", "10", "11 live"}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got)
		}
	}
	c.signals.lastChange.Store(5)
	if err := c.check(); err != ErrService {
		t.Fatal(err)
	}
	c.lookup = 6
	c.signals.overflow.Store(true)
	if err := c.check(); err != errGap {
		t.Fatal(err)
	}
	conn.Close()
	if err := c.check(); err != ErrBus {
		t.Fatal(err)
	}
}
