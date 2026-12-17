package telemetry

import (
	"context"
	"errors"
	"time"
)

// Source omits missing fields and marks bad fields Invalid. A non-nil error
// indicates a failed acquisition, not a partial read.
type Source interface {
	ID() string
	Read(context.Context) (Measurements, error)
}

type Health string

const (
	Online Health = "online"
	Lost   Health = "communication lost"
)

type Snapshot struct {
	Source   string
	Sequence uint64
	At       time.Time
	Health   Health
	Measurements
	Grid             GridState
	MissingPhaseMask uint8 // L1, L2, L3 in bits 0–2; zero means no phase loss reported.
	Change           Transition
}

// Processor is owned by one polling loop. now is sampled after each read.
type Processor struct {
	source      Source
	now         func() time.Time
	policy      Policy
	last        Snapshot
	transitions tracker
}

func NewProcessor(source Source, now func() time.Time, policy Policy) (*Processor, error) {
	if !policy.valid() {
		return nil, errors.New("invalid freshness, confirmation count or voltage bands")
	}
	return &Processor{source: source, now: now, policy: policy}, nil
}

// Reset starts a new sequence without cached values or pending transitions.
func (p *Processor) Reset() {
	p.last = Snapshot{}
	p.transitions = tracker{}
}

// Poll returns an aged snapshot even on a transport failure.
func (p *Processor) Poll(ctx context.Context) (Snapshot, error) {
	in, err := p.source.Read(ctx)
	health := Online
	if err != nil {
		health = Lost
		in = Measurements{}
	}
	return p.publish(in, health, true), err
}

// Age updates freshness during retry backoff without attempting a read.
func (p *Processor) Age() Snapshot { return p.publish(Measurements{}, p.last.Health, false) }

func (p *Processor) publish(in Measurements, health Health, polled bool) Snapshot {
	now := p.now()
	prev := p.last
	s := Snapshot{Source: p.source.ID(), Sequence: prev.Sequence + 1, At: now, Health: health, Measurements: prev.Measurements}
	s.update(in, now, p.policy.FreshFor)
	s.Grid, s.MissingPhaseMask = p.policy.evaluate(s.Measurements)
	if health != Online {
		s.MissingPhaseMask = 0
	}
	if health != Online || s.Grid == Unknown || now.Sub(prev.RelayClosed.At) >= p.policy.FreshFor {
		p.transitions = tracker{}
	}
	// A cached observation can inform display but cannot confirm a change twice.
	if polled && health == Online && s.Grid != Unknown {
		evidence := s.Measurements
		for i, v := range evidence.GridV {
			if !v.At.After(prev.GridV[i].At) {
				evidence.GridV[i] = Reading[float64]{}
			}
		}
		observed, _ := p.policy.evaluate(evidence)
		if s.RelayClosed.At.After(prev.RelayClosed.At) && observed == s.Grid {
			s.Change = p.transitions.observe(s.Grid, p.policy.Confirmations)
		} else {
			p.transitions = tracker{baseline: p.transitions.baseline}
		}
	}
	p.last = s
	return s
}
