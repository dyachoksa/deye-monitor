package modbus

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Handwritten FC03 frames, including transaction order. Combining the
// independent restoration and import payloads here is a synthetic timeline.
type exchangeStep struct{ request, reply string }

var coreSteps = []exchangeStep{
	{"000100000006010302280001", "000100000005010302000d"},
	{"000200000006010302560003", "000200000009010306081e08580851"},
	{"0003000000060103028a0004", "00030000000b010308006400c8015e028a"},
	{"000400000006010302900004", "00040000000b0103080000000000000000"},
	{"0005000000060103024a0003", "00050000000901030604a41400005c"},
	{"0006000000060103024e0002", "000600000007010304f612ec9b"},
}

var gridSteps = []exchangeStep{
	coreSteps[0], coreSteps[1],
	{"000300000006010302b20001", "0003000000050103020000"},
	{"000400000006010302710001", "0004000000050103020ab6"},
	{"000500000006010302b20001", "0005000000050103020000"},
	{"000600000006010302610001", "0006000000050103021383"},
}

func scriptedDial(t *testing.T, steps []exchangeStep) dialFunc {
	return pipeDial(t, steps, true)
}

func pipeDial(t *testing.T, steps []exchangeStep, exactClock bool) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		deadline, ok := ctx.Deadline()
		if network != "tcp" || address != local || !ok || time.Until(deadline) > 3*time.Second {
			t.Error("unexpected dial or deadline")
			return nil, errors.New("unexpected dial or deadline")
		}
		conn, peer := net.Pipe()
		start := time.Now()
		go func() {
			defer peer.Close()
			for i, step := range steps {
				var req [12]byte
				_, err := io.ReadFull(peer, req[:])
				elapsed, earliest := time.Since(start), time.Duration(i)*time.Second
				if err != nil || !bytes.Equal(req[:], raw(step.request)) || elapsed < earliest || exactClock && elapsed != earliest {
					t.Errorf("request %d at %v: %x, want %s: %v", i, elapsed, req, step.request, err)
					return
				}
				if step.reply == "" {
					break
				} // hold the response until timeout or cancellation
				if _, err := peer.Write(raw(step.reply)); err != nil {
					t.Error(err)
					return
				}
			}
			if n, err := peer.Read(make([]byte, 1)); n != 0 || err != io.EOF {
				t.Errorf("expected close, got %d bytes, %v", n, err)
			}
		}()
		return conn, nil
	}
}

