// Package simulator provides finite, explicitly selected telemetry scenarios.
package simulator

import (
	"slices"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

type frame struct {
	closed                  bool
	volts                   [3]float64
	solar, battery, soc     float64
	missingBattery, offline bool
}

func (f frame) measurements(at time.Time) telemetry.Measurements {
	sample := func(v float64) telemetry.Reading[float64] { return telemetry.Sample(v, at) }
	const load = 1200
	grid := load - f.solar - f.battery
	m := telemetry.Measurements{
		LoadW: sample(load), RelayClosed: telemetry.Sample(f.closed, at),
		GridImportW: sample(max(grid, 0)), GridExportW: sample(max(-grid, 0)), SolarW: sample(f.solar),
	}
	for i, v := range f.volts {
		m.GridV[i] = sample(v)
		m.PhaseLoadW[i] = sample(load / 3)
		if v > 0 {
			m.GridHz = sample(50)
		}
	}
	if !f.missingBattery {
		m.BatteryPercent = sample(f.soc)
		m.BatteryV = sample(50)
		m.BatteryA = sample(f.battery / 50)
		m.ChargeW = sample(max(-f.battery, 0))
		m.DischargeW = sample(max(f.battery, 0))
	}
	return m
}

func scenarios() map[string][]frame {
	normal := frame{closed: true, volts: [3]float64{230, 231, 229}, soc: 65, solar: 400}
	local := normal
	local.solar = 1200
	outage := frame{battery: 1200, soc: 65}
	recovered := local
	recovered.closed = false
	phase := recovered
	phase.volts[1] = 0
	charge := normal
	charge.solar = 2200
	charge.battery = -1000
	discharge := normal
	discharge.battery = 800
	low := discharge
	low.soc = 9
	low.battery = 300
	sunny := normal
	sunny.solar = 1800
	partial := normal
	partial.missingBattery = true
	failure := frame{offline: true}
	loss := []frame{normal, failure, failure, failure, failure}
	reconnect := []frame{local, outage, outage, recovered, recovered, local, local, local}
	return map[string][]frame{
		"normal":         {normal, normal, normal},
		"zero-import":    {normal, local, local},
		"outage":         {local, outage, outage},
		"voltage-return": {outage, recovered, recovered},
		"reconnection":   reconnect,
		"charging":       {normal, charge, charge},
		"discharging":    {normal, discharge, discharge},
		"low-battery":    {low, low, low},
		"solar":          {normal, local, sunny, local, normal},
		"phase-loss":     {normal, phase, phase},
		"partial":        {normal, partial, partial, partial, normal},
		"timeout":        {normal, failure, normal},
		"loss":           loss,
		"recovery":       slices.Concat(loss, []frame{normal, normal}),
		"reference":      slices.Concat(reconnect, loss[1:], []frame{local, local}),
	}
}
