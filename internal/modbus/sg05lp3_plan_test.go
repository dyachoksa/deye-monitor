package modbus

import (
	"context"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// The only binding of the candidate ranges is a SIM fixture with an injected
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

func (c sg05lp3Cycle) capture(offset, count uint16) block {
	return block{offset, count, func(m *telemetry.Measurements, data []byte, at time.Time) {
		c[offset] = sg05lp3Payload{data, at}
		*m = c.decode()
	}}
}

func sg05lp3Core() [6]block {
	c := sg05lp3Cycle{}
	return [6]block{c.capture(552, 1), c.capture(598, 3), c.capture(653, 1), c.capture(659, 1), c.capture(588, 1), c.capture(590, 1)}
}

func sg05lp3Grid() [5]block {
	c := sg05lp3Cycle{}
	var g sg05lp3Exchange
	return [5]block{c.capture(552, 1), c.capture(598, 3),
		{690, 1, func(_ *telemetry.Measurements, data []byte, at time.Time) { g.before = sg05lp3Payload{data, at} }},
		{625, 1, func(_ *telemetry.Measurements, data []byte, at time.Time) { g.low = sg05lp3Payload{data, at} }},
		{690, 1, func(m *telemetry.Measurements, data []byte, at time.Time) {
			g.after = sg05lp3Payload{data, at}
			m.GridImportW = g.gridImport()
		}},
	}
}
