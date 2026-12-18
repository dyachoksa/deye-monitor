package modbus

import (
	"encoding/binary"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// One acquisition keyed by decimal wire offset. Never carry payloads
// forward: retention belongs to the processor, not the register decoder.
type sg05lp3Cycle map[uint16]sg05lp3Payload

type sg05lp3Payload struct {
	data []byte
	at   time.Time
}

// V105.1 register 552: bit 2 is the candidate grid relay. GEN (bit 3)
// and dry contacts (bits 7 and 8) do not indicate grid connection.
func gridRelay(flags sg05lp3Payload) telemetry.Reading[bool] {
	const knownFlags = 0x001f | 1<<7 | 1<<8
	if len(flags.data) == 2 {
		word := binary.BigEndian.Uint16(flags.data)
		if word&^knownFlags == 0 {
			return telemetry.Sample(word&(1<<2) != 0, flags.at)
		}
	}
	// A rejected reply supersedes cached evidence, unlike a missed read.
	return telemetry.Reading[bool]{At: flags.at, Quality: telemetry.Invalid}
}

func (c sg05lp3Cycle) decode() telemetry.Measurements {
	var m telemetry.Measurements
	word := binary.BigEndian.Uint16
	if flags, ok := c[552]; ok {
		m.RelayClosed = gridRelay(flags)
	}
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
	m.LoadW = loadPair(c[653], c[659])
	return m
}

// Only a zero high word and nonnegative signed low word have evidence.
// The two reads are not atomic; use the older receipt for freshness.
func loadPair(lo, hi sg05lp3Payload) telemetry.Reading[float64] {
	word := binary.BigEndian.Uint16
	if len(lo.data) == 2 && len(hi.data) == 2 && !hi.at.Before(lo.at) {
		if watts := int16(word(lo.data)); watts >= 0 && word(hi.data) == 0 {
			return telemetry.Sample(float64(watts), lo.at)
		}
	}
	return telemetry.Reading[float64]{}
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

func (c sg05lp3Cycle) capture(offset, count uint16) block {
	return block{offset, count, func(m *telemetry.Measurements, data []byte, at time.Time) {
		c[offset] = sg05lp3Payload{data, at}
		*m = c.decode()
	}}
}

func sg05lp3Core() [6]block {
	c := sg05lp3Cycle{}
	return [6]block{c.capture(552, 1), c.capture(598, 3), c.captureWords(650, 4), c.captureWords(656, 4), c.captureWords(586, 3), c.captureWords(590, 2)}
}

func sg05lp3Grid() [6]block {
	c := sg05lp3Cycle{}
	var g sg05lp3Exchange
	return [6]block{c.capture(552, 1), c.capture(598, 3),
		{690, 1, func(_ *telemetry.Measurements, data []byte, at time.Time) { g.before = sg05lp3Payload{data, at} }},
		{625, 1, func(_ *telemetry.Measurements, data []byte, at time.Time) { g.low = sg05lp3Payload{data, at} }},
		{690, 1, func(m *telemetry.Measurements, data []byte, at time.Time) {
			g.after = sg05lp3Payload{data, at}
			m.GridImportW = g.gridImport()
		}},
		gridFrequency(),
	}
}
