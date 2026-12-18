package daemon

import (
	"context"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Linux monotonic time can stop during suspend. Compare both clocks from
// the same sample so scheduling jitter cannot look like a wall-clock step.
type clockSample struct{ wall, steady time.Time }

func sampleClocks() clockSample {
	now := time.Now()
	return clockSample{now.Round(0), now}
}

func (now clockSample) interruptedSince(last clockSample, slot time.Duration) bool {
	if last.wall.IsZero() {
		return false
	}
	elapsed := now.wall.Sub(last.wall)
	drift := elapsed - now.steady.Sub(last.steady)
	return elapsed >= 3*slot || drift.Abs() >= 100*time.Millisecond
}

type pollSchedule struct {
	slot, budget, minPause time.Duration
}

// Never queue missed starts, even if publishing a snapshot took an entire slot.
func (s pollSchedule) wait(elapsed time.Duration) time.Duration {
	return max(s.minPause, s.slot-elapsed)
}

// poller is the wall-clock path for context-aware sources. Keep aging at every slot.
type poller struct {
	resetSource  func()
	commitSource func()
	schedule     pollSchedule
	processor    *telemetry.Processor
	clock        func() clockSample
	last         clockSample
	skip, delay  int
}

func (p *poller) reset() {
	p.processor.Reset()
	p.skip, p.delay = 0, 0
	if p.resetSource != nil {
		p.resetSource()
	}
}

func (p *poller) next(ctx context.Context) telemetry.Snapshot {
	start := p.clock()
	if start.interruptedSince(p.last, p.schedule.slot) {
		p.reset()
	}
	p.last = start
	if p.skip > 0 {
		p.skip--
		return p.processor.Age()
	}
	read, cancel := context.WithTimeout(ctx, p.schedule.budget)
	defer cancel()
	frame, err := p.processor.Poll(read)
	p.last = p.clock()
	if p.last.interruptedSince(start, p.schedule.slot) {
		// Even a complete reply may have been buffered before sleep. Never
		// publish it or use it to confirm the next observation.
		p.reset()
		return telemetry.Snapshot{Source: frame.Source, At: p.last.wall, Health: telemetry.Lost, Grid: telemetry.Unknown}
	}
	// Never record a sample from a cycle discarded across sleep or cancellation.
	if p.commitSource != nil && ctx.Err() == nil {
		p.commitSource()
	}
	if err != nil {
		p.delay = min(8, max(2, 2*p.delay))
		p.skip = p.delay - 1
	} else {
		p.delay = 0
	}
	return frame
}
