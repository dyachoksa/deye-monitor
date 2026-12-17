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
	address string
	unit    byte
	blocks  [2]block
	now     func() time.Time
}

var _ telemetry.Source = (*source)(nil)

func (*source) ID() string { return "MODBUS-TCP" }

func (s *source) Read(ctx context.Context) (telemetry.Measurements, error) {
	return s.read(ctx, new(net.Dialer).DialContext)
}

func (s *source) read(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error)) (telemetry.Measurements, error) {
	var m telemetry.Measurements
	addr, err := netip.ParseAddrPort(s.address)
	if err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 || s.unit == 0 || s.unit > 247 || s.now == nil {
		return m, errors.New("unsupported Modbus configuration")
	}
	for _, b := range s.blocks {
		if !b.validRange() || b.decode == nil {
			return m, errors.New("invalid Modbus read plan")
		}
	}
	// The daemon supplies the single acquisition budget, including connect time.
	deadline, ok := ctx.Deadline()
	if !ok {
		return m, errors.New("Modbus poll requires a deadline")
	}
	if err := ctx.Err(); err != nil {
		return m, err
	}
	conn, err := dial(ctx, "tcp", s.address)
	if err != nil {
		return m, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return m, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	for i, b := range s.blocks {
		var data []byte
		err = ctx.Err()
		if err == nil {
			data, err = holding(conn, uint16(i+1), s.unit, b)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			// Poll discards all observations on error. Keep complete blocks on
			// timeout or stream failure, but never publish a cancelled shutdown.
			if i == 0 || errors.Is(err, context.Canceled) {
				return telemetry.Measurements{}, err
			}
			break
		}
		b.decode(&m, data, s.now())
	}
	return m, nil
}
