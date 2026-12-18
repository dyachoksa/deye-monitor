//go:build integration && extension

package modbus

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"reflect"
	"sync/atomic"
	"testing"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

// Combine separate detail and alternating samples on a synthetic timeline
// with actual FC03 framing and pacing, but no device socket or notification delivery.
func TestRestrictedSG05LP3Clients(t *testing.T) {
	bin := buildCLI(t)
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	compare, finish := startConsumer(t, b)
	watch := busCommand(b, bin, "watch", "--json")
	stream := jsonStream(t, watch)
	absent := func() {
		t.Helper()
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		if r.Type != "service_unavailable" || r.Owner != "" || r.Measurements != nil {
			t.Fatal(r)
		}
		compare(r, "")
	}
	absent()
	core := append([]exchangeStep(nil), coreSteps...)
	core[1].reply = "00020000000901030608a308a00886"
	core[2].reply = "00030000000b0103080102004d0000014c"
	core[4].reply = "00050000000901030604a415210064"
	core[5].reply = "000600000007010304007100d5"
	exchange := append([]exchangeStep(nil), gridSteps...)
	exchange[1].reply = "00020000000901030608a2089c0898"
	exchange[3].reply = "000400000005010302011b"
	var calls atomic.Int32
	var trace bytes.Buffer
	fixture := offlineRecording(t, func(ctx context.Context, network, address string) (net.Conn, error) {
		var steps []exchangeStep
		switch calls.Add(1) {
		case 1:
			steps = core
		case 2:
			steps = exchange
		default:
			return nil, errors.New("unexpected acquisition")
		}
		return pipeDial(t, steps, false)(ctx, network, address)
	}, &trace)
	svc, err := daemon.NewPacedPolling(fixture)
	integrationOK(t, err)
	stop := servePolling(t, b, svc)
	var owner string
	var first cliRecord
	for _, seq := range []string{"1", "2", "3"} {
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		if seq == "1" {
			owner = r.Owner
		}
		if owner == "" || r.Owner != owner || r.Sequence != seq || r.Source != "LIVE:SG05LP3" || r.Grid != "unknown" || string(r.Transition) != "null" || r.Baseline != (seq == "1") {
			t.Fatalf("#%s: %+v", seq, r)
		}
		want := map[string]float64{}
		if seq != "1" {
			if r.Health != "online" {
				t.Fatal(r.Health)
			}
			want = map[string]float64{
				"BatteryTemperatureC": 18.8, "BatteryPercent": 100, "BatteryV": 54.09, "BatteryA": 2.13, "ChargeW": 0, "DischargeW": 113,
				"LoadW": 332, "PhaseLoadW1": 258, "PhaseLoadW2": 77, "PhaseLoadW3": 0,
				"GridV1": 221.1, "GridV2": 220.8, "GridV3": 218.2,
			}
		}
		if seq == "2" {
			for _, key := range []string{"BatteryV", "BatteryPercent"} {
				if !reflect.DeepEqual(r.Measurements[key].Observed, r.Measurements["BatteryTemperatureC"].Observed) {
					t.Fatalf("%s and temperature did not share a receipt", key)
				}
			}
			first = r
		}
		if seq == "3" {
			want["GridImportW"] = 283
			want["GridHz"] = 49.95
			want["GridV1"], want["GridV2"], want["GridV3"] = 221, 220.4, 220
			for _, field := range []string{"LoadW", "PhaseLoadW1", "PhaseLoadW2", "PhaseLoadW3", "BatteryPercent", "BatteryTemperatureC", "BatteryV", "BatteryA", "ChargeW", "DischargeW"} {
				if !reflect.DeepEqual(first.Measurements[field], r.Measurements[field]) {
					t.Fatalf("exchange refreshed %s", field)
				}
			}
		}
		for name, value := range want {
			m := r.Measurements[name]
			if m.Value != value || m.Quality != "valid" || m.Observed == nil {
				t.Fatalf("#%s %s: %+v, want %v", seq, name, m, value)
			}
		}
		for name, m := range r.Measurements {
			if _, ok := want[name]; !ok && (m.Quality != "unavailable" || m.Value != nil || m.Observed != nil) {
				t.Fatalf("#%s leaked %s: %+v", seq, name, m)
			}
		}
		compare(r, "")
	}
	stop()
	absent()
	if bytes.Count(trace.Bytes(), []byte("\n")) != 1 || !bytes.Contains(trace.Bytes(), []byte(`"event":"baseline"`)) {
		t.Fatal(trace.String())
	}
	if calls.Load() != 2 {
		t.Fatal("unexpected acquisition count", calls.Load())
	}
	integrationOK(t, watch.Process.Signal(os.Interrupt))
	integrationOK(t, watch.Wait())
	finish()
}
