package modbus

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Profiles stay package-private. No production register map has been verified.
type block struct {
	start, count uint16
	decode       func(*telemetry.Measurements, []byte, time.Time)
}

type source struct {
	transport
	blocks [2]block
}

type transport struct {
	live    bool
	address string
	unit    byte
	now     func() time.Time
}

type dialFunc func(context.Context, string, string) (net.Conn, error)

var _ telemetry.Source = (*source)(nil)

func (*source) ID() string { return "MODBUS-TCP" }

func (s *source) Read(ctx context.Context) (telemetry.Measurements, error) {
	return s.read(ctx, new(net.Dialer).DialContext)
}

func (s *source) read(ctx context.Context, dial dialFunc) (telemetry.Measurements, error) {
	m, n, err := s.acquire(ctx, dial, s.blocks[:], false)
	if n > 0 && !errors.Is(err, context.Canceled) {
		// The first synthetic block is independently usable.
		return m, nil
	}
	return telemetry.Measurements{}, err
}

// acquire returns only complete blocks. The calling plan decides which prefix
// is sufficient for a partial publication. The caller deadline covers all waits.
func (s *transport) acquire(ctx context.Context, dial dialFunc, blocks []block, paced bool) (telemetry.Measurements, int, error) {
	var m telemetry.Measurements
	addr, err := netip.ParseAddrPort(s.address)
	allowed := addr.Addr().IsLoopback()
	if s.live {
		allowed = paced && privateLogger(addr.Addr()) && addr.Port() == 502 && s.unit == 1
	}
	if err != nil || !allowed || addr.Port() == 0 || s.unit == 0 || s.unit > 247 || s.now == nil || dial == nil {
		return m, 0, errors.New("unsupported Modbus configuration")
	}
	if (!paced && len(blocks) != 2) || (paced && len(blocks) != 5 && len(blocks) != 6) {
		return m, 0, errors.New("unexpected Modbus plan size")
	}
	for _, b := range blocks {
		if !b.validRange() || b.decode == nil {
			return m, 0, errors.New("invalid Modbus read plan")
		}
	}
	// The daemon supplies the single acquisition budget, including connect time.
	deadline, ok := ctx.Deadline()
	if !ok {
		return m, 0, errors.New("Modbus poll requires a deadline")
	}
	if err := ctx.Err(); err != nil {
		return m, 0, err
	}
	dialCtx := ctx
	if paced {
		var cancel context.CancelFunc
		dialCtx, cancel = context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
	}
	conn, err := dial(dialCtx, "tcp", s.address)
	if err != nil {
		return m, 0, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	var next time.Time
	for i, b := range blocks {
		if paced && i > 0 {
			select {
			case <-ctx.Done():
				return m, i, ctx.Err()
			case <-time.After(time.Until(next)):
			}
		}
		if err := ctx.Err(); err != nil {
			return m, i, err
		}
		until := deadline
		if paced {
			if limit := time.Now().Add(3 * time.Second); limit.Before(deadline) {
				until = limit
			}
		}
		if err := conn.SetDeadline(until); err != nil {
			return m, i, err
		}
		if paced {
			next = time.Now().Add(time.Second)
		}
		data, err := holding(conn, uint16(i+1), s.unit, b)
		if ctx.Err() != nil {
			return m, i, ctx.Err()
		}
		if err != nil {
			return m, i, err
		}
		b.decode(&m, data, s.now())
	}
	return m, len(blocks), nil
}
