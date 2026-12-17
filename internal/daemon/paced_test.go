package daemon

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestPacedPolling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var attempts int
		service, err := NewPacedPolling(fixture(func(read context.Context) (telemetry.Measurements, error) {
			attempts++
			deadline, ok := read.Deadline()
			if !ok || time.Until(deadline) != 8*time.Second {
				t.Fatal("unexpected acquisition budget", deadline)
			}
			// Two failures leave one, then three aging slots before retry.
			if attempts == 3 || attempts == 4 {
				<-read.Done()
				return telemetry.Measurements{}, read.Err()
			}
			m := gridSample(attempts < 5)
			time.Sleep(5070 * time.Millisecond)
			return m, read.Err()
		}))
		if err != nil {
			t.Fatal(err)
		}
		if err := service.Run(ctx, func(p Publication) error {
			slot := int(p.Sequence) - 2
			wantAttempts := []int{1, 2, 3, 3, 4, 4, 4, 4, 5, 6}
			if attempts != wantAttempts[slot] || p.Frame.Change.To != "" {
				t.Fatalf("slot %d: attempts=%d change=%v", slot, attempts, p.Frame.Change)
			}
			elapsed := time.Duration(slot) * 10 * time.Second
			health, grid := telemetry.Online, telemetry.Connected
			switch slot {
			case 0, 1, 8, 9:
				elapsed += 5070 * time.Millisecond
				if slot >= 8 {
					grid = telemetry.GridUnavailable
				}
			default:
				health = telemetry.Lost
				if slot == 2 || slot == 4 {
					elapsed += 8 * time.Second
				}
				if slot >= 4 {
					grid = telemetry.Unknown
					if p.Frame.RelayClosed.Quality != telemetry.Stale {
						t.Fatal("retained fresh relay", slot)
					}
				}
			}
			if p.Published.Sub(start) != elapsed || p.Frame.Health != health || p.Frame.Grid != grid {
				t.Fatalf("slot %d: elapsed=%v health=%s grid=%s", slot, p.Published.Sub(start), p.Frame.Health, p.Frame.Grid)
			}
			if slot == 9 {
				cancel()
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPacedOverrunAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		calls := 0
		s, err := NewPacedPolling(fixture(func(read context.Context) (telemetry.Measurements, error) {
			calls++
			if calls == 1 {
				return gridSample(true), nil
			}
			if time.Since(start) != 14*time.Second {
				t.Fatal("missed start queued", time.Since(start))
			}
			cancel()
			<-read.Done()
			return telemetry.Measurements{}, read.Err()
		}))
		if err != nil {
			t.Fatal(err)
		}
		err = s.Run(ctx, func(Publication) error { time.Sleep(12 * time.Second); return nil })
		if err != nil || calls != 2 || s.Latest().Sequence != 2 {
			t.Fatal(err, calls, s.Latest())
		}
	})
}
