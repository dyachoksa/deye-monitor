package modbus

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// The one-shot comparison sampled frequency instead of grid voltages.
func (c sg05lp3Cycle) detailPlan() [6]block {
	return [6]block{c.capture(552, 1), c.captureWords(609, 1), c.captureWords(650, 4), c.captureWords(656, 4), c.captureWords(587, 2), c.captureWords(590, 2)}
}

// Handwritten synthetic FC03 replies, not a hardware observation.
var detailSteps = []exchangeStep{
	{"000100000006010302280001", "000100000005010302000d"},
	{"000200000006010302610001", "0002000000050103021387"},
	{"0003000000060103028a0004", "00030000000b010308006400c8015e028a"},
	{"000400000006010302900004", "00040000000b0103080000000000000000"},
	{"0005000000060103024b0002", "0005000000070103041400005c"},
	{"0006000000060103024e0002", "000600000007010304fe00fc18"},
}

func readDetails(t *testing.T, ctx context.Context, exactClock bool) telemetry.Measurements {
	t.Helper()
	tr := transport{address: local, unit: 1, now: time.Now}
	plan := sg05lp3Cycle{}.detailPlan()
	m, n, err := tr.acquire(ctx, pipeDial(t, detailSteps, exactClock), plan[:], true)
	if err != nil || n != len(plan) {
		t.Errorf("detail acquisition: %d replies: %v", n, err)
	}
	return m
}

func TestSG05LP3Details(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
		defer cancel()
		got := readDetails(t, ctx, true)
		sample := func(v float64, sec time.Duration) telemetry.Reading[float64] {
			return telemetry.Sample(v, start.Add(sec*time.Second))
		}
		want := telemetry.Measurements{
			RelayClosed: telemetry.Sample(true, start),
			GridHz:      sample(49.99, 1), LoadW: sample(650, 2),
			PhaseLoadW: [3]telemetry.Reading[float64]{sample(100, 2), sample(200, 2), sample(350, 2)},
			BatteryV:   sample(51.2, 4), BatteryPercent: sample(92, 4), BatteryA: sample(-10, 5),
			ChargeW: sample(512, 5), DischargeW: sample(0, 5),
		}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

// Sanitized 2026-12-18 comparison. The three phases do not sum exactly
// to the separately measured total; neither should replace the other.
func TestSG05LP3DetailObservation(t *testing.T) {
	start := time.Unix(0, 0)
	plan := sg05lp3Cycle{}.detailPlan()
	var m telemetry.Measurements
	for i, sample := range []struct {
		ms  time.Duration
		hex string
	}{{58, "000d"}, {1126, "1383"}, {2200, "0102004d0000014c"}, {3278, "0000000000000000"},
		{4342, "14e90064"}, {5419, "007100d5"}} {
		plan[i].decode(&m, raw(sample.hex), start.Add(sample.ms*time.Millisecond))
	}
	want := func(v float64, ms time.Duration) telemetry.Reading[float64] {
		return telemetry.Sample(v, start.Add(ms*time.Millisecond))
	}
	if m != (telemetry.Measurements{
		RelayClosed: telemetry.Sample(true, start.Add(58*time.Millisecond)),
		GridHz:      want(49.95, 1126), LoadW: want(332, 2200),
		PhaseLoadW: [3]telemetry.Reading[float64]{want(258, 2200), want(77, 2200), want(0, 2200)},
		BatteryV:   want(53.53, 4342), BatteryPercent: want(100, 4342), BatteryA: want(2.13, 5419),
		ChargeW: want(0, 5419), DischargeW: want(113, 5419),
	}) {
		t.Fatal(m)
	}
}

// The one-shot 586–588 sample verifies the wire layout, not the sensor offset.
func TestBatteryTemperatureObservation(t *testing.T) {
	at := time.Unix(10, 0)
	var m telemetry.Measurements
	sg05lp3Cycle{}.captureWords(586, 3).decode(&m, raw("04a415210064"), at)
	if m != (telemetry.Measurements{
		BatteryTemperatureC: telemetry.Sample(18.8, at),
		BatteryV:            telemetry.Sample(54.09, at),
		BatteryPercent:      telemetry.Sample(100., at),
	}) {
		t.Fatal(m)
	}
}

func TestBatteryTemperatureCandidate(t *testing.T) {
	at := time.Unix(10, 0)
	for hex, want := range map[string]float64{"03de": -1, "03e8": 0, "04e3": 25.1} {
		c := sg05lp3Cycle{}
		var m telemetry.Measurements
		c.captureWords(586, 3).decode(&m, raw(hex+"14e90064"), at)
		if m.BatteryTemperatureC != telemetry.Sample(want, at) || m.BatteryV.Value != 53.53 || m.BatteryPercent.Value != 100 {
			t.Fatal(hex, m)
		}
	}
	for _, hex := range []string{"0bb9", "ffff"} {
		if (sg05lp3Cycle{586: {raw(hex), at}}).details().BatteryTemperatureC.Quality != telemetry.Invalid {
			t.Fatal(hex)
		}
	}
}

func TestDetailsPartial(t *testing.T) {
	at := time.Unix(10, 0)
	c := sg05lp3Cycle{650: {raw("0000"), at}, 651: {raw("ffff"), at}, 652: {raw("0001"), at},
		656: {raw("0000"), at.Add(time.Second)}, 657: {raw("0000"), at.Add(time.Second)},
		658: {raw("0001"), at.Add(time.Second)}, 591: {raw("04d2"), at},
		609: {raw("00"), at}, 587: {raw("140000"), at}}
	m := c.details()
	if m != (telemetry.Measurements{PhaseLoadW: [3]telemetry.Reading[float64]{telemetry.Sample(0., at)},
		BatteryA: telemetry.Sample(12.34, at)}) {
		t.Fatal(m)
	}
	delete(c, 656)
	if c.details().PhaseLoadW[0].Quality != telemetry.Unavailable {
		t.Fatal("published a phase from a low word alone")
	}
	c[656] = sg05lp3Payload{raw("0000"), at.Add(-time.Second)}
	if c.details().PhaseLoadW[0].Quality != telemetry.Unavailable {
		t.Fatal("published out-of-order phase words")
	}
}
