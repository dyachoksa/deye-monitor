package modbus

import (
	"context"
	"errors"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Only test profiles provide these fixed plans. Each builder owns fresh decode
// state so no register can complete a multiword field from a previous poll.
type pacedSource struct {
	transport
	core     func() [6]block
	exchange func() [5]block
	lastCore time.Time
}

// One owner, one connection per attempt. A completed core poll reserves only
// the next slot for exchange; failure or a missed slot restores core priority.
func (s *pacedSource) read(ctx context.Context, dial dialFunc) (telemetry.Measurements, error) {
	if s.core == nil || s.exchange == nil || s.now == nil {
		return telemetry.Measurements{}, errors.New("missing paced read plan")
	}
	if _, ok := ctx.Deadline(); !ok {
		return telemetry.Measurements{}, errors.New("paced acquisition requires a deadline")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	start := s.now().Round(0)
	// The daemon enforces start spacing. Rechecking a ten-second lower
	// bound here would depend on scheduler jitter before entering Read.
	age := start.Sub(s.lastCore)
	exchange := !s.lastCore.IsZero() && age > 0 && age < 20*time.Second
	s.lastCore = time.Time{}
	var blocks []block
	if exchange {
		plan := s.exchange()
		blocks = plan[:]
	} else {
		plan := s.core()
		blocks = plan[:]
	}
	m, n, err := s.acquire(ctx, dial, blocks, true)
	// Relay and phases form the required prefix. Never publish a new relay
	// on its own against retained voltages after a failed second request.
	if n < 2 || errors.Is(err, context.Canceled) {
		return telemetry.Measurements{}, err
	}
	if !exchange && err == nil && m.LoadW.Quality == telemetry.Valid {
		s.lastCore = start
	}
	return m, nil
}
