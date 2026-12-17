package telemetry

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

type fixture struct {
	now time.Time
	in  Measurements
	err error
}

func (*fixture) ID() string                                   { return "fixture" }
func (f *fixture) Read(context.Context) (Measurements, error) { return f.in, f.err }
func setup(t *testing.T, policy Policy) (*fixture, *Processor) {
	t.Helper()
	f := &fixture{now: time.Unix(100, 0)}
	p, err := NewProcessor(f, func() time.Time { return f.now }, policy)
	if err != nil {
		t.Fatal(err)
	}
	return f, p
}

func TestQuality(t *testing.T) {
	f, p := setup(t, DefaultPolicy())
	sample := func(v float64) Reading[float64] { return Sample(v, f.now) }
	f.in = Measurements{LoadW: sample(0), BatteryPercent: sample(100), BatteryA: sample(-20), GridHz: sample(math.NaN()), SolarW: sample(-1), BatteryV: sample(math.Inf(1)), ChargeW: Sample(2., time.Time{}), GridImportW: Sample(1., f.now.Add(time.Second)), GridExportW: Reading[float64]{At: f.now, Quality: Invalid}}
	s, err := p.Poll(t.Context())
	if err != nil || s.Health != Online || s.LoadW != sample(0) || s.DischargeW.Quality != Unavailable || s.BatteryPercent != sample(100) || s.BatteryA != sample(-20) {
		t.Fatalf("snapshot: %+v, %v", s, err)
	}
	for _, r := range []Reading[float64]{s.GridHz, s.SolarW, s.BatteryV, s.ChargeW, s.GridImportW, s.GridExportW} {
		if r.Quality != Invalid {
			t.Errorf("expected invalid: %+v", r)
		}
	}
	f.now = f.now.Add(time.Second)
	f.in = Measurements{BatteryPercent: sample(101), LoadW: Sample(20., f.now.Add(-2*time.Second))}
	next, _ := p.Poll(t.Context())
	if next.BatteryPercent.Quality != Invalid || next.LoadW != s.LoadW {
		t.Fatalf("bad replacement: %+v", next)
	}
}

func TestIndependentAging(t *testing.T) {
	policy := DefaultPolicy()
	policy.FreshFor = 7 * time.Second
	f, p := setup(t, policy)
	f.in = Measurements{RelayClosed: Sample(true, f.now), BatteryPercent: Sample(40., f.now)}
	first, _ := p.Poll(t.Context())
	f.now = f.now.Add(policy.FreshFor - time.Nanosecond)
	f.in = Measurements{LoadW: Sample(90., f.now)}
	second, _ := p.Poll(t.Context())
	if second.BatteryPercent != first.BatteryPercent || second.Grid != Connected {
		t.Fatal(second)
	}
	f.now = f.now.Add(time.Nanosecond)
	aged := p.Age()
	if aged.BatteryPercent.Quality != Stale || aged.Grid != Unknown || aged.LoadW != second.LoadW || aged.Sequence != 3 || aged.Health != Online {
		t.Fatal(aged)
	}
}

func TestGridEvidence(t *testing.T) {
	policy := DefaultPolicy()
	policy.AbsentMaxV = 5
	policy.PresentMinV = 200
	at := time.Unix(100, 0)
	closed, open := Sample(true, at), Sample(false, at)
	v := func(n float64) Reading[float64] { return Sample(n, at) }
	for _, tc := range []struct {
		name   string
		relay  Reading[bool]
		phases []Reading[float64]
		want   GridState
	}{
		{"missing relay", Reading[bool]{}, []Reading[float64]{v(230)}, Unknown},
		{"zero import", closed, nil, Connected},
		{"conflict", closed, []Reading[float64]{v(230), v(0)}, Unknown},
		{"no voltage data", open, nil, Disconnected},
		{"partial absence", open, []Reading[float64]{v(0), v(0)}, Disconnected},
		{"dead band", open, []Reading[float64]{v(0), v(0), v(199)}, Disconnected},
		{"expired voltage", open, []Reading[float64]{Sample(230., at.Add(-time.Minute))}, Disconnected},
		{"invalid voltage", open, []Reading[float64]{v(0), v(0), v(-1)}, Disconnected},
		{"phase loss", open, []Reading[float64]{v(0), v(200)}, VoltagePresent},
		{"all absent", open, []Reading[float64]{v(5), v(0), v(0)}, GridUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p := setup(t, policy)
			f.in.RelayClosed = tc.relay
			f.in.GridImportW = v(0)
			copy(f.in.GridV[:], tc.phases)
			if s, _ := p.Poll(t.Context()); s.Grid != tc.want {
				t.Errorf("got %s, want %s", s.Grid, tc.want)
			}
		})
	}
}

