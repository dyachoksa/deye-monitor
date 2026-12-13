package daemon

import (
	"context"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// poller is the wall-clock path for context-aware sources. It is not selectable
// from the command line until a real adapter exists. Keep aging at every slot.
type poller struct {
	processor   *telemetry.Processor
	skip, delay int
}

func (p *poller) next(ctx context.Context) telemetry.Snapshot {
	if p.skip > 0 {
		p.skip--
		return p.processor.Age()
	}
	read, cancel := context.WithTimeout(ctx, telemetry.PollInterval*4/5)
	defer cancel()
	frame, err := p.processor.Poll(read)
	if err != nil {
		p.delay = min(8, max(2, 2*p.delay))
		p.skip = p.delay - 1
	} else {
		p.delay = 0
	}
	return frame
}
