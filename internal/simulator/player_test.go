package simulator_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/simulator"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func newPlayer(t *testing.T, name string) *simulator.Player {
	t.Helper()
	p, err := simulator.New(name, telemetry.DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func play(t *testing.T, p *simulator.Player) []telemetry.Snapshot {
	t.Helper()
	var result []telemetry.Snapshot
	p.Play()
	for !p.Done() {
		s, ok, err := p.Tick(t.Context())
		if !ok || (s.Health == telemetry.Lost && !errors.Is(err, simulator.ErrTimeout)) || (s.Health == telemetry.Online && err != nil) {
			t.Fatalf("tick %d: %v %v", s.Sequence, s.Health, err)
		}
		result = append(result, s)
	}
	return result
}

func TestReference(t *testing.T) {
	p := newPlayer(t, "reference")
	got := play(t, p)
	if len(got) != 14 {
		t.Fatalf("got %d frames", len(got))
	}
	changes := map[int]telemetry.Transition{
		2: {From: telemetry.Connected, To: telemetry.GridUnavailable},
		4: {From: telemetry.GridUnavailable, To: telemetry.VoltagePresent},
		6: {From: telemetry.VoltagePresent, To: telemetry.Connected},
	}
	for i, s := range got {
		if s.Source != "SIM:reference" || s.Sequence != uint64(i+1) || s.At.Unix() != int64(i*5) || s.Change != changes[i] {
			t.Fatalf("frame %d: %+v", i, s)
		}
		grid, health, quality := telemetry.Connected, telemetry.Online, telemetry.Valid
		switch i {
		case 0:
			if s.GridImportW != telemetry.Sample(0., s.At) || !s.RelayClosed.Value {
				t.Fatal("expected connected local supply")
			}
		case 1, 2:
			grid = telemetry.GridUnavailable
			if s.DischargeW.Value != 1200 || s.RelayClosed.Value {
				t.Fatal("expected battery supply")
			}
		case 3, 4:
			grid = telemetry.VoltagePresent
			if s.RelayClosed.Value {
				t.Fatal("premature relay closure")
			}
		case 8, 9, 10, 11:
			health = telemetry.Lost
			if s.LoadW.At != got[7].At {
				t.Fatal("failed read refreshed load")
			}
			if i >= 10 {
				grid = telemetry.Unknown
				quality = telemetry.Stale
			}
		case 12, 13:
			if s.LoadW.At != s.At || !s.RelayClosed.Value {
				t.Fatal("missing fresh baseline")
			}
		}
		if s.LoadW.Value != 1200 || s.LoadW.Quality != quality || s.Health != health || s.Grid != grid {
			t.Fatalf("frame %d: %+v", i, s)
		}
	}
	p.Restart()
	if !slices.Equal(got, play(t, p)) {
		t.Fatal("replay differed")
	}
}

func TestControls(t *testing.T) {
	ctx := t.Context()
	p := newPlayer(t, "outage")
	if _, ok, _ := p.Tick(ctx); ok {
		t.Fatal("autoplay")
	}
	first, ok, err := p.Step(ctx)
	if !ok || err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := p.Tick(ctx); ok {
		t.Fatal("step resumed playback")
	}
	p.Play()
	second, _, _ := p.Tick(ctx)
	p.Pause()
	if _, ok, _ := p.Tick(ctx); ok {
		t.Fatal("advanced while paused")
	}
	p.Play()
	third, _, _ := p.Tick(ctx)
	if !p.Done() || third.At.Sub(second.At) != 5*time.Second || third.Change.To != telemetry.GridUnavailable {
		t.Fatal(third)
	}
	if _, ok, err := p.Tick(ctx); ok || err != nil {
		t.Fatal("unexpected extra tick")
	}
	p.Restart()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, ok, err := p.Step(canceled); ok || !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation")
	}
	if s, _, _ := p.Step(ctx); s != first {
		t.Fatal("restart failed")
	}
	p.Step(ctx)
	p.Restart()
	if got := play(t, p); !slices.Equal(got, []telemetry.Snapshot{first, second, third}) {
		t.Fatal("pending evidence survived restart")
	}
	if _, err := simulator.New("", telemetry.DefaultPolicy()); err == nil {
		t.Fatal("implicit simulation")
	}
	if _, err := simulator.New("normal", telemetry.Policy{}); err == nil {
		t.Fatal("invalid policy")
	}
}

func TestScenarios(t *testing.T) {
	names := simulator.Names()
	if len(names) != 15 {
		t.Fatal(names)
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			frames := play(t, newPlayer(t, name))
			if !slices.Equal(frames, play(t, newPlayer(t, name))) {
				t.Fatal("not deterministic")
			}
			for _, s := range frames {
				if s.Health != telemetry.Online {
					continue
				}
				if s.LoadW.Value != s.PhaseLoadW[0].Value+s.PhaseLoadW[1].Value+s.PhaseLoadW[2].Value || s.LoadW.Value+s.ChargeW.Value+s.GridExportW.Value != s.GridImportW.Value+s.DischargeW.Value+s.SolarW.Value || s.BatteryA.Value*s.BatteryV.Value != s.DischargeW.Value-s.ChargeW.Value {
					t.Fatal("unbalanced power", s)
				}
				if !s.RelayClosed.Value && s.GridImportW.Value+s.GridExportW.Value != 0 {
					t.Fatal("exchange through open relay")
				}
			}
			last := frames[len(frames)-1]
			switch name {
			case "partial":
				if frames[3].BatteryPercent.Quality != telemetry.Stale || frames[3].LoadW.Quality != telemetry.Valid || last.BatteryPercent.Quality != telemetry.Valid {
					t.Fatal("partial aging")
				}
			case "timeout":
				if frames[1].Health != telemetry.Lost || frames[1].LoadW.Quality != telemetry.Valid || last.Health != telemetry.Online {
					t.Fatal("short timeout")
				}
			case "phase-loss":
				if last.GridV[1].Value != 0 || last.Grid != telemetry.VoltagePresent {
					t.Fatal(last)
				}
			case "charging":
				if last.BatteryA.Value >= 0 {
					t.Fatal(last)
				}
			case "discharging":
				if last.BatteryA.Value <= 0 {
					t.Fatal(last)
				}
			case "low-battery":
				if last.BatteryPercent.Value >= 10 {
					t.Fatal(last)
				}
			case "solar":
				if frames[2].GridExportW.Value <= 0 {
					t.Fatal("no surplus")
				}
			case "loss":
				if last.Health != telemetry.Lost || last.Grid != telemetry.Unknown {
					t.Fatal(last)
				}
			case "recovery":
				if last.Health != telemetry.Online || last.Change.To != "" {
					t.Fatal(last)
				}
			}
		})
	}
}
