//go:build integration && extension

package modbus

import (
	"context"
	"testing"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/telemetry"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

type detailReplay struct{ t *testing.T }

func (detailReplay) ID() string { return "SIM:sg05lp3-details" }

func (s detailReplay) Read(ctx context.Context) (telemetry.Measurements, error) {
	m := readDetails(s.t, ctx, false)
	// Synthetic temperature only; the hardware comparison did not read 586.
	c := sg05lp3Cycle{586: {raw("04e3"), m.BatteryV.At}}
	m.BatteryTemperatureC = c.details().BatteryTemperatureC
	return m, nil
}

func TestSG05LP3DetailClients(t *testing.T) {
	bin := buildCLI(t)
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	compare, finish := startConsumer(t, b)
	watch := busCommand(b, bin, "watch", "--json", "--count", "2")
	stream := jsonStream(t, watch)
	next := func() cliRecord {
		t.Helper()
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		compare(r, "")
		return r
	}
	if r := next(); r.Type != "service_unavailable" {
		t.Fatal(r)
	}
	src := restrictedSG05LP3{candidate: detailReplay{t}}
	svc, err := daemon.NewPacedPolling(src)
	integrationOK(t, err)
	stop := servePolling(t, b, svc)
	initial := next()
	r := next()
	if !initial.Baseline || initial.Sequence != "1" || r.Owner != initial.Owner || r.Sequence != "2" ||
		r.Source != src.ID() || r.Health != "online" || r.Grid != "unknown" || string(r.Transition) != "null" {
		t.Fatal(initial, r)
	}
	for key, want := range map[string]float64{"PhaseLoadW1": 100, "PhaseLoadW2": 200, "PhaseLoadW3": 350,
		"LoadW": 650, "BatteryTemperatureC": 25.1, "GridHz": 49.99, "BatteryV": 51.2, "BatteryA": -10, "ChargeW": 512} {
		if m := r.Measurements[key]; m.Quality != "valid" || m.Value != want || m.Observed == nil {
			t.Fatalf("%s: %+v, want %v", key, m, want)
		}
	}
	for _, key := range []string{"RelayClosed", "GridExportW", "SolarW"} {
		if m := r.Measurements[key]; m.Quality != "unavailable" || m.Value != nil {
			t.Fatalf("unexpected %s: %+v", key, m)
		}
	}
	integrationOK(t, watch.Wait())
	finish()
	stop()
}