func TestMissingPhaseMask(t *testing.T) {
	policy := DefaultPolicy()
	policy.AbsentMaxV, policy.PresentMinV = 5, 200
	for _, tc := range []struct {
		volts  [3]float64
		closed bool
		want   uint8
	}{
		{[3]float64{5, 200, 0}, false, 5},
		{[3]float64{200, 5, 6}, false, 2},
		{[3]float64{0, 199, 0}, false, 0},
		{[3]float64{0, 0, 0}, false, 0},
		{[3]float64{200, -1, math.NaN()}, false, 0},
		{[3]float64{200, 0, -1}, false, 2},
		{[3]float64{200, 0, 0}, true, 0},
	} {
		f, p := setup(t, policy)
		f.in.RelayClosed = Sample(tc.closed, f.now)
		for i, v := range tc.volts {
			f.in.GridV[i] = Sample(v, f.now)
		}
		if s, _ := p.Poll(t.Context()); s.MissingPhaseMask != tc.want {
			t.Errorf("%+v: got mask %d", tc, s.MissingPhaseMask)
		}
	}
}

func TestMissingPhaseExpiry(t *testing.T) {
	policy := DefaultPolicy()
	f, p := setup(t, policy)
	f.in.RelayClosed = Sample(false, f.now)
	f.in.GridV[0] = Sample(0., f.now.Add(-time.Second))
	f.in.GridV[1] = Sample(230., f.now)
	if s, _ := p.Poll(t.Context()); s.MissingPhaseMask != 1 {
		t.Fatal(s)
	}
	f.now = f.now.Add(policy.FreshFor - time.Second)
	if s := p.Age(); s.Grid != VoltagePresent || s.MissingPhaseMask != 0 {
		t.Fatal(s)
	}
	f.in = Measurements{}
	f.in.GridV[2] = Sample(0., f.now)
	if s, _ := p.Poll(t.Context()); s.MissingPhaseMask != 4 {
		t.Fatal(s)
	}
	f.err = errors.New("timeout")
	if s, _ := p.Poll(t.Context()); s.Grid != VoltagePresent || s.Health != Lost || s.MissingPhaseMask != 0 {
		t.Fatal(s)
	}
}

func TestConfirmation(t *testing.T) {
	policy := DefaultPolicy()
	policy.Confirmations = 3
	f, p := setup(t, policy)
	for i, action := range []string{"closed", "open", "repeat", "open", "relay only", "open", "closed", "open", "open", "open", "open", "failure", "closed", "closed", "closed", "sleep", "open", "open"} {
		f.now = f.now.Add(time.Second)
		f.err = nil
		switch action {
		case "repeat": // same measurement timestamps
		case "failure":
			f.err = errors.New("transport")
		case "relay only":
			f.in = Measurements{RelayClosed: Sample(false, f.now)}
		default:
			if action == "sleep" {
				f.now = f.now.Add(time.Minute)
			}
			f.in = Measurements{RelayClosed: Sample(action == "closed", f.now)}
			for j := range f.in.GridV {
				f.in.GridV[j] = Sample(0., f.now)
				if action == "closed" {
					f.in.GridV[j] = Sample(230., f.now)
				}
			}
		}
		s, err := p.Poll(t.Context())
		if err != f.err {
			t.Fatal(err)
		}
		want := Transition{}
		if i == 9 {
			want = Transition{Connected, GridUnavailable}
		}
		if s.Change != want {
			t.Fatalf("poll %d: got %+v, want %+v", i, s.Change, want)
		}
	}
}

func TestInvalidPolicies(t *testing.T) {
	for _, policy := range []Policy{{}, {time.Second, 0, 0, 100}, {time.Second, 1, 10, 10}, {time.Second, 1, -1, 10}, {time.Second, 1, 0, math.Inf(1)}} {
		if _, err := NewProcessor(&fixture{}, time.Now, policy); err == nil {
			t.Errorf("accepted %+v", policy)
		}
	}
}
