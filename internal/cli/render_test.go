package cli

import (
	"encoding/json"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"sdyachok.dev/deye-monitor/internal/client"
	"sdyachok.dev/deye-monitor/internal/protocol"
)

func TestOptionalBatteryTemperature(t *testing.T) {
	e := renderFixture()
	if strings.Contains(rendered(t, e, false, true, false), "Temperature") {
		t.Fatal("temperature without daemon evidence")
	}
	e.Snapshot.Values["BatteryTemperatureC"] = protocol.Number{Quality: "valid", AtMS: 20000, Value: -1.2}
	if text := rendered(t, e, false, true, false); !strings.Contains(text, "Temperature: -1.2 °C (valid, age 0 ms)") {
		t.Fatal(text)
	}
}

func renderFixture() client.Event {
	return client.Event{Type: "snapshot", Owner: ":1.42", Snapshot: protocol.Snapshot{
		Source: "SIM:reference", Sequence: "18446744073709551615", PublishedMS: 1800000000000,
		AtMS: 20000, Health: "communication lost", Grid: "unknown",
		Relay: protocol.Relay{Quality: "valid", AtMS: 20000, Value: false},
		Values: map[string]protocol.Number{
			"LoadW":          {Quality: "valid", AtMS: 0, Value: 0},
			"BatteryPercent": {Quality: "stale", AtMS: 5000, Value: 83.25},
			"GridV1":         {Quality: "valid", AtMS: 20000, Value: 231.123456789},
			"GridV2":         {Quality: "invalid", AtMS: 19000, Value: math.NaN()},
			"GridV3":         {Quality: "unavailable", AtMS: -1, Value: 999},
			"GridHz":         {Quality: "valid", AtMS: 20000, Value: 50},
			"BatteryA":       {Quality: "valid", AtMS: 20000, Value: -2.5},
		},
	}}
}

func rendered(t *testing.T, e client.Event, watch, verbose, asJSON bool) string {
	t.Helper()
	var out strings.Builder
	if err := render(&out, e, watch, verbose, asJSON); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.HasSuffix(text, "\n") || strings.Contains(text, "\x1b") {
		t.Fatalf("unexpected record framing: %q", text)
	}
	if !verbose && strings.Count(text, "\n") != 1 {
		t.Fatalf("expected one line: %q", text)
	}
	return text
}

