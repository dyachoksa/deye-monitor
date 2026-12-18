package modbus

import (
	"encoding/binary"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// Split only complete contiguous load and battery blocks. Each word in a
// block shares one receipt time, including the independently reported total.
func (c sg05lp3Cycle) captureWords(start, count uint16) block {
	return block{start, count, func(m *telemetry.Measurements, data []byte, at time.Time) {
		if len(data) != 2*int(count) {
			return
		}
		for i := range count {
			c[start+i] = sg05lp3Payload{data[2*i : 2*i+2], at}
		}
		*m = c.details()
	}}
}

// The last exchange request must not overwrite the completed import bracket.
func gridFrequency() block {
	return block{609, 1, func(m *telemetry.Measurements, data []byte, at time.Time) {
		m.GridHz = frequency(sg05lp3Payload{data, at})
	}}
}

func frequency(p sg05lp3Payload) telemetry.Reading[float64] {
	if len(p.data) != 2 {
		return telemetry.Reading[float64]{}
	}
	return telemetry.Sample(float64(binary.BigEndian.Uint16(p.data))/100, p.at)
}

// Low-voltage model: signed centiamps, positive for discharge.
func (c sg05lp3Cycle) details() telemetry.Measurements {
	word := binary.BigEndian.Uint16
	m := c.measurements()
	m.GridHz = frequency(c[609])
	// Register 586 encodes tenths of a degree above −100 °C. Widen before subtracting.
	if temp := c[586]; len(temp.data) == 2 {
		raw := word(temp.data)
		if raw <= 3000 {
			m.BatteryTemperatureC = telemetry.Sample(float64(int(raw)-1000)/10, temp.at)
		} else {
			m.BatteryTemperatureC = telemetry.Reading[float64]{At: temp.at, Quality: telemetry.Invalid}
		}
	}
	if v := c[587]; len(v.data) == 2 {
		m.BatteryV = telemetry.Sample(float64(word(v.data))/100, v.at)
	}
	if a := c[591]; len(a.data) == 2 {
		m.BatteryA = telemetry.Sample(float64(int16(word(a.data)))/100, a.at)
	}

	for i := range m.PhaseLoadW {
		m.PhaseLoadW[i] = loadPair(c[650+uint16(i)], c[656+uint16(i)])
	}
	return m
}
