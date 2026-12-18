package daemon

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func gridSample(closed bool) telemetry.Measurements {
	at := time.Now()
	m := telemetry.Measurements{RelayClosed: telemetry.Sample(closed, at)}
	voltage := 0.0
	if closed {
		voltage = 230
	}
	for i := range m.GridV {
		m.GridV[i] = telemetry.Sample(voltage, at)
	}
	return m
}

type pollingFactory func(telemetry.Source) (*Service, error)

func checkPollingSchedules(t *testing.T, check func(*testing.T, pollingFactory)) {
	t.Helper()
	t.Run("default", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			check(t, func(src telemetry.Source) (*Service, error) { return NewPolling(src, telemetry.DefaultPolicy()) })
		})
	})
	t.Run("paced", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) { check(t, NewPacedPolling) })
	})
}

func TestResumeDuringBackoff(t *testing.T) {
	checkPollingSchedules(t, func(t *testing.T, newService pollingFactory) {
		reads := 0
		s, err := newService(fixture(func(ctx context.Context) (telemetry.Measurements, error) {
			reads++
			if reads == 1 {
				<-ctx.Done()
				return telemetry.Measurements{}, ctx.Err()
			}
			return gridSample(false), nil
		}))
		if err != nil {
			t.Fatal(err)
		}
		if f := s.polling.next(t.Context()); f.Health != telemetry.Lost || f.Change.To != "" {
			t.Fatal(f)
		}
		time.Sleep(time.Hour)
		for i := range 2 {
			f := s.polling.next(t.Context())
			if reads != i+2 || f.Health != telemetry.Online || f.Grid != telemetry.GridUnavailable || f.Change.To != "" {
				t.Fatalf("reads=%d health=%s grid=%s change=%v", reads, f.Health, f.Grid, f.Change)
			}
			time.Sleep(s.polling.schedule.slot)
		}
	})
}

func TestClockStepBreaksConfirmation(t *testing.T) {
	for _, step := range []time.Duration{time.Minute, -time.Minute} {
		t.Run(step.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				closed := true
				s, err := NewPolling(fixture(func(context.Context) (telemetry.Measurements, error) {
					return gridSample(closed), nil
				}), telemetry.DefaultPolicy())
				if err != nil {
					t.Fatal(err)
				}
				var offset time.Duration
				s.polling.clock = func() clockSample {
					now := sampleClocks()
					now.wall = now.wall.Add(offset)
					return now
				}
				for i := range 4 {
					if i == 2 {
						offset = step
					}
					s.advance(t.Context())
					p := s.current.Publication
					if p.Sequence != uint64(i+2) || p.Frame.Change.To != "" || i > 0 && p.Frame.Grid != telemetry.GridUnavailable {
						t.Fatal(i, p)
					}
					closed = false
					time.Sleep(telemetry.PollInterval)
				}
			})
		})
	}
}

func TestResumeDuringRead(t *testing.T) {
	for _, mode := range []string{"delayed", "suspended"} {
		t.Run(mode, func(t *testing.T) {
			checkPollingSchedules(t, func(t *testing.T, newService pollingFactory) {
				checkInterruptedRead(t, mode, newService)
			})
		})
	}
}

func checkInterruptedRead(t *testing.T, mode string, newService pollingFactory) {
	var offset time.Duration
	reads := 0
	s, err := newService(fixture(func(context.Context) (telemetry.Measurements, error) {
		reads++
		m := gridSample(reads == 1 || reads >= 6)
		if reads == 3 {
			if mode == "suspended" {
				offset = time.Hour
			} else {
				time.Sleep(time.Hour)
			}
		}
		return m, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	s.polling.clock = func() clockSample {
		now := sampleClocks()
		now.wall = now.wall.Add(offset)
		return now
	}
	for i := 1; i <= 8; i++ {
		f := s.polling.next(t.Context())
		want := telemetry.Transition{}
		if i == 7 {
			want = telemetry.Transition{From: telemetry.GridUnavailable, To: telemetry.Connected}
		}
		if reads != i || f.Change != want {
			t.Fatalf("slot %d: reads=%d change=%v", i, reads, f.Change)
		}
		if i == 3 {
			if f.Health != telemetry.Lost || f.Grid != telemetry.Unknown || f.RelayClosed.Quality != telemetry.Unavailable {
				t.Fatalf("interrupted read: %s %s %v", f.Health, f.Grid, f.RelayClosed)
			}
		} else if f.Health != telemetry.Online {
			t.Fatal(i, f.Health)
		}
		time.Sleep(s.polling.schedule.slot)
	}
}

type scheduledFixture struct {
	fixture
	resets  int
	commits int
}

func (s *scheduledFixture) CommitAcquisition() { s.commits++ }

func (s *scheduledFixture) ResetAcquisition() { s.resets++ }

func TestShortSleepResetsAcquisition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var offset time.Duration
		src := &scheduledFixture{fixture: func(context.Context) (telemetry.Measurements, error) {
			offset += time.Second
			return gridSample(true), nil
		}}
		s, err := NewPacedPolling(src)
		if err != nil {
			t.Fatal(err)
		}
		s.polling.clock = func() clockSample {
			now := sampleClocks()
			now.wall = now.wall.Add(offset)
			return now
		}
		if f := s.polling.next(t.Context()); f.Health != telemetry.Lost || src.resets != 1 || src.commits != 0 {
			t.Fatal(f, src.resets)
		}
		time.Sleep(10 * time.Second)
		offset += time.Second
		src.fixture = func(context.Context) (telemetry.Measurements, error) {
			if src.resets != 2 {
				t.Fatal("source not reset before reading")
			}
			return telemetry.Measurements{}, nil
		}
		if f := s.polling.next(t.Context()); f.Health != telemetry.Online || f.Grid != telemetry.Unknown || f.Change.To != "" || src.commits != 1 {
			t.Fatal(f, src.commits)
		}
	})
}
