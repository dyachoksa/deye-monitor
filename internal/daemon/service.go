// Package daemon owns acquisition and ordered publication for one foreground service.
package daemon

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"sdyachok.dev/deye-monitor/internal/simulator"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

var (
	ErrScenario  = errors.New("unknown simulation scenario")
	ErrCompleted = errors.New("scenario completed; play or restart to replay")
	ErrStopped   = errors.New("service stopped")
)

type Publication struct {
	Frame     telemetry.Snapshot
	Sequence  uint64
	Published time.Time
}

type Status struct{ Scenario, State string }

type view struct {
	Publication
	Status
}

type request struct {
	action, scenario string
	reply            chan error
}

// Only Run mutates playback state. Readers never block behind an acquisition.
type Service struct {
	interval time.Duration
	player   *simulator.Player
	polling  *poller
	current  view
	latest   atomic.Pointer[view]
	controls chan request
	done     chan struct{}
}

func NewSimulation(name string, interval time.Duration, paused bool) (*Service, error) {
	if name == "" {
		return nil, errors.New("no source selected: specify --simulate SCENARIO")
	}
	if interval < time.Millisecond {
		return nil, errors.New("--interval must be at least 1ms")
	}
	p, err := simulator.New(name, telemetry.DefaultPolicy())
	if err != nil {
		return nil, err
	}
	s := &Service{interval: interval, player: p, controls: make(chan request), done: make(chan struct{})}
	s.reset(name)
	if !paused {
		s.current.State = "playing"
	}
	s.store()
	return s, nil
}

// NewPolling binds a wall-clock source to the default schedule.
func NewPolling(source telemetry.Source, policy telemetry.Policy) (*Service, error) {
	return newPolling(source, policy, pollSchedule{
		slot: telemetry.PollInterval, budget: telemetry.PollInterval * 4 / 5, minPause: telemetry.PollInterval,
	})
}

// NewPacedPolling allows a longer serial acquisition without increasing the
// request rate. The source remains responsible for spacing individual requests.
func NewPacedPolling(source telemetry.Source) (*Service, error) {
	return newPacedPolling(source, 10*time.Second)
}

func newPacedPolling(source telemetry.Source, slot time.Duration) (*Service, error) {
	policy := telemetry.DefaultPolicy()
	policy.FreshFor = 3 * slot
	return newPolling(source, policy, pollSchedule{
		slot: slot, budget: slot * 4 / 5, minPause: slot / 5,
	})
}

func newPolling(source telemetry.Source, policy telemetry.Policy, schedule pollSchedule) (*Service, error) {
	if source == nil {
		return nil, errors.New("a polling source is required")
	}
	processor, err := telemetry.NewProcessor(source, time.Now, policy)
	if err != nil {
		return nil, err
	}
	s := &Service{polling: &poller{schedule: schedule, processor: processor, clock: sampleClocks}, done: make(chan struct{})}
	if resetter, ok := source.(interface{ ResetAcquisition() }); ok {
		s.polling.resetSource = resetter.ResetAcquisition
	}
	if recorder, ok := source.(interface{ CommitAcquisition() }); ok {
		s.polling.commitSource = recorder.CommitAcquisition
	}
	s.record(telemetry.Snapshot{Source: source.ID(), Grid: telemetry.Unknown})
	s.store()
	return s, nil
}

func (s *Service) reset(name string) {
	s.current.Status = Status{name, "paused"}
	s.record(telemetry.Snapshot{Source: "SIM:" + name, Grid: telemetry.Unknown})
}

func (s *Service) record(frame telemetry.Snapshot) {
	s.current.Publication = Publication{frame, s.current.Sequence + 1, time.Now()}
}

func (s *Service) store() {
	v := s.current
	s.latest.Store(&v)
}
func (s *Service) Latest() Publication { return s.latest.Load().Publication }
func (s *Service) Status() Status      { return s.latest.Load().Status }

// Control completes after publication, or fails if the owner has exited.
func (s *Service) Control(ctx context.Context, action, scenario string) error {
	if s.controls == nil {
		return errors.New("simulation unavailable")
	}
	r := request{action, scenario, make(chan error, 1)}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.done:
		return ErrStopped
	case s.controls <- r:
		return <-r.reply
	}
}

func (s *Service) apply(ctx context.Context, r request) error {
	if ctx.Err() != nil {
		return ErrStopped
	}
	switch r.action {
	case "SelectScenario":
		p, err := simulator.New(r.scenario, telemetry.DefaultPolicy())
		if err != nil {
			return ErrScenario
		}
		s.player = p
		s.reset(r.scenario)
	case "Restart":
		s.player.Restart()
		s.reset(s.current.Scenario)
	case "Play":
		if s.player.Done() {
			s.player.Restart()
			s.reset(s.current.Scenario)
		}
		s.current.State = "playing"
	case "Pause":
		if !s.player.Done() {
			s.current.State = "paused"
		}
	case "Step":
		if s.player.Done() {
			return ErrCompleted
		}
		s.advance(ctx)
	default:
		return errors.New("unknown simulation control")
	}
	slog.Info("simulation control", "action", r.action, "scenario", s.current.Scenario, "state", s.current.State)
	return nil
}

func (s *Service) advance(ctx context.Context) {
	var f telemetry.Snapshot
	if s.player != nil {
		// Step also produces a complete frame for simulated communication failures.
		var produced bool
		f, produced, _ = s.player.Step(ctx)
		if !produced {
			return
		}
		if s.player.Done() {
			s.current.State = "completed"
		}
	} else {
		f = s.polling.next(ctx)
	}
	if ctx.Err() != nil {
		return
	}
	if prev := s.current.Frame.Health; prev != f.Health {
		slog.Info("communication health", "source", f.Source, "health", f.Health)
	}
	if f.Change.To != "" {
		slog.Info("confirmed grid transition", "source", f.Source, "from", f.Change.From, "to", f.Change.To)
	}
	s.record(f)
}

// Run is called once. The initial empty baseline is readable before name acquisition.
func (s *Service) Run(ctx context.Context, emit func(Publication) error) error {
	defer close(s.done)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for ctx.Err() == nil {
		var tick <-chan time.Time
		if s.player == nil || s.current.State == "playing" {
			tick = timer.C
		}
		sequence, state := s.current.Sequence, s.current.State
		var r request
		var started time.Time
		select {
		case <-ctx.Done():
			return nil
		case r = <-s.controls:
			if err := s.apply(ctx, r); err != nil {
				r.reply <- err
				continue
			}
		case <-tick:
			if ctx.Err() != nil {
				return nil
			}
			started = time.Now()
			s.advance(ctx)
		}
		if ctx.Err() != nil {
			if r.reply != nil {
				r.reply <- ErrStopped
			}
			return nil
		}
		s.store()
		var err error
		if sequence != s.current.Sequence {
			err = emit(s.current.Publication)
		}
		if r.reply != nil {
			r.reply <- err
		}
		if err != nil {
			return err
		}
		if s.polling != nil {
			timer.Reset(s.polling.schedule.wait(time.Since(started)))
		} else if s.current.State != "playing" {
			timer.Stop()
		} else if sequence != s.current.Sequence || state != s.current.State {
			timer.Reset(s.interval)
		}
	}
	return nil
}
