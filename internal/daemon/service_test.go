package daemon

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestConfiguration(t *testing.T) {
	for _, name := range []string{"", "unknown"} {
		if _, err := NewSimulation(name, time.Second, false); err == nil {
			t.Fatal(name)
		}
	}
	if _, err := NewSimulation("reference", 0, false); err == nil {
		t.Fatal("zero interval")
	}
	if _, err := NewPolling(nil, telemetry.DefaultPolicy()); err == nil {
		t.Fatal("nil source")
	}
	if _, err := NewPolling(fixture(nil), telemetry.Policy{}); err == nil {
		t.Fatal("invalid policy")
	}
}

func TestPlayback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s, err := NewSimulation("partial", time.Second, false)
		if err != nil {
			t.Fatal(err)
		}
		if f := s.Latest(); f.Sequence != 1 || f.Frame.LoadW.Quality != telemetry.Unavailable || f.Frame.Health != "" {
			t.Fatal(f)
		}
		events := make(chan Publication, 20)
		go func() {
			if err := s.Run(ctx, func(p Publication) error { events <- p; return nil }); err != nil {
				t.Error(err)
			}
		}()
		control := func(action string) {
			t.Helper()
			if err := s.Control(ctx, action, ""); err != nil {
				t.Fatal(err)
			}
		}
		next := func(seq uint64) Publication {
			t.Helper()
			p := <-events
			if p.Sequence != seq || s.Latest() != p {
				t.Fatalf("incoherent publication %d: %+v", seq, p)
			}
			return p
		}
		first := next(2)
		if first.Frame.At.Unix() != 0 || first.Frame.Sequence != 1 {
			t.Fatal(first)
		}
		if second := next(3); second.Published.Sub(first.Published) != time.Second || second.Frame.At.Unix() != 5 {
			t.Fatal(second)
		}
		control("Pause")
		paused := s.Latest()
		time.Sleep(time.Hour)
		if paused != s.Latest() || len(events) != 0 {
			t.Fatal("aged while paused")
		}
		control("Step")
		next(4)
		control("Step")
		expired := next(5)
		if expired.Frame.BatteryPercent.Quality != telemetry.Stale || expired.Frame.LoadW.Quality != telemetry.Valid || s.Status().State != "paused" {
			t.Fatal(expired)
		}
		control("Play")
		last := next(6)
		if last.Frame.BatteryPercent.Quality != telemetry.Valid || s.Status().State != "completed" {
			t.Fatal(last)
		}
		time.Sleep(time.Hour)
		if s.Control(ctx, "Step", "") != ErrCompleted || s.Control(ctx, "SelectScenario", "bad") != ErrScenario || s.Latest() != last {
			t.Fatal("invalid control changed state")
		}
		control("Play")
		next(7)
		if replay := next(8); replay.Frame != first.Frame {
			t.Fatal(replay)
		}
		control("Restart")
		next(9)
		if err := s.Control(ctx, "SelectScenario", "loss"); err != nil {
			t.Fatal(err)
		}
		if reset := next(10); reset.Frame.Source != "SIM:loss" || reset.Frame.BatteryPercent.Quality != telemetry.Unavailable {
			t.Fatal(reset)
		}
		control("Play")
		for i := range 5 {
			p := next(uint64(11 + i))
			if p.Frame.At.Unix() != int64(i*5) || p.Frame.Change.To != "" {
				t.Fatal(p)
			}
		}
		cancel()
		<-s.done
		if s.Control(t.Context(), "Restart", "") != ErrStopped {
			t.Fatal("accepted after shutdown")
		}
	})
}

func TestPublicationFailure(t *testing.T) {
	s, err := NewSimulation("normal", time.Second, true)
	if err != nil {
		t.Fatal(err)
	}
	failed := errors.New("disconnected")
	result := make(chan error, 1)
	go func() { result <- s.Run(t.Context(), func(Publication) error { return failed }) }()
	if s.Control(t.Context(), "Step", "") != failed || <-result != failed {
		t.Fatal("lost publication error")
	}
}

type fixture func(context.Context) (telemetry.Measurements, error)

func (fixture) ID() string                                                 { return "fixture" }
func (f fixture) Read(ctx context.Context) (telemetry.Measurements, error) { return f(ctx) }

func TestBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		reads := 0
		source := fixture(func(ctx context.Context) (telemetry.Measurements, error) {
			reads++
			if reads >= 2 && reads <= 5 {
				return telemetry.Measurements{}, errors.New("offline")
			}
			return telemetry.Measurements{RelayClosed: telemetry.Sample(reads == 1, time.Now())}, nil
		})
		s, err := NewPolling(source, telemetry.DefaultPolicy())
		if err != nil {
			t.Fatal(err)
		}
		if s.Control(ctx, "Step", "") == nil {
			t.Fatal("controls available on non-simulated source")
		}
		type cycle struct {
			Publication
			attempts int
		}
		events := make(chan cycle)
		go func() { s.Run(ctx, func(p Publication) error { events <- cycle{p, reads}; return nil }) }()
		// Failed attempts in slots 1, 3, 7 and 15; backoff capped at eight slots.
		for slot := range 25 {
			p := <-events
			if p.Sequence != uint64(slot+2) || p.Frame.Change.To != "" {
				t.Fatal(p)
			}
			switch slot {
			case 1, 2:
				if p.attempts != 2 || p.Frame.Health != telemetry.Lost || p.Frame.Grid != telemetry.Connected {
					t.Fatal(p)
				}
			case 3, 6, 7, 14, 15, 22:
				want := map[int]int{3: 3, 6: 3, 7: 4, 14: 4, 15: 5, 22: 5}
				if p.attempts != want[slot] || p.Frame.RelayClosed.Quality != telemetry.Stale || p.Frame.Grid != telemetry.Unknown {
					t.Fatal(slot, p)
				}
			case 23, 24:
				if p.attempts != slot-17 || p.Frame.Health != telemetry.Online || p.Frame.Grid != telemetry.Disconnected {
					t.Fatal(p)
				}
			}
		}
		cancel()
		<-s.done
	})
}

func TestDeadlineAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		source := fixture(func(read context.Context) (telemetry.Measurements, error) {
			calls++
			n := calls
			deadline, ok := read.Deadline()
			if !ok || time.Until(deadline) >= telemetry.PollInterval {
				t.Error("unbounded acquisition")
			}
			<-read.Done()
			if calls != n {
				t.Error("overlap")
			}
			if n == 1 && read.Err() != context.DeadlineExceeded || n == 2 && read.Err() != context.Canceled {
				t.Error(read.Err())
			}
			return telemetry.Measurements{}, read.Err()
		})
		s, err := NewPolling(source, telemetry.DefaultPolicy())
		if err != nil {
			t.Fatal(err)
		}
		go func() { s.Run(ctx, func(Publication) error { return nil }) }()
		time.Sleep(15 * time.Second)
		synctest.Wait()
		if calls != 2 || s.Latest().Frame.Health != telemetry.Lost {
			t.Fatal(calls, s.Latest())
		}
		cancel()
		<-s.done
		if s.Latest().Sequence != 3 {
			t.Fatal("published canceled result")
		}
	})
}
