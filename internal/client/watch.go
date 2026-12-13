package client

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"

	"sdyachok.dev/deye-monitor/internal/protocol"
)

// DeliverSignal runs on godbus's ordered reader. Never block that reader or
// spawn a goroutine per overflow. A gap requires a new baseline, not replay.
type inbox struct {
	updates    chan *dbus.Signal
	changed    chan struct{}
	lastChange atomic.Uint64
	overflow   atomic.Bool
}

func newInbox() *inbox {
	return &inbox{updates: make(chan *dbus.Signal, 64), changed: make(chan struct{}, 1)}
}

func (q *inbox) DeliverSignal(_, _ string, s *dbus.Signal) {
	switch s.Name {
	case bus + ".NameOwnerChanged":
		if s.Sender != bus || len(s.Body) != 3 || s.Body[0] != protocol.Name {
			return
		}
		q.lastChange.Store(uint64(s.Sequence))
	case protocol.Monitor + "." + protocol.Updated:
		if s.Path != protocol.Path {
			return
		}
		select {
		case q.updates <- s:
			return
		default:
			q.overflow.Store(true)
		}
	default:
		return
	}
	select {
	case q.changed <- struct{}{}:
	default:
	}
}

var errGap = errors.New("signal buffer overflow")

func (c *Client) check() error {
	if !c.conn.Connected() {
		return ErrBus
	}
	// Changes before the lookup reply are already reflected in its result.
	if c.signals.lastChange.Load() > uint64(c.lookup) {
		return ErrService
	}
	if c.signals.overflow.Load() {
		return errGap
	}
	return nil
}

type Event struct {
	Type, Owner    string
	Snapshot       protocol.Snapshot
	Baseline, Live bool
}

type stream struct {
	owner string
	last  uint64
	emit  func(Event) error
}

func (s *stream) accept(frame protocol.Snapshot, signal bool) error {
	n, err := sequence(frame.Sequence)
	if err != nil {
		return err
	}
	if n <= s.last {
		return nil
	}
	baseline := s.last == 0
	s.last = n
	return s.emit(Event{Type: "snapshot", Owner: s.owner, Snapshot: frame, Baseline: baseline, Live: signal && !baseline && frame.From != "" && frame.To != ""})
}

// Watch owns each connection until its owner changes. Closing the connection
// atomically retires its subscriptions and pending calls. Only this goroutine
// calls emit; a callback error stops delivery immediately.
func Watch(ctx context.Context, emit func(Event) error) error {
	var last string
	var outputErr error
	delay := 100 * time.Millisecond
	send := func(e Event) error {
		if e.Type == "snapshot" {
			delay = 100 * time.Millisecond
		} else if e.Type == last {
			return nil
		}
		last = e.Type
		outputErr = emit(e)
		return outputErr
	}
	for ctx.Err() == nil {
		err := follow(ctx, send)
		if outputErr != nil {
			return outputErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		kind := "resync"
		switch err {
		case ErrBus:
			kind = "bus_unavailable"
		case ErrService:
			kind = "service_unavailable"
		case ErrTimeout, errGap:
		default:
			return err
		}
		if err := send(Event{Type: kind}); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(5*time.Second, delay*2)
	}
	return ctx.Err()
}

func follow(ctx context.Context, emit func(Event) error) error {
	c, err := connect(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	for {
		err = c.discover(ctx)
		if err != ErrService {
			break
		}
		if err = emit(Event{Type: "service_unavailable"}); err != nil {
			return err
		}
		// No timer or polling while the bus is healthy and the name is absent.
		for c.signals.lastChange.Load() <= uint64(c.lookup) {
			select {
			case <-c.conn.Context().Done():
				return ErrBus
			case <-c.signals.changed:
			}
		}
	}
	if err != nil {
		return err
	}
	setup, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err = c.conn.AddMatchSignalContext(setup, dbus.WithMatchSender(c.owner), dbus.WithMatchObjectPath(protocol.Path), dbus.WithMatchInterface(protocol.Monitor), dbus.WithMatchMember(protocol.Updated))
	if err != nil {
		return failure(setup, err, ErrBus)
	}
	if err = c.check(); err != nil {
		return err
	}
	pending := c.conn.Object(c.owner, protocol.Path).GoWithContext(setup, getter, dbus.FlagNoAutoStart, nil).Done
	stream := stream{owner: c.owner, emit: emit}
	// Merge the one getter reply with the FIFO signal stream. After the reply,
	// pending is nil and the loop only wakes for signals or disconnection.
	for {
		var signal *dbus.Signal
		var reply *dbus.Call
		select {
		case <-c.conn.Context().Done():
			return ErrBus
		case <-c.signals.changed:
			if err := c.check(); err != nil {
				return err
			}
			continue
		case reply = <-pending:
		case signal = <-c.signals.updates:
			// If both channels were ready, select may have picked a signal that
			// actually followed the getter. Compare bus receive order, not timing.
			select {
			case reply = <-pending:
			default:
			}
		}
		if reply != nil {
			pending = nil
			if err := c.check(); err != nil {
				return err
			}
			if reply.Err != nil {
				return callFailure(setup, getter, reply.Err)
			}
			cancel()
			if err := c.merge(&stream, reply, signal); err != nil {
				return err
			}
		} else if err := c.update(&stream, signal); err != nil {
			return err
		}
	}
}

func (c *Client) merge(s *stream, reply *dbus.Call, next *dbus.Signal) error {
	var frame protocol.Snapshot
	if reply.Store(&frame) != nil {
		return ErrProtocol
	}
	// All earlier signals are already queued by the same godbus reader.
	for {
		if next == nil {
			select {
			case next = <-c.signals.updates:
			default:
			}
		}
		if next == nil || next.Sequence > reply.ResponseSequence {
			break
		}
		if err := c.update(s, next); err != nil {
			return err
		}
		next = nil
	}
	if err := c.check(); err != nil {
		return err
	}
	if err := s.accept(frame, false); err != nil {
		return err
	}
	if next != nil {
		return c.update(s, next)
	}
	return nil
}

func (c *Client) update(s *stream, signal *dbus.Signal) error {
	if err := c.check(); err != nil {
		return err
	}
	if signal.Sender != c.owner {
		return nil
	}
	var frame protocol.Snapshot
	if dbus.Store(signal.Body, &frame) != nil {
		return ErrProtocol
	}
	return s.accept(frame, true)
}
