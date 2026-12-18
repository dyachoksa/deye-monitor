package modbus

import (
	"encoding/json"
	"io"
	"log/slog"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Candidate flags stay inside the adapter, never in the live telemetry cache.
// Stage one acquisition until the poller has checked for a clock discontinuity.
type relayTrace struct {
	out       *json.Encoder
	remaining int
	gen       bool
	pending   relayEvent
	last      *relaySample
	gap       string
}

type relayEvent struct {
	Event  string       `json:"event"`
	At     time.Time    `json:"at"`
	Sample *relaySample `json:"sample,omitempty"`
}

type relaySample struct {
	Bit2    bool       `json:"bit2"`
	Bit3    bool       `json:"bit3"`
	PhaseAt time.Time  `json:"phase_at"`
	Volts   [3]float64 `json:"volts"`
}

func newRelayTrace(w io.Writer) *relayTrace {
	return &relayTrace{out: json.NewEncoder(w), remaining: 4096}
}

// Only the existing first reply contains the GEN flag. Do not retain raw frames.
func (r *relayTrace) observe(build func() [6]block) func() [6]block {
	return func() [6]block {
		plan := build()
		decode := plan[0].decode
		plan[0].decode = func(m *telemetry.Measurements, data []byte, at time.Time) {
			decode(m, data, at)
			r.gen = len(data) == 2 && data[1]&(1<<3) != 0
		}
		return plan
	}
}

func (r *relayTrace) stage(m telemetry.Measurements, err error) {
	if err != nil {
		r.pending = relayEvent{Event: "read_gap", At: time.Now().UTC()}
		return
	}
	if m.RelayClosed.Quality != telemetry.Valid {
		r.pending = relayEvent{Event: "invalid_flags", At: m.RelayClosed.At.UTC()}
		return
	}
	s := &relaySample{Bit2: m.RelayClosed.Value, Bit3: r.gen, PhaseAt: m.GridV[0].At.UTC()}
	for i, v := range m.GridV {
		if v.Quality != telemetry.Valid || !v.At.Equal(s.PhaseAt) {
			r.pending = relayEvent{Event: "read_gap", At: time.Now().UTC()}
			return
		}
		s.Volts[i] = v.Value
	}
	r.pending = relayEvent{Event: "baseline", At: m.RelayClosed.At.UTC(), Sample: s}
}

func (r *relayTrace) reset(reason string) {
	r.pending = relayEvent{Event: reason, At: time.Now().UTC()}
	r.commit()
}

func (r *relayTrace) commit() {
	e := r.pending
	r.pending = relayEvent{}
	if r.remaining == 0 || e.Event == "" {
		return
	}
	if s := e.Sample; s != nil {
		if r.last != nil {
			if s.Bit2 == r.last.Bit2 && s.Bit3 == r.last.Bit3 {
				return
			}
			e.Event = "change"
		}
		r.last, r.gap = s, ""
	} else {
		if r.gap == e.Event {
			return
		}
		r.last, r.gap = nil, e.Event
	}
	if err := r.out.Encode(e); err != nil {
		r.remaining = 0
		slog.Warn("relay recording stopped: write failed; monitoring continues")
		return
	}
	r.remaining--
	if r.remaining == 0 {
		slog.Warn("relay recording limit reached; monitoring continues")
	}
}
