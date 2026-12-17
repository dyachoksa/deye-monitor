package modbus

import (
	"encoding/binary"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func (c sg05lp3Cycle) decode() telemetry.Measurements {
	m := c.measurements()
	word := binary.BigEndian.Uint16
	// Provisional V105.1 interpretation: bit 3 controls the GEN/Smart Load
	// port independently. Do not use the full observed word as a grid flag.
	if flags, ok := c[552]; ok {
		if len(flags.data) != 2 || word(flags.data)&^0x001f != 0 {
			// A rejected word supersedes cached relay evidence, unlike a missed read.
			m.RelayClosed = telemetry.Reading[bool]{At: flags.at, Quality: telemetry.Invalid}
		} else {
			m.RelayClosed = telemetry.Sample(word(flags.data)&0x0004 != 0, flags.at)
		}
	}
	return m
}
