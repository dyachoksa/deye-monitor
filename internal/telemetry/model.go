// Package telemetry normalizes observation quality and derives daemon snapshots.
package telemetry

import (
	"math"
	"time"
)

type Quality uint8

const (
	Unavailable Quality = iota
	Valid
	Invalid
	Stale
)

type Reading[T any] struct {
	Value   T
	At      time.Time
	Quality Quality
}

func Sample[T any](value T, at time.Time) Reading[T] {
	return Reading[T]{Value: value, At: at, Quality: Valid}
}

// Measurements use L1, L2, L3 order. Power is a nonnegative magnitude;
// positive battery current denotes discharge.
type Measurements struct {
	LoadW                              Reading[float64]
	PhaseLoadW                         [3]Reading[float64]
	GridImportW, GridExportW           Reading[float64]
	RelayClosed                        Reading[bool]
	GridV                              [3]Reading[float64]
	GridHz                             Reading[float64]
	BatteryPercent, BatteryV, BatteryA Reading[float64]
	BatteryTemperatureC                Reading[float64]
	ChargeW, DischargeW, SolarW        Reading[float64]
}

func merge[T any](old, next Reading[T], now time.Time, limit time.Duration) Reading[T] {
	if next.Quality != Unavailable {
		if next.At.IsZero() || next.At.After(now) {
			return Reading[T]{Quality: Invalid}
		}
		if !next.At.Before(old.At) {
			old = next
			if old.Quality != Valid && old.Quality != Stale {
				old = Reading[T]{At: next.At, Quality: Invalid}
			}
		}
	}
	if old.Quality == Valid && now.Sub(old.At) >= limit {
		old.Quality = Stale
	}
	return old
}

func (m *Measurements) update(in Measurements, now time.Time, limit time.Duration) {
	bounded := func(dst *Reading[float64], src Reading[float64], low, high float64) {
		if src.Quality != Unavailable && !(low <= src.Value && src.Value <= high) {
			src.Quality = Invalid
		}
		*dst = merge(*dst, src, now, limit)
	}
	number := func(dst *Reading[float64], src Reading[float64]) { bounded(dst, src, 0, math.MaxFloat64) }
	m.RelayClosed = merge(m.RelayClosed, in.RelayClosed, now, limit)
	number(&m.LoadW, in.LoadW)
	for i := range m.GridV {
		number(&m.PhaseLoadW[i], in.PhaseLoadW[i])
		number(&m.GridV[i], in.GridV[i])
	}
	number(&m.GridImportW, in.GridImportW)
	number(&m.GridExportW, in.GridExportW)
	number(&m.GridHz, in.GridHz)
	bounded(&m.BatteryPercent, in.BatteryPercent, 0, 100)
	number(&m.BatteryV, in.BatteryV)
	bounded(&m.BatteryA, in.BatteryA, -math.MaxFloat64, math.MaxFloat64)
	bounded(&m.BatteryTemperatureC, in.BatteryTemperatureC, -100, 200)
	number(&m.ChargeW, in.ChargeW)
	number(&m.DischargeW, in.DischargeW)
	number(&m.SolarW, in.SolarW)
}
