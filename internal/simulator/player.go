package simulator

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

var ErrTimeout = errors.New("simulated logger timeout")

func Names() []string { return slices.Sorted(maps.Keys(scenarios())) }

type source struct {
	name   string
	frames []frame
	index  int
}

func (s *source) ID() string { return "SIM:" + s.name }
func (s *source) now() time.Time {
	return time.Unix(0, 0).UTC().Add(time.Duration(s.index) * telemetry.PollInterval)
}
func (s *source) Read(ctx context.Context) (telemetry.Measurements, error) {
	if err := ctx.Err(); err != nil {
		return telemetry.Measurements{}, err
	}
	f := s.frames[s.index]
	if f.offline {
		return telemetry.Measurements{}, ErrTimeout
	}
	return f.measurements(s.now()), nil
}

// Player starts paused. The owner serializes controls and supplies ticks.
type Player struct {
	source    source
	processor *telemetry.Processor
	playing   bool
}

func New(name string, policy telemetry.Policy) (*Player, error) {
	frames, ok := scenarios()[name]
	if !ok {
		return nil, fmt.Errorf("unknown simulation scenario %q", name)
	}
	p := &Player{source: source{name: name, frames: frames}}
	processor, err := telemetry.NewProcessor(&p.source, p.source.now, policy)
	if err != nil {
		return nil, err
	}
	p.processor = processor
	return p, nil
}

func (p *Player) Restart() {
	p.Pause()
	p.source.index = 0
	p.processor.Reset()
}
func (p *Player) Pause()     { p.playing = false }
func (p *Player) Play()      { p.playing = true }
func (p *Player) Done() bool { return p.source.index == len(p.source.frames) }

// Tick returns produced=false when paused, canceled or finished.
func (p *Player) Tick(ctx context.Context) (telemetry.Snapshot, bool, error) {
	if !p.playing {
		return telemetry.Snapshot{}, false, nil
	}
	return p.Step(ctx)
}

// Step advances one poll even while paused. A simulated timeout produces a
// snapshot and an error; it consumes the same virtual time as a success.
func (p *Player) Step(ctx context.Context) (telemetry.Snapshot, bool, error) {
	if p.Done() || ctx.Err() != nil {
		return telemetry.Snapshot{}, false, ctx.Err()
	}
	s, err := p.processor.Poll(ctx)
	p.source.index++
	return s, true, err
}
