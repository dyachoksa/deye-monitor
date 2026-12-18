// Package session defines the versioned session D-Bus boundary.
package session

import (
	"strconv"
	"time"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/protocol"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

type Snapshot = protocol.Snapshot
type Number = protocol.Number
type Relay = protocol.Relay

func millis(t time.Time) int64 {
	if t.IsZero() {
		return -1
	}
	return t.UnixMilli()
}

func quality(q telemetry.Quality) string {
	switch q {
	case telemetry.Valid:
		return "valid"
	case telemetry.Stale:
		return "stale"
	case telemetry.Invalid:
		return "invalid"
	default:
		return "unavailable"
	}
}

func number(r telemetry.Reading[float64]) Number {
	return Number{Quality: quality(r.Quality), AtMS: millis(r.At), Value: r.Value}
}

func encode(p daemon.Publication) Snapshot {
	f := p.Frame
	s := Snapshot{
		Sequence: strconv.FormatUint(p.Sequence, 10), PublishedMS: millis(p.Published), Source: f.Source, AtMS: millis(f.At),
		Health: string(f.Health), Grid: string(f.Grid), From: string(f.Change.From), To: string(f.Change.To),
		Relay: Relay{Quality: quality(f.RelayClosed.Quality), AtMS: millis(f.RelayClosed.At), Value: f.RelayClosed.Value},
		Values: map[string]Number{
			"LoadW":          number(f.LoadW),
			"PhaseLoadW1":    number(f.PhaseLoadW[0]),
			"PhaseLoadW2":    number(f.PhaseLoadW[1]),
			"PhaseLoadW3":    number(f.PhaseLoadW[2]),
			"GridImportW":    number(f.GridImportW),
			"GridExportW":    number(f.GridExportW),
			"GridHz":         number(f.GridHz),
			"GridV1":         number(f.GridV[0]),
			"GridV2":         number(f.GridV[1]),
			"GridV3":         number(f.GridV[2]),
			"BatteryPercent": number(f.BatteryPercent),
			"BatteryV":       number(f.BatteryV),
			"BatteryA":       number(f.BatteryA),
			"ChargeW":        number(f.ChargeW),
			"DischargeW":     number(f.DischargeW),
			"SolarW":         number(f.SolarW),
		},
	}
	if f.BatteryTemperatureC.Quality != telemetry.Unavailable {
		s.Values["BatteryTemperatureC"] = number(f.BatteryTemperatureC)
	}
	if mask := f.MissingPhaseMask; mask != 0 {
		s.Values[protocol.MissingPhaseMask] = Number{Quality: "valid", AtMS: s.AtMS, Value: float64(mask)}
	}
	return s
}
