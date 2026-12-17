package modbus

import (
	"context"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// The exchange and six-read observations were separate acquisitions. Only
// synthetic scenarios below supply both in one processor cycle.
type gridReplay struct {
	sg05lp3Cycle
	exchange sg05lp3Exchange
	err      error
}

func (r *gridReplay) Read(context.Context) (telemetry.Measurements, error) {
	m := r.decode()
	m.GridImportW = r.exchange.gridImport()
	return m, r.err
}

func TestSG05LP3GridImport(t *testing.T) {
	start := time.Unix(0, 0)
	observed := sg05lp3Exchange{
		before: sg05lp3Payload{raw("0000"), start.Add(275 * time.Millisecond)},
		low:    sg05lp3Payload{raw("0ab6"), start.Add(1274 * time.Millisecond)},
		after:  sg05lp3Payload{raw("0000"), start.Add(2273 * time.Millisecond)},
	}
	now := observed.after.at
	r := &gridReplay{exchange: observed}
	p, err := telemetry.NewProcessor(r, func() time.Time { return now }, telemetry.DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	want := telemetry.Sample(2742., observed.before.at)
	for i := 0; i < 3; i++ {
		f, err := p.Poll(t.Context())
		if err != nil || f.GridImportW != want || f.GridExportW.Quality != telemetry.Unavailable || f.Grid != telemetry.Unknown || f.Change.To != "" {
			t.Fatal(i, err, f)
		}
		// Neither half of two later incomplete acquisitions refreshes import.
		if i == 0 {
			now = start.Add(10 * time.Second)
			r.exchange = sg05lp3Exchange{low: sg05lp3Payload{raw("0000"), now}}
		} else {
			now = observed.before.at.Add(telemetry.DefaultPolicy().FreshFor)
			r.exchange = sg05lp3Exchange{before: sg05lp3Payload{raw("0000"), now.Add(-2 * time.Second)}, after: sg05lp3Payload{raw("0000"), now}}
			want.Quality = telemetry.Stale
		}
	}
	for name, change := range map[string]func(*sg05lp3Exchange){
		"missing first": func(g *sg05lp3Exchange) { g.before = sg05lp3Payload{} },
		"missing last":  func(g *sg05lp3Exchange) { g.after = sg05lp3Payload{} },
		"short low":     func(g *sg05lp3Exchange) { g.low.data = raw("0a") },
		"long high":     func(g *sg05lp3Exchange) { g.after.data = raw("000000") },
		"changed high":  func(g *sg05lp3Exchange) { g.after.data = raw("0001") },
		"negative": func(g *sg05lp3Exchange) {
			g.before.data = raw("ffff")
			g.after.data = raw("ffff")
			g.low.data = raw("ff01")
		},
		"ambiguous sign": func(g *sg05lp3Exchange) { g.low.data = raw("8000") },
		"out of order":   func(g *sg05lp3Exchange) { g.low.at = g.after.at.Add(time.Second) },
	} {
		g := observed
		change(&g)
		if got := g.gridImport(); got.Quality != telemetry.Unavailable {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestSG05LP3GridEvidence(t *testing.T) {
	now := time.Unix(0, 0)
	r := &gridReplay{}
	p, err := telemetry.NewProcessor(r, func() time.Time { return now }, telemetry.DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	const present, absent = "081e08580851", "000000000000"
	for i, tc := range []struct {
		flags, volts string
		lost         bool
		grid         telemetry.GridState
	}{
		{"0005", present, false, telemetry.Connected},
		{"000d", present, false, telemetry.Connected},      // Smart Load on
		{"0009", present, false, telemetry.VoltagePresent}, // only GEN and inverter bits
		{"0005", absent, false, telemetry.Unknown},         // contradictory
		{"000d", present, false, telemetry.Connected},
		{"0001", absent, false, telemetry.GridUnavailable}, // pending, not confirmed
		{"0001", absent, true, telemetry.GridUnavailable},  // cached grid, lost link
		{"0009", absent, false, telemetry.GridUnavailable}, // silent recovery
		{"0001", absent, false, telemetry.GridUnavailable},
		{"ffff", present, false, telemetry.Unknown},
		{"000d", present, false, telemetry.Connected}, // silent baseline after invalid flags
		{"0005", present, false, telemetry.Connected},
		{"00", absent, false, telemetry.Unknown},
	} {

		r.sg05lp3Cycle = sg05lp3Cycle{552: {raw(tc.flags), now}, 598: {raw(tc.volts), now}}
		r.exchange = sg05lp3Exchange{sg05lp3Payload{raw("0000"), now.Add(-2 * time.Second)}, sg05lp3Payload{raw("0000"), now.Add(-time.Second)}, sg05lp3Payload{raw("0000"), now}}
		r.err = nil
		if tc.lost {
			r.err = context.DeadlineExceeded
		}
		f, err := p.Poll(t.Context())
		if err != r.err || (f.Health == telemetry.Lost) != tc.lost || f.Grid != tc.grid || f.Change.To != "" || f.GridExportW.Quality != telemetry.Unavailable {
			t.Fatalf("case %d: %+v %v", i, f, err)
		}
		if (tc.flags == "ffff" || tc.flags == "00") && f.RelayClosed != (telemetry.Reading[bool]{At: now, Quality: telemetry.Invalid}) {
			t.Fatal(i, f.RelayClosed)
		}
		if !tc.lost && f.GridImportW != telemetry.Sample(0., now.Add(-2*time.Second)) {
			t.Fatal(i, f.GridImportW)
		}
		now = now.Add(5 * time.Second)
	}
}
