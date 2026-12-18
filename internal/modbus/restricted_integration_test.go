//go:build integration && extension

package modbus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/telemetry"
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
		grid := "connected"
		if seq == "1" {
			grid = "unknown"
		}
		if owner == "" || r.Owner != owner || r.Sequence != seq || r.Source != "LIVE:SG05LP3" || r.Grid != grid || string(r.Transition) != "null" || r.Baseline != (seq == "1") {
			t.Fatalf("#%s: %+v", seq, r)
		}
		want := map[string]any{}
		if seq != "1" {
			if r.Health != "online" {
				t.Fatal(r.Health)
			}
			want = map[string]any{
				"RelayClosed":         true,
				"BatteryTemperatureC": 18.8, "BatteryPercent": 100., "BatteryV": 54.09, "BatteryA": 2.13, "ChargeW": 0., "DischargeW": 113.,
				"LoadW": 332., "PhaseLoadW1": 258., "PhaseLoadW2": 77., "PhaseLoadW3": 0.,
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
			want["GridImportW"] = 283.
			want["GridHz"] = 49.95
			want["GridV1"], want["GridV2"], want["GridV3"] = 221., 220.4, 220.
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

// Recordings contain bit pairs, not the full word. Reconstruct only bits 2/3.
type relayStep struct {
	flags, phases     string
	grid, from, alert string
}

type relayReplay struct {
	ready chan struct{}
	steps []relayStep
}

func (*relayReplay) ID() string { return "LIVE:SG05LP3" }

func (s *relayReplay) Read(ctx context.Context) (telemetry.Measurements, error) {
	select {
	case <-ctx.Done():
		return telemetry.Measurements{}, ctx.Err()
	case <-s.ready:
	}
	if len(s.steps) == 0 {
		<-ctx.Done()
		return telemetry.Measurements{}, ctx.Err()
	}
	step := s.steps[0]
	s.steps = s.steps[1:]
	var m telemetry.Measurements
	start := time.Now().Add(-500 * time.Millisecond)
	data := [...]string{step.flags, step.phases, "0102004d0000014c", "0000000000000000", "04a415210064", "007100d5"}
	for i, b := range sg05lp3Core() {
		b.decode(&m, raw(data[i]), start.Add(time.Duration(i)*100*time.Millisecond))
	}
	return m, nil
}

func TestRestrictedRelayTransitions(t *testing.T) {
	const connected, outage, voltage = "connected", "grid unavailable", "voltage present, disconnected"
	const before, zero = "084208650859", "000000000000"
	t.Run("synthetic voltage before closure", func(t *testing.T) {
		testRelaySteps(t, []relayStep{
			{"000c", before, connected, "", ""},
			{"0008", zero, outage, "", ""},
			{"0008", zero, outage, connected, "outage"},
			{"0008", before, voltage, "", ""},
			{"0008", before, voltage, outage, "voltage"},
			{"000c", before, connected, "", ""},
			{"000c", before, connected, voltage, "reconnected"},
		})
	})
	t.Run("natural loss and restoration with independent GEN changes", func(t *testing.T) {
		// 2026-12-18: compress two recordings, repeating each changed state
		// to model fresh confirmation polls absent from the change-only log.
		const restored, genOn = "084508160855", "082a0829086e"
		testRelaySteps(t, []relayStep{
			{"000c", before, connected, "", ""},
			{"0008", zero, outage, "", ""},
			{"0008", zero, outage, connected, "outage"},
			{"0000", zero, outage, "", ""},
			{"0000", zero, outage, "", ""},
			{"0004", restored, connected, "", ""},
			{"0004", restored, connected, outage, "reconnected"},
			{"000c", genOn, connected, "", ""},
			{"000c", genOn, connected, "", ""},
		})
	})
}

func testRelaySteps(t *testing.T, steps []relayStep) {
	t.Helper()
	bin := buildCLI(t)
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	compare, finish := startConsumer(t, b)
	watch := busCommand(b, bin, "watch", "--json", "--count", strconv.Itoa(len(steps)+1))
	stream := jsonStream(t, watch)
	var absent cliRecord
	integrationOK(t, stream.Decode(&absent))
	compare(absent, "")
	src := &relayReplay{ready: make(chan struct{}), steps: steps}
	svc, err := daemon.NewPacedReplay(restrictedSG05LP3{candidate: src})
	integrationOK(t, err)
	stop := servePolling(t, b, svc)
	for i, want := range append([]relayStep{{grid: "unknown"}}, steps...) {
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		var change *struct {
			From, To string
			Live     bool
		}
		integrationOK(t, json.Unmarshal(r.Transition, &change))
		if r.Grid != want.grid || r.Source != "LIVE:SG05LP3" || (change != nil) != (want.alert != "") ||
			change != nil && (!change.Live || change.From != want.from || change.To != want.grid) {
			t.Fatalf("step %d: %s %s", i, r.Grid, r.Transition)
		}
		if i > 0 && r.Measurements["RelayClosed"].Value != (want.grid == "connected") {
			t.Fatal(i, r.Measurements["RelayClosed"])
		}
		compare(r, want.alert)
		if i == 0 {
			close(src.ready)
		}
	}
	integrationOK(t, watch.Wait())
	finish()
	stop()
}
