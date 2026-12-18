package modbus

import (
	"context"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// restrictedSG05LP3 filters the candidate source before the processor can
// cache provisional fields or use them as evidence for a grid transition.
// Always preserve its identity, including SIM.
type restrictedSG05LP3 struct {
	candidate telemetry.Source
	trace     *relayTrace
}

func (s restrictedSG05LP3) ID() string { return s.candidate.ID() }

func (s restrictedSG05LP3) CommitAcquisition() {
	if s.trace != nil {
		s.trace.commit()
	}
}

func (s restrictedSG05LP3) ResetAcquisition() {
	if s.trace != nil {
		s.trace.reset("clock_gap")
	}
	if source, ok := s.candidate.(interface{ ResetAcquisition() }); ok {
		source.ResetAcquisition()
	}
}

func (s restrictedSG05LP3) Read(ctx context.Context) (telemetry.Measurements, error) {
	m, err := s.candidate.Read(ctx)
	if s.trace != nil {
		s.trace.stage(m, err)
	}
	if err != nil {
		return telemetry.Measurements{}, err
	}
	// Start empty: new fields must never become visible just because a decoder
	// learned to populate them. Withhold RelayClosed until register 552 bit 2
	// is verified on this firmware. Absence means unknown, not an open relay.
	out := telemetry.Measurements{
		LoadW:               m.LoadW,
		PhaseLoadW:          m.PhaseLoadW,
		GridHz:              m.GridHz,
		BatteryV:            m.BatteryV,
		BatteryTemperatureC: m.BatteryTemperatureC,
		BatteryA:            m.BatteryA,
		BatteryPercent:      m.BatteryPercent,
		ChargeW:             m.ChargeW,
		DischargeW:          m.DischargeW,
		GridV:               m.GridV,
		GridImportW:         m.GridImportW,
	}
	if v := m.GridImportW; v.Quality == telemetry.Valid && !(v.Value > 0) {
		// Only positive import has been compared. An explicit unsupported
		// observation must invalidate, not silently retain, a prior import.
		out.GridImportW = telemetry.Reading[float64]{At: v.At, Quality: telemetry.Invalid}
	}
	return out, nil
}
