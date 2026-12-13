package telemetry

import (
	"math"
	"time"
)

const PollInterval = 5 * time.Second

type Policy struct {
	FreshFor                time.Duration
	Confirmations           int
	AbsentMaxV, PresentMinV float64
}

// DefaultPolicy uses illustrative voltage bands, not a verified device profile.
func DefaultPolicy() Policy {
	return Policy{FreshFor: 3 * PollInterval, Confirmations: 2, AbsentMaxV: 10, PresentMinV: 180}
}

func (p Policy) valid() bool {
	return p.FreshFor > 0 && p.Confirmations > 0 && p.AbsentMaxV >= 0 && p.PresentMinV > p.AbsentMaxV && !math.IsInf(p.PresentMinV, 1)
}

type GridState string

const (
	Unknown         GridState = "unknown"
	Connected       GridState = "connected"
	GridUnavailable GridState = "grid unavailable"
	VoltagePresent  GridState = "voltage present, disconnected"
	Disconnected    GridState = "disconnected, cause unknown"
)

func (p Policy) evaluate(m Measurements) GridState {
	if m.RelayClosed.Quality != Valid {
		return Unknown
	}
	absent, present := 0, false
	for _, v := range m.GridV {
		if v.Quality != Valid {
			continue
		}
		if v.Value <= p.AbsentMaxV {
			absent++
		}
		if v.Value >= p.PresentMinV {
			present = true
		}
	}
	switch {
	case m.RelayClosed.Value && absent > 0:
		return Unknown
	case m.RelayClosed.Value:
		return Connected
	case present:
		return VoltagePresent
	case absent == len(m.GridV):
		return GridUnavailable
	default:
		return Disconnected
	}
}

// Transition is empty except on the update that confirms a change.
type Transition struct{ From, To GridState }

type tracker struct {
	baseline, pending GridState
	count             int
}

func (t *tracker) observe(state GridState, required int) Transition {
	if t.baseline == "" || state == t.baseline {
		*t = tracker{baseline: state}
		return Transition{}
	}
	if state != t.pending {
		t.pending = state
		t.count = 0
	}
	t.count++
	if t.count < required {
		return Transition{}
	}
	change := Transition{From: t.baseline, To: state}
	*t = tracker{baseline: state}
	return change
}
