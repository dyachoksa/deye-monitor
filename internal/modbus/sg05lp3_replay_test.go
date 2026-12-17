package modbus

import (
	"context"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func (c sg05lp3Cycle) ID() string { return "SG05LP3-FIXTURE" }
func (c sg05lp3Cycle) Read(context.Context) (telemetry.Measurements, error) {
	return c.decode(), nil
}

type sg05lp3Words [6]string

var (
	outageWords     = sg05lp3Words{"0001", "000000000000", "005c", "0346", "02d8", "0000"}
	restoredWords   = sg05lp3Words{"000d", "081e08580851", "005c", "f612", "028a", "0000"}
	trialStartWords = sg05lp3Words{"000d", "081c085c0869", "005d", "f614", "026f", "0000"}
	trialEndWords   = sg05lp3Words{"000d", "08510877084c", "005f", "f613", "01f2", "0000"}
)

func (c sg05lp3Cycle) load(words sg05lp3Words, start time.Time, spacing time.Duration) {
	clear(c)
	for i, offset := range [...]uint16{552, 598, 588, 590, 653, 659} {
		c[offset] = sg05lp3Payload{raw(words[i]), start.Add(time.Duration(i) * spacing)}
	}
}

func TestSG05LP3Observations(t *testing.T) {
	// Sanitized register payloads, not captured ADUs. Receipt times model the
	// one-second spacing, not the actual gap between independent observations.
	cycle := sg05lp3Cycle{}
	now := time.Unix(0, 0)
	p, err := telemetry.NewProcessor(cycle, func() time.Time { return now }, telemetry.DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                         string
		payloads                     sg05lp3Words
		volts                        [3]float64
		soc, charge, discharge, load float64
	}{
		{"outage", outageWords, [3]float64{}, 92, 0, 838, 728},
		{"restored", restoredWords, [3]float64{207.8, 213.6, 212.9}, 92, 2542, 0, 650},
		{"trial start", trialStartWords, [3]float64{207.6, 214, 215.3}, 93, 2540, 0, 623},
		{"trial end", trialEndWords, [3]float64{212.9, 216.7, 212.4}, 95, 2541, 0, 498},
	} {
		// These sessions are independent, not a continuous transition stream.
		p.Reset()
		start := now
		cycle.load(tc.payloads, start, time.Second)
		now = now.Add(6 * time.Second)
		sample := func(value float64, second time.Duration) telemetry.Reading[float64] {
			return telemetry.Sample(value, start.Add(second*time.Second))
		}
		grid := telemetry.Connected
		if tc.name == "outage" {
			grid = telemetry.GridUnavailable
		}
		want := telemetry.Measurements{
			RelayClosed:    telemetry.Sample(grid == telemetry.Connected, start),
			GridV:          [3]telemetry.Reading[float64]{sample(tc.volts[0], 1), sample(tc.volts[1], 1), sample(tc.volts[2], 1)},
			BatteryPercent: sample(tc.soc, 2), ChargeW: sample(tc.charge, 3), DischargeW: sample(tc.discharge, 3), LoadW: sample(tc.load, 4),
		}
		f, err := p.Poll(t.Context())
		if err != nil || f.Measurements != want || f.Health != telemetry.Online || f.Grid != grid || f.Change.To != "" || f.MissingPhaseMask != 0 {
			t.Fatalf("%s: %+v, %v", tc.name, f, err)
		}
	}
}

func TestSG05LP3Partial(t *testing.T) {
	now := time.Unix(0, 0)
	cycle := sg05lp3Cycle{653: {raw("02d8"), now}, 659: {raw("0000"), now.Add(time.Second)}}
	p, err := telemetry.NewProcessor(cycle, func() time.Time { return now }, telemetry.DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	poll := func() telemetry.Snapshot {
		t.Helper()
		f, err := p.Poll(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	first := telemetry.Sample(728., now)
	now = now.Add(time.Second)
	if f := poll(); f.LoadW != first {
		t.Fatal(f.LoadW)
	}
	clear(cycle)
	now = now.Add(5 * time.Second)
	cycle[653] = sg05lp3Payload{raw("028a"), now}
	cycle[588] = sg05lp3Payload{raw("0065"), now}
	if f := poll(); f.LoadW != first || f.BatteryPercent.Quality != telemetry.Invalid {
		t.Fatal(f)
	}
	clear(cycle)
	now = first.At.Add(telemetry.DefaultPolicy().FreshFor)
	cycle[659] = sg05lp3Payload{raw("0000"), now}
	cycle[590] = sg05lp3Payload{raw("0000"), now}
	if f := poll(); f.LoadW.Quality != telemetry.Stale || f.LoadW.At != first.At || f.ChargeW != telemetry.Sample(0., now) || f.DischargeW != f.ChargeW {
		t.Fatal(f)
	}
}

func TestSG05LP3Boundaries(t *testing.T) {
	at := time.Unix(0, 0)
	for i, cycle := range []sg05lp3Cycle{
		{},
		{598: {raw("081e0858"), at}, 590: {raw("f6"), at}, 588: {raw("005c00"), at}},
		{598: {raw("081e085808510000"), at}, 590: {raw("f61200"), at}, 588: {raw("00"), at}},
		{653: {raw("02d8"), at}, 659: {raw("00"), at}},
		{653: {raw("02d8"), at}, 659: {raw("0001"), at}},
		{653: {raw("ffff"), at}, 659: {raw("0000"), at}},
		{653: {raw("02d8"), at}, 659: {raw("0000"), at.Add(-time.Second)}},
	} {
		if got := cycle.decode(); got != (telemetry.Measurements{}) {
			t.Fatalf("case %d: %+v", i, got)
		}
	}
	for hex, want := range map[string]float64{"8000": -32768, "7fff": 32767, "ffff": -1} {
		m := sg05lp3Cycle{590: {raw(hex), at}}.decode()
		if m.ChargeW != telemetry.Sample(max(-want, 0), at) || m.DischargeW != telemetry.Sample(max(want, 0), at) {
			t.Fatal(hex, m)
		}
	}
}