func TestSG05LP3PacedService(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		brokenLoad := append([]exchangeStep(nil), coreSteps[:4]...)
		brokenLoad[3].reply = "000400000003018302"
		tornGrid := append([]exchangeStep(nil), gridSteps...)
		tornGrid[4].reply = "0005000000050103020001"
		brokenPhases := append([]exchangeStep(nil), coreSteps[:2]...)
		brokenPhases[1].reply = "000200000003018302"
		plans := [][]exchangeStep{coreSteps, gridSteps, brokenLoad, coreSteps, tornGrid, brokenPhases, coreSteps, gridSteps}
		attempts := 0
		src := newSG05LP3Fixture(func(ctx context.Context, network, address string) (net.Conn, error) {
			if attempts >= len(plans) {
				t.Fatal("extra acquisition")
			}
			steps := plans[attempts]
			attempts++
			return scriptedDial(t, steps)(ctx, network, address)
		})
		svc, err := daemon.NewPacedPolling(restrictedSG05LP3{candidate: src})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		at := func(sec int) time.Time { return start.Add(time.Duration(sec) * time.Second) }
		err = svc.Run(ctx, func(pub daemon.Publication) error {
			slot := int(pub.Sequence) - 2
			f := pub.Frame
			if f.At != at([]int{5, 15, 23, 35, 45, 51, 60, 75, 85}[slot]) || f.Change.To != "" || f.Source != src.ID() || f.GridExportW.Quality != telemetry.Unavailable || f.SolarW.Quality != telemetry.Unavailable {
				t.Fatal(slot, f)
			}
			if slot == 5 || slot == 6 {
				if attempts != 6 || f.Health != telemetry.Lost || f.RelayClosed != telemetry.Sample(true, at(40)) || f.Grid != telemetry.Connected || f.GridV[0].At != at(41) {
					t.Fatal(slot, attempts, f)
				}
				return nil
			}
			if f.Health != telemetry.Online || f.Grid != telemetry.Connected || f.RelayClosed != telemetry.Sample(true, at(slot*10)) || f.GridV[0] != telemetry.Sample(207.8, at(slot*10+1)) {
				t.Fatal(slot, f)
			}
			coreStart := []int{0, 0, 0, 30, 30, 0, 0, 70, 70}[slot]
			if f.LoadW != telemetry.Sample(650., at(coreStart+2)) || f.BatteryPercent != telemetry.Sample(92., at(coreStart+4)) || f.ChargeW != telemetry.Sample(2542., at(coreStart+5)) {
				t.Fatal(slot, f)
			}
			switch slot {
			case 0:
				if f.GridImportW.Quality != telemetry.Unavailable {
					t.Fatal(f.GridImportW)
				}
			case 1, 2, 3:
				if f.GridImportW != telemetry.Sample(2742., at(12)) {
					t.Fatal(slot, f.GridImportW)
				}
			case 4, 7:
				if f.GridImportW.Quality != telemetry.Stale || f.GridImportW.At != at(12) {
					t.Fatal(slot, f.GridImportW)
				}
			case 8:
				if attempts != len(plans) || f.GridImportW != telemetry.Sample(2742., at(82)) {
					t.Fatal(slot, attempts, f)
				}
				cancel()
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestRestrictedSG05LP3Recovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		at := func(sec int) time.Time { return start.Add(time.Duration(sec) * time.Second) }
		timeout := []exchangeStep{{request: coreSteps[0].request}}
		plans := []struct {
			sec   int
			steps []exchangeStep
		}{
			{0, coreSteps}, {10, gridSteps}, {20, coreSteps},
			{62, coreSteps}, {72, gridSteps},
			{82, timeout}, {102, coreSteps}, {112, gridSteps},
		}
		calls := 0
		src := offlineLive(t, func(ctx context.Context, network, address string) (net.Conn, error) {
			if calls >= len(plans) || time.Now() != at(plans[calls].sec) {
				t.Fatalf("unexpected dial %d at %v", calls+1, time.Since(start))
			}
			plan := plans[calls]
			calls++
			return scriptedDial(t, plan.steps)(ctx, network, address)
		})
		svc, err := daemon.NewPacedPolling(src)
		if err != nil {
			t.Fatal(err)
		}
		err = svc.Run(ctx, func(pub daemon.Publication) error {
			f := pub.Frame
			i := int(pub.Sequence) - 2
			if i < 0 || i >= 9 || pub.Published != at([]int{5, 15, 25, 67, 77, 85, 92, 107, 117}[i]) {
				t.Fatalf("unexpected publication %d at %v", pub.Sequence, time.Since(start))
			}
			relay := telemetry.Sample(true, at([]int{0, 10, 20, 62, 72, 72, 72, 102, 112}[i]))
			if f.Source != src.ID() || f.Grid != telemetry.Connected || f.RelayClosed != relay || f.Change != (telemetry.Transition{}) {
				t.Fatal(i, f)
			}
			health := telemetry.Online
			if i == 5 || i == 6 {
				health = telemetry.Lost
			}
			load := telemetry.Sample(650., at([]int{2, 2, 22, 64, 64, 64, 64, 104, 104}[i]))
			var gridImport telemetry.Reading[float64]
			switch i {
			case 1, 2:
				gridImport = telemetry.Sample(2742., at(12))
			case 4, 5, 6, 7:
				gridImport = telemetry.Sample(2742., at(74))
				if i == 7 {
					gridImport.Quality = telemetry.Stale
				}
			case 8:
				gridImport = telemetry.Sample(2742., at(114))
			}
			var frequency telemetry.Reading[float64]
			switch i {
			case 1, 2:
				frequency = telemetry.Sample(49.95, at(15))
			case 4, 5, 6, 7:
				frequency = telemetry.Sample(49.95, at(77))
				if i == 7 {
					frequency.Quality = telemetry.Stale
				}
			case 8:
				frequency = telemetry.Sample(49.95, at(117))
			}
			if f.GridHz != frequency || f.PhaseLoadW[2] != telemetry.Sample(350., load.At) ||
				f.BatteryTemperatureC != telemetry.Sample(18.8, load.At.Add(2*time.Second)) ||
				f.BatteryV != telemetry.Sample(51.2, load.At.Add(2*time.Second)) ||
				f.BatteryA != telemetry.Sample(-49.65, load.At.Add(3*time.Second)) {
				t.Fatal(i, f.GridHz, f.PhaseLoadW, f.BatteryTemperatureC, f.BatteryV, f.BatteryA)
			}
			if f.Health != health || f.LoadW != load || f.GridImportW != gridImport {
				t.Fatal(i, f.Health, f.LoadW, f.GridImportW)
			}
			if i == 2 {
				// Block between acquisitions, not inside a network deadline.
				time.Sleep(35 * time.Second)
			}
			if i == 8 {
				cancel()
			}
			return nil
		})
		if err != nil || calls != len(plans) {
			t.Fatal(err, calls)
		}
	})
}

func TestSG05LP3PacedBoundary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		src := newSG05LP3Fixture(func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("unexpected dial")
			return nil, nil
		})
		if _, err := src.Read(context.Background()); err == nil {
			t.Fatal("missing deadline accepted")
		}
		src.address = "192.0.2.1:502"
		if _, err := src.Read(ctx); err == nil {
			t.Fatal("non-loopback endpoint accepted")
		}
		src.address = local
		src.dial = func(dialCtx context.Context, _, _ string) (net.Conn, error) {
			<-dialCtx.Done()
			return nil, dialCtx.Err()
		}
		start := time.Now()
		if _, err := src.Read(ctx); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 3*time.Second {
			t.Fatal("dial escaped three-second cap", err, time.Since(start))
		}
		for _, tc := range []struct {
			age   time.Duration
			steps []exchangeStep
		}{
			{10*time.Second - time.Millisecond, gridSteps},
			{20 * time.Second, coreSteps},
			{-time.Second, coreSteps},
		} {
			start := time.Now()
			src.lastCore = start.Add(-tc.age)
			src.dial = scriptedDial(t, tc.steps)
			m, err := src.Read(ctx)
			if err != nil || m.RelayClosed != telemetry.Sample(true, start) {
				t.Fatal(tc.age, m.RelayClosed, err)
			}
		}
	})
}