func renderRecord(t *testing.T, e client.Event, watch bool) map[string]any {
	t.Helper()
	var record map[string]any
	if err := json.Unmarshal([]byte(rendered(t, e, watch, false, true)), &record); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestPollLatency(t *testing.T) {
	e := renderFixture()
	e.Snapshot.Source = "MODBUS-TCP"
	e.Snapshot.AtMS = 1800000000000
	e.Snapshot.Values["LoadW"] = protocol.Number{Quality: "valid", AtMS: e.Snapshot.AtMS - 30}
	for _, verbose := range []bool{true, false} {
		text := rendered(t, e, false, verbose, false)
		if strings.Contains(text, "retained") || !strings.Contains(text, "age 30 ms") {
			t.Fatal(text)
		}
	}
}

func TestRenderQuality(t *testing.T) {
	e := renderFixture()
	compact := rendered(t, e, false, false, false)
	if compact != "SIM:reference | load: 0 W (retained, age 20000 ms) | grid: unknown | SOC: - (stale) | health: communication lost\n" {
		t.Fatal(compact)
	}
	verbose := rendered(t, e, true, true, false)
	for _, want := range []string{
		"SIM:reference #18446744073709551615", "Owner: :1.42", "Published: 1800000000000 ms", "Evaluated: 20000 ms",
		"Load:\n  Total: 0 W (valid, retained, age 20000 ms)", "Grid:\n  Relay: open (valid, age 0 ms)",
		"L1: 231.12 V", "L2: - (invalid, age 1000 ms)", "L3: - (unavailable, age -)", "Frequency: 50 Hz",
		"Battery:\n  SOC: 83.25% (stale, historical, age 15000 ms)", "Current: -2.5 A", "Solar:\n  Generation:",
	} {
		if !strings.Contains(verbose, want) {
			t.Errorf("missing %q in %s", want, verbose)
		}
	}
	e.Snapshot.Relay = protocol.Relay{Quality: "stale", AtMS: 0, Value: true}
	e.Snapshot.Values["BatteryA"] = protocol.Number{Quality: "valid", AtMS: 20000, Value: 2.5}
	verbose = rendered(t, e, false, true, false)
	if !strings.Contains(verbose, "Relay: closed (stale, historical") || !strings.Contains(verbose, "Current: +2.5 A") {
		t.Fatal(verbose)
	}
}

func TestRenderMissingPhases(t *testing.T) {
	e := renderFixture()
	e.Snapshot.Health, e.Snapshot.Grid = "online", "voltage present, disconnected"
	at := e.Snapshot.AtMS
	e.Snapshot.Values["GridV2"] = protocol.Number{Quality: "valid", AtMS: at, Value: 0}
	compact := rendered(t, e, false, false, false)
	jsonBefore := rendered(t, e, false, false, true)
	if strings.Contains(rendered(t, e, false, true, false), "Missing phases") {
		t.Fatal("inferred phase loss without a mask")
	}
	for mask, want := range map[float64]string{2: "L2", 5: "L1, L3", 6: "L2, L3"} {
		e.Snapshot.Values["MissingPhaseMask"] = protocol.Number{Quality: "valid", AtMS: at, Value: mask}
		for _, watch := range []bool{false, true} {
			if text := rendered(t, e, watch, true, false); !strings.Contains(text, "Missing phases: "+want+"\n") {
				t.Error(text)
			}
		}
		if rendered(t, e, false, false, false) != compact || rendered(t, e, false, false, true) != jsonBefore {
			t.Fatal("mask changed compact or JSON output")
		}
	}
	for _, n := range []protocol.Number{
		{Quality: "stale", AtMS: at, Value: 2}, {Quality: "valid", AtMS: at - 1, Value: 2},
		{Quality: "valid", AtMS: at, Value: 0}, {Quality: "valid", AtMS: at, Value: 7},
		{Quality: "valid", AtMS: at, Value: 1.5},
	} {
		e.Snapshot.Values["MissingPhaseMask"] = n
		if strings.Contains(rendered(t, e, false, true, false), "Missing phases") {
			t.Errorf("displayed invalid mask %+v", n)
		}
	}
}

func TestRenderSchema(t *testing.T) {
	e := renderFixture()
	e.Baseline = true
	record := renderRecord(t, e, true)
	values := record["measurements"].(map[string]any)
	delete(record, "measurements")
	want := map[string]any{
		"type": "snapshot", "schema": 1.0, "owner": ":1.42", "source": "SIM:reference",
		"sequence": "18446744073709551615", "published_ms": 1800000000000.0, "evaluated_ms": 20000.0,
		"health": "communication lost", "grid": "unknown", "baseline": true, "transition": nil,
	}
	if !reflect.DeepEqual(record, want) {
		t.Fatalf("snapshot: %#v", record)
	}
	units := map[string]string{
		"LoadW": "W", "PhaseLoadW1": "W", "PhaseLoadW2": "W", "PhaseLoadW3": "W",
		"RelayClosed": "bool", "GridImportW": "W", "GridExportW": "W", "GridHz": "Hz",
		"GridV1": "V", "GridV2": "V", "GridV3": "V", "BatteryPercent": "%", "BatteryV": "V",
		"BatteryA": "A", "ChargeW": "W", "DischargeW": "W", "SolarW": "W",
	}
	if len(values) != len(units) {
		t.Fatalf("measurements: %#v", values)
	}
	for key, unit := range units {
		m := values[key].(map[string]any)
		if len(m) != 4 || m["unit"] != unit {
			t.Errorf("%s: %#v", key, m)
		}
	}
	for key, expected := range map[string]struct {
		value, observed any
		quality         string
	}{
		"LoadW":          {0.0, 0.0, "valid"},
		"RelayClosed":    {false, 20000.0, "valid"},
		"BatteryPercent": {83.25, 5000.0, "stale"},
		"GridV1":         {231.123456789, 20000.0, "valid"},
		"GridV2":         {nil, 19000.0, "invalid"},
		"GridV3":         {nil, nil, "unavailable"},
	} {
		want := map[string]any{"value": expected.value, "observed_ms": expected.observed, "quality": expected.quality, "unit": units[key]}
		if !reflect.DeepEqual(values[key], want) {
			t.Errorf("%s: %#v", key, values[key])
		}
	}
}

func TestRenderWaiting(t *testing.T) {
	e := client.Event{Type: "snapshot", Baseline: true, Snapshot: protocol.Snapshot{
		Source: "SIM:normal", Sequence: "1", AtMS: -1, Grid: "unknown",
		Relay: protocol.Relay{Quality: "unavailable", AtMS: -1, Value: true},
	}}
	text := rendered(t, e, true, true, false)
	if !strings.Contains(text, "#1 (baseline)") || !strings.Contains(text, "waiting") || strings.Contains(text, "closed") {
		t.Fatal(text)
	}
	r := renderRecord(t, e, true)
	if r["evaluated_ms"] != nil || r["health"] != "" || r["grid"] != "unknown" {
		t.Fatal(r)
	}
	for key, value := range r["measurements"].(map[string]any) {
		m := value.(map[string]any)
		if m["value"] != nil || m["observed_ms"] != nil || m["quality"] != "unavailable" {
			t.Errorf("%s: %#v", key, m)
		}
	}
}

func TestRenderTransition(t *testing.T) {
	e := renderFixture()
	e.Snapshot.From, e.Snapshot.To = "connected", "grid unavailable"
	for _, tc := range []struct{ watch, baseline, live, confirmed bool }{
		{false, false, false, false}, {true, true, true, false},
		{true, false, false, false}, {true, false, true, true},
	} {
		e.Baseline, e.Live = tc.baseline, tc.live
		text := rendered(t, e, tc.watch, false, false)
		if strings.Contains(text, "confirmed:") != tc.confirmed || strings.Contains(text, "historical transition:") == tc.confirmed {
			t.Fatal(text)
		}
		want := map[string]any{"from": "connected", "to": "grid unavailable", "live": tc.confirmed}
		if got := renderRecord(t, e, tc.watch)["transition"]; !reflect.DeepEqual(got, want) {
			t.Fatalf("transition: %#v", got)
		}
	}
	e.Snapshot.To = ""
	if renderRecord(t, e, true)["transition"] != nil || strings.Contains(rendered(t, e, true, false, false), "confirmed") {
		t.Fatal("partial transition rendered")
	}
}

func TestRenderLifecycle(t *testing.T) {
	for kind, message := range map[string]string{
		"service_unavailable": "Monitoring service unavailable", "bus_unavailable": "Session bus unavailable",
		"resync": "Resynchronizing with monitoring service",
	} {
		e := renderFixture()
		e.Type = kind
		if got := rendered(t, e, true, false, false); got != message+"\n" {
			t.Fatal(got)
		}
		if got := renderRecord(t, e, true); !reflect.DeepEqual(got, map[string]any{"type": kind, "schema": 1.0}) {
			t.Fatal(got)
		}
	}
}

type renderFailure struct{}

func (renderFailure) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestRenderWriteError(t *testing.T) {
	for _, e := range []client.Event{renderFixture(), {Type: "resync"}} {
		for _, asJSON := range []bool{false, true} {
			if err := render(renderFailure{}, e, true, false, asJSON); err != io.ErrClosedPipe {
				t.Fatalf("%s json=%t: %v", e.Type, asJSON, err)
			}
		}
	}
}

func TestGridAndHealth(t *testing.T) {
	for _, grid := range []string{"connected", "grid unavailable", "voltage present, disconnected", "disconnected, cause unknown", "unknown"} {
		for _, health := range []string{"online", "communication lost"} {
			e := client.Event{Type: "snapshot", Snapshot: protocol.Snapshot{Source: "fixture", Grid: grid, Health: health, Values: map[string]protocol.Number{"LoadW": {Quality: "valid", Value: 1200}, "BatteryPercent": {Quality: "valid", Value: 65}}}}
			want := "fixture | load: 1200 W | grid: " + strings.TrimPrefix(grid, "grid ") + " | SOC: 65% | health: " + health + "\n"
			if got := rendered(t, e, false, false, false); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	}
}
