package modbus

import (
	"context"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Sanitized words from the three core cycles of the alternating trial.
// Preserve the readings without asserting what the physical display showed.
func TestSG05LP3FullSOC(t *testing.T) {
	for _, tc := range []struct {
		words       sg05lp3Words
		load, power float64
	}{
		{sg05lp3Words{"000d", "08a308a00886", "011d", "0000", "0064", "0073"}, 285, 115},
		{sg05lp3Words{"000d", "089f08a308a2", "0121", "0000", "0064", "0072"}, 289, 114},
		{sg05lp3Words{"000d", "089f08a2088c", "0125", "0000", "0064", "0067"}, 293, 103},
	} {
		start := time.Unix(0, 0)
		c := sg05lp3Cycle{}
		// The alternating trial read the load pair before SOC and power.
		for i, offset := range [...]uint16{552, 598, 653, 659, 588, 590} {
			c[offset] = sg05lp3Payload{raw(tc.words[i]), start.Add(time.Duration(i) * time.Second)}
		}
		m := c.decode()
		if m.DischargeW != telemetry.Sample(tc.power, start.Add(5*time.Second)) || m.ChargeW.Value != 0 {
			t.Fatal(m)
		}
		limited, err := (restrictedSG05LP3{candidate: c}).Read(t.Context())
		want := telemetry.Measurements{
			GridV:          m.GridV,
			RelayClosed:    telemetry.Sample(true, start),
			LoadW:          telemetry.Sample(tc.load, start.Add(2*time.Second)),
			BatteryPercent: telemetry.Sample(100., start.Add(4*time.Second)),
			ChargeW:        telemetry.Sample(0., start.Add(5*time.Second)),
			DischargeW:     telemetry.Sample(tc.power, start.Add(5*time.Second)),
		}
		if err != nil || limited != want {
			t.Fatalf("restricted sample: %+v %v", limited, err)
		}
	}
}

func TestRestrictedSG05LP3BatteryPairs(t *testing.T) {
	for _, tc := range []struct {
		socMS, powerMS int64
		word           string
		watts          float64
	}{
		{208, 1267, "0063", 99},
		{2328, 3385, "0063", 99},
		{4473, 5532, "0073", 115},
	} {
		socAt, powerAt := time.UnixMilli(tc.socMS), time.UnixMilli(tc.powerMS)
		c := sg05lp3Cycle{588: {raw("0064"), socAt}, 590: {raw(tc.word), powerAt}}
		m, err := (restrictedSG05LP3{candidate: c}).Read(t.Context())
		if err != nil || m.BatteryPercent != telemetry.Sample(100., socAt) || m.ChargeW != telemetry.Sample(0., powerAt) || m.DischargeW != telemetry.Sample(tc.watts, powerAt) {
			t.Fatal(m, err)
		}
	}
}

func TestRestrictedSG05LP3Relay(t *testing.T) {
	now := time.Unix(100, 0)
	c := sg05lp3Cycle{}
	for _, tc := range []struct {
		flags  string
		states [3]telemetry.GridState
	}{
		{"0001", [3]telemetry.GridState{telemetry.GridUnavailable, telemetry.VoltagePresent, telemetry.VoltagePresent}},
		{"0009", [3]telemetry.GridState{telemetry.GridUnavailable, telemetry.VoltagePresent, telemetry.VoltagePresent}},
		{"0005", [3]telemetry.GridState{telemetry.Unknown, telemetry.Unknown, telemetry.Connected}},
		{"000d", [3]telemetry.GridState{telemetry.Unknown, telemetry.Unknown, telemetry.Connected}},
		{"ffff", [3]telemetry.GridState{telemetry.Unknown, telemetry.Unknown, telemetry.Unknown}},
	} {
		for i, volts := range []string{"000000000000", "081e00000851", "081e08580851"} {
			p, err := telemetry.NewProcessor(restrictedSG05LP3{candidate: c}, func() time.Time { return now }, telemetry.DefaultPolicy())
			if err != nil {
				t.Fatal(err)
			}
			var mask uint8
			if i == 1 && tc.states[i] == telemetry.VoltagePresent {
				mask = 2
			}
			for range 2 {
				now = now.Add(5 * time.Second)
				c[552] = sg05lp3Payload{raw(tc.flags), now.Add(-time.Second)}
				c[598] = sg05lp3Payload{raw(volts), now}
				f, err := p.Poll(t.Context())
				if err != nil || f.Health != telemetry.Online || f.GridV != c.decode().GridV || f.RelayClosed != c.decode().RelayClosed || f.Grid != tc.states[i] || f.MissingPhaseMask != mask || f.Change != (telemetry.Transition{}) {
					t.Fatalf("flags %s phases %s: %+v %v", tc.flags, volts, f, err)
				}
			}
		}
	}
}

func TestRestrictedSG05LP3Evidence(t *testing.T) {
	now := time.Unix(100, 0)
	r := &gridReplay{sg05lp3Cycle: sg05lp3Cycle{}}
	s := restrictedSG05LP3{candidate: r}
	p, err := telemetry.NewProcessor(s, func() time.Time { return now }, telemetry.DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	// Two fresh observations confirm each transition. After a lost read,
	// a changed relay establishes a new baseline without an outage alert.
	changes := map[int]telemetry.Transition{
		2: {From: telemetry.Connected, To: telemetry.GridUnavailable},
		4: {From: telemetry.GridUnavailable, To: telemetry.Connected},
	}
	for i, words := range []sg05lp3Words{restoredWords, outageWords, outageWords, restoredWords, restoredWords, outageWords, outageWords} {
		now = now.Add(6 * time.Second)
		r.load(words, now.Add(-5*time.Second), time.Second)
		r.exchange = sg05lp3Exchange{}
		if i == 0 || i == 2 {
			low := "0ab6"
			if i == 2 {
				low = "0000"
			}
			r.exchange = sg05lp3Exchange{sg05lp3Payload{raw("0000"), now.Add(-2 * time.Second)}, sg05lp3Payload{raw(low), now.Add(-time.Second)}, sg05lp3Payload{raw("0000"), now}}
		}
		r.err = nil
		if i == 5 {
			r.err = context.DeadlineExceeded
		}
		f, err := p.Poll(t.Context())
		grid := telemetry.Connected
		if words == outageWords && i != 5 {
			grid = telemetry.GridUnavailable
		}
		if err != r.err || f.Source != r.ID() || (f.Health == telemetry.Lost) != (i == 5) || f.Grid != grid || f.MissingPhaseMask != 0 || f.Change != changes[i] || f.RelayClosed.Quality != telemetry.Valid {
			t.Fatal(i, err, f)
		}
		if err == nil {
			charge, discharge := 2542., 0.
			if words == outageWords {
				charge, discharge = 0, 838
			}
			at := now.Add(-2 * time.Second)
			if f.ChargeW != telemetry.Sample(charge, at) || f.DischargeW != telemetry.Sample(discharge, at) {
				t.Fatal(i, f.ChargeW, f.DischargeW)
			}
		}
		if i < 2 && f.GridImportW.Value != 2742 || i >= 2 && f.GridImportW.Quality != telemetry.Invalid {
			t.Fatal(i, f.GridImportW)
		}
		if i == 5 && f.LoadW.Value != 650 || i == 6 && f.LoadW.Value != 728 {
			t.Fatal(i, f.LoadW)
		}
	}
}