func TestSG05LP3PacedLimits(t *testing.T) {
	for _, tc := range []struct {
		name     string
		requests int
		elapsed  time.Duration
		canceled bool
	}{
		{"first timeout", 1, 3 * time.Second, false},
		{"shared deadline", 6, 8 * time.Second, false},
		{"cancel while pacing", 2, 1500 * time.Millisecond, true},
		{"cancel during reply", 3, 2500 * time.Millisecond, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				steps := append([]exchangeStep(nil), coreSteps[:tc.requests]...)
				if tc.name != "cancel while pacing" {
					steps[len(steps)-1].reply = ""
				}
				src := newSG05LP3Fixture(func(ctx context.Context, network, address string) (net.Conn, error) {
					if tc.requests == 6 {
						// Leave only 2.5 s for the last request, not its full 3 s cap.
						time.Sleep(500 * time.Millisecond)
					}
					return scriptedDial(t, steps)(ctx, network, address)
				})
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				if tc.canceled {
					time.AfterFunc(tc.elapsed, cancel)
				}
				start := time.Now()
				m, err := src.Read(ctx)
				if time.Since(start) != tc.elapsed || !src.lastCore.IsZero() {
					t.Fatal(time.Since(start), src.lastCore)
				}
				if tc.requests == 6 {
					if err != nil || m.LoadW.Value != 650 || m.BatteryPercent.Value != 92 || m.ChargeW.Quality != telemetry.Unavailable {
						t.Fatal(m, err)
					}
				} else if err == nil || (m != telemetry.Measurements{}) || tc.canceled && !errors.Is(err, context.Canceled) {
					t.Fatal(m, err)
				}
			})
		})
	}
}
