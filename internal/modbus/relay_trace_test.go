package modbus

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestPassiveRelayRecording(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		var steps []exchangeStep
		calls := 0
		s := offlineRecording(t, func(ctx context.Context, network, address string) (net.Conn, error) {
			calls++
			return scriptedDial(t, steps)(ctx, network, address)
		}, &out).(restrictedSG05LP3)
		for i, tc := range []struct {
			plan         []exchangeStep
			flags, event string
			grid, gen    bool
		}{
			{coreSteps, "000d", "baseline", true, true},
			{gridSteps, "018d", "", true, true}, // dry contacts only
			{coreSteps, "0005", "change", true, false},
			{gridSteps, "0001", "change", false, false},
			{coreSteps, "ffff", "invalid_flags", false, false},
			{gridSteps, "0009", "baseline", false, true},
			{coreSteps, "000d", "read_gap", false, false},
			{coreSteps, "000d", "baseline", true, true},
			{gridSteps, "0001", "clock_gap", false, false},
			{coreSteps, "0001", "baseline", false, false},
		} {
			steps = append([]exchangeStep(nil), tc.plan...)
			steps[0].reply = "000100000005010302" + tc.flags
			if tc.event == "read_gap" {
				steps = steps[:2]
				steps[1].reply = "000200000003018302"
			}
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			m, err := s.Read(ctx)
			cancel()
			wantRelay := telemetry.Sample(tc.grid, start)
			switch tc.event {
			case "read_gap":
				wantRelay = telemetry.Reading[bool]{}
			case "invalid_flags":
				wantRelay.Quality = telemetry.Invalid
			}
			if (err != nil) != (tc.event == "read_gap") || calls != i+1 || out.Len() != 0 || m.RelayClosed != wantRelay {
				t.Fatalf("cycle %d: calls=%d relay=%v trace=%s err=%v", i, calls, m.RelayClosed, out.String(), err)
			}
			if tc.event == "clock_gap" {
				s.ResetAcquisition()
			} else {
				s.CommitAcquisition()
			}
			if tc.event == "" {
				if out.Len() != 0 {
					t.Fatal(out.String())
				}
			} else {
				var e relayEvent
				if err := json.Unmarshal(out.Bytes(), &e); err != nil || e.Event != tc.event || e.At.IsZero() || bytes.Contains(out.Bytes(), []byte("10.0.0.1")) {
					t.Fatal(i, err, out.String())
				}
				if tc.event == "baseline" || tc.event == "change" {
					want := relaySample{tc.grid, tc.gen, start.Add(time.Second).UTC(), [3]float64{207.8, 213.6, 212.9}}
					if e.At != start.UTC() || e.Sample == nil || *e.Sample != want {
						t.Fatal(i, out.String())
					}
				} else if e.Sample != nil {
					t.Fatal("gap with invented readings", out.String())
				}
				out.Reset()
			}
			time.Sleep(time.Until(start.Add(10 * time.Second)))
		}
	})
}

func TestRelayRecordingLimits(t *testing.T) {
	var out bytes.Buffer
	r := newRelayTrace(&out)
	r.remaining = 1
	r.reset("clock_gap")
	r.reset("read_gap")
	if bytes.Count(out.Bytes(), []byte("\n")) != 1 {
		t.Fatal(out.String())
	}
	reader, writer := io.Pipe()
	reader.Close()
	r = newRelayTrace(writer)
	r.reset("clock_gap")
	if r.remaining != 0 {
		t.Fatal("recorder still active after write failure")
	}
}
