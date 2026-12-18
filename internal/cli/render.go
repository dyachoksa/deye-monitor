package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"sdyachok.dev/deye-monitor/internal/client"
	"sdyachok.dev/deye-monitor/internal/protocol"
)

var measurementFields = []struct{ group, key, label, unit string }{
	{"Load", "LoadW", "Total", "W"},
	{"Load", "PhaseLoadW1", "L1", "W"},
	{"Load", "PhaseLoadW2", "L2", "W"},
	{"Load", "PhaseLoadW3", "L3", "W"},
	{"Grid", "RelayClosed", "Relay", "bool"},
	{"Grid", "GridImportW", "Import", "W"},
	{"Grid", "GridExportW", "Export", "W"},
	{"Grid", "GridV1", "L1", "V"},
	{"Grid", "GridV2", "L2", "V"},
	{"Grid", "GridV3", "L3", "V"},
	{"Grid", "GridHz", "Frequency", "Hz"},
	{"Battery", "BatteryPercent", "SOC", "%"},
	{"Battery", "BatteryV", "Voltage", "V"},
	{"Battery", "BatteryA", "Current", "A"},
	{"Battery", "BatteryTemperatureC", "Temperature", "°C"},
	{"Battery", "ChargeW", "Charge", "W"},
	{"Battery", "DischargeW", "Discharge", "W"},
	{"Solar", "SolarW", "Generation", "W"},
}

type measurement struct {
	Value      any    `json:"value"`
	Unit       string `json:"unit"`
	Quality    string `json:"quality"`
	ObservedMS *int64 `json:"observed_ms"`
}

type transition struct {
	From string `json:"from"`
	To   string `json:"to"`
	Live bool   `json:"live"`
}

func timestampMS(ms int64) *int64 {
	if ms < 0 {
		return nil
	}
	return &ms
}

func measurements(s protocol.Snapshot) map[string]measurement {
	values := make(map[string]measurement, len(measurementFields))
	for _, field := range measurementFields {
		n, present := s.Values[field.key]
		if field.key == "BatteryTemperatureC" && !present {
			continue
		}
		m := measurement{n.Value, field.unit, n.Quality, timestampMS(n.AtMS)}
		if field.key == "RelayClosed" {
			m = measurement{s.Relay.Value, field.unit, s.Relay.Quality, timestampMS(s.Relay.AtMS)}
		}
		if m.Quality == "" {
			m.Quality, m.ObservedMS = "unavailable", nil
		}
		if m.Quality != "valid" && m.Quality != "stale" {
			m.Value = nil
		}
		values[field.key] = m
	}
	return values
}

func render(out io.Writer, e client.Event, watch, verbose, asJSON bool) error {
	if e.Type != "snapshot" {
		var message string
		switch e.Type {
		case "service_unavailable":
			message = "Monitoring service unavailable"
		case "bus_unavailable":
			message = "Session bus unavailable"
		case "resync":
			message = "Resynchronizing with monitoring service"
		default:
			return fmt.Errorf("unknown monitoring event %q", e.Type)
		}
		if asJSON {
			return json.NewEncoder(out).Encode(map[string]any{"type": e.Type, "schema": 1})
		}
		_, err := fmt.Fprintln(out, message)
		return err
	}

	s := e.Snapshot
	values := measurements(s)
	var change *transition
	if s.From != "" && s.To != "" {
		change = &transition{s.From, s.To, watch && !e.Baseline && e.Live}
	}
	if asJSON {
		return json.NewEncoder(out).Encode(map[string]any{
			"type": e.Type, "schema": 1, "owner": e.Owner, "source": s.Source,
			"sequence": s.Sequence, "published_ms": timestampMS(s.PublishedMS),
			"evaluated_ms": timestampMS(s.AtMS), "health": s.Health, "grid": s.Grid,
			"baseline": e.Baseline, "transition": change, "measurements": values,
		})
	}

	var b strings.Builder
	b.WriteString(s.Source)
	if watch || verbose {
		fmt.Fprintf(&b, " #%s", s.Sequence)
		if watch && e.Baseline {
			b.WriteString(" (baseline)")
		}
	}
	health := s.Health
	if health == "" {
		health = "waiting for data"
	}
	sim := strings.HasPrefix(s.Source, "SIM:")
	fmt.Fprintf(&b, " | load: %s | grid: %s | SOC: %s | health: %s",
		values["LoadW"].text(s.AtMS, false, sim), strings.TrimPrefix(s.Grid, "grid "), values["BatteryPercent"].text(s.AtMS, false, sim), health)
	if change != nil {
		label := "historical transition"
		if change.Live {
			label = "confirmed"
		}
		fmt.Fprintf(&b, " | %s: %s -> %s", label, change.From, change.To)
	}
	b.WriteByte('\n')
	if verbose {
		fmt.Fprintf(&b, "Owner: %s | Published: %s | Evaluated: %s\n", e.Owner, formatMS(s.PublishedMS), formatMS(s.AtMS))
		group := ""
		for _, field := range measurementFields {
			if _, present := values[field.key]; !present {
				continue
			}
			if group != field.group {
				group = field.group
				fmt.Fprintf(&b, "%s:\n", group)
				if group == "Grid" {
					if phases := missingPhases(s); phases != "" {
						fmt.Fprintf(&b, "  Missing phases: %s\n", phases)
					}
				}
			}
			fmt.Fprintf(&b, "  %s: %s\n", field.label, values[field.key].text(s.AtMS, true, sim))
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func missingPhases(s protocol.Snapshot) string {
	n := s.Values[protocol.MissingPhaseMask]
	if s.Health != "online" || s.Grid != "voltage present, disconnected" || n.Quality != "valid" || n.AtMS != s.AtMS || n.AtMS < 0 {
		return ""
	}
	return map[float64]string{
		1: "L1", 2: "L2", 4: "L3",
		3: "L1, L2", 5: "L1, L3", 6: "L2, L3",
	}[n.Value]
}

func formatMS(ms int64) string {
	if ms < 0 {
		return "-"
	}
	return fmt.Sprintf("%d ms", ms)
}

func (m measurement) text(evaluated int64, verbose, sim bool) string {
	if !verbose && m.Quality != "valid" {
		return "- (" + m.Quality + ")"
	}
	value := "-"
	switch v := m.Value.(type) {
	case bool:
		value = "open"
		if v {
			value = "closed"
		}
	case float64:
		number := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 2, 64), "0"), ".")
		switch m.Unit {
		case "A":
			if v > 0 {
				number = "+" + number
			}
			value = number + " A"
		case "%":
			value = number + "%"
		default:
			value = number + " " + m.Unit
		}
	}
	age := "-"
	quality := m.Quality
	if m.ObservedMS != nil && evaluated >= *m.ObservedMS {
		delta := evaluated - *m.ObservedMS
		age = formatMS(delta)
		if delta > 0 && quality == "valid" && !sim && !verbose {
			return value + " (age " + age + ")"
		}
		if delta > 0 && quality == "valid" && sim {
			if !verbose {
				return value + " (retained, age " + age + ")"
			}
			quality += ", retained"
		}
	}
	if !verbose {
		return value
	}
	if quality == "stale" {
		quality += ", historical"
	}
	return fmt.Sprintf("%s (%s, age %s)", value, quality, age)
}
