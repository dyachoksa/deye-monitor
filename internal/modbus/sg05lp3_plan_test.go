package modbus

import (
	"context"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// A SIM fixture with an injected
// in-memory dialer. There is no selectable address, unit or register option.
type sg05lp3Fixture struct {
	pacedSource
	dial dialFunc
}

func (*sg05lp3Fixture) ID() string { return "SIM:sg05lp3-plan" }
func (s *sg05lp3Fixture) Read(ctx context.Context) (telemetry.Measurements, error) {
	return s.read(ctx, s.dial)
}

func newSG05LP3Fixture(dial dialFunc) *sg05lp3Fixture {
	return &sg05lp3Fixture{pacedSource: pacedSource{
		transport: transport{address: local, unit: 1, now: time.Now},
		core:      sg05lp3Core, exchange: sg05lp3Grid,
	}, dial: dial}
}
