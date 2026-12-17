package modbus

import (
	"encoding/binary"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// One offline acquisition keyed by decimal wire offset. Never carry payloads
// forward: retention belongs to the processor, not the register decoder.
type sg05lp3Cycle map[uint16]sg05lp3Payload

type sg05lp3Payload struct {
	data []byte
	at   time.Time
}

func (c sg05lp3Cycle) decode() telemetry.Measurements {
	var m telemetry.Measurements
	word := binary.BigEndian.Uint16
	if phases := c[598]; len(phases.data) == 6 {
		for i := range m.GridV {
			m.GridV[i] = telemetry.Sample(float64(word(phases.data[2*i:]))/10, phases.at)
		}
	}
	if soc := c[588]; len(soc.data) == 2 {
		m.BatteryPercent = telemetry.Sample(float64(word(soc.data)), soc.at)
	}
	if power := c[590]; len(power.data) == 2 {
		// Widen before negation: the signed minimum has no int16 magnitude.
		watts := float64(int16(word(power.data)))
		m.ChargeW = telemetry.Sample(max(-watts, 0), power.at)
		m.DischargeW = telemetry.Sample(max(watts, 0), power.at)
	}
	// Only a zero high word and nonnegative signed low word have evidence.
	// The two reads are not atomic; use the older receipt for freshness.
	lo, hi := c[653], c[659]
	if len(lo.data) == 2 && len(hi.data) == 2 && !hi.at.Before(lo.at) {
		if watts := int16(word(lo.data)); watts >= 0 && word(hi.data) == 0 {
			m.LoadW = telemetry.Sample(float64(watts), lo.at)
		}
	}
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

// The separate grid trial sampled 690 twice. A map keyed only by offset
// would lose the first receipt and could silently accept a torn reading.
type sg05lp3Exchange struct {
	before, low, after sg05lp3Payload
}

func (g sg05lp3Exchange) gridImport() telemetry.Reading[float64] {
	var missing telemetry.Reading[float64]
	if len(g.before.data) != 2 || len(g.low.data) != 2 || len(g.after.data) != 2 ||
		g.before.at.IsZero() || !g.before.at.Before(g.low.at) || !g.low.at.Before(g.after.at) {
		return missing
	}
	word := binary.BigEndian.Uint16
	// No evidence yet for nonzero high words, including export. Never
	// reinterpret a negative value as a large import.
	if word(g.before.data) != 0 || word(g.after.data) != 0 || int16(word(g.low.data)) < 0 {
		return missing
	}
	return telemetry.Sample(float64(word(g.low.data)), g.before.at)
}
