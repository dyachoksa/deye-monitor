//go:build integration && extension

package modbus

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"sdyachok.dev/deye-monitor/internal/testbus"
)

func TestPollingExtension(t *testing.T) {
	testPollingClients(t, startConsumer)
}

func TestSG05LP3Extension(t *testing.T) {
	testSG05LP3Clients(t, startConsumer)
}

func startConsumer(t *testing.T, b *testbus.Bus) (func(cliRecord, string), func()) {
	cmd := busCommand(b, "gjs", "-m", "../../tests/extension/consumer.js", b.Address)
	input, err := cmd.StdinPipe()
	integrationOK(t, err)
	views := jsonStream(t, cmd)
	compare := func(r cliRecord, wantAlert string) {
		t.Helper()
		for {
			type publication struct {
				State, Owner, Source, Sequence, Health, Grid, Warning string
				Connection                                            string
				Subscription                                          uint
				ShowBattery                                           *bool
				Alerts                                                []struct{ Category, Title, Body string }
				Sim                                                   *bool
				Load, SOC                                             any
				Marker                                                string
				Published                                             int64
				Evaluated                                             *int64
				Fields                                                map[string]struct {
					Quality  string
					Value    any
					Observed *int64
				}
			}
			var view publication
			integrationOK(t, views.Decode(&view))
			sim := view.State == "snapshot" && strings.HasPrefix(r.Source, "SIM:")
			if view.Alerts == nil || len(view.Alerts) > 1 || (len(view.Alerts) == 1) != (wantAlert != "") {
				t.Fatalf("#%s: alerts %+v, want %q", r.Sequence, view.Alerts, wantAlert)
			}
			if len(view.Alerts) == 1 {
				a := view.Alerts[0]
				if a.Category != wantAlert || a.Body == "" || a.Title == "" || strings.HasPrefix(a.Title, "SIM · ") != sim {
					t.Fatalf("#%s: alert %+v, want %q", r.Sequence, a, wantAlert)
				}
			}
			if view.Sim == nil || *view.Sim != sim {
				t.Fatalf("unexpected SIM state: %+v", view)
			}
			if view.State != "snapshot" {
				if view.Load != nil || view.Owner != "" {
					t.Fatalf("retained telemetry: %+v", view)
				}
				if view.State == "connecting" {
					continue
				}
				if view.State != "absent" || r.Type != "service_unavailable" {
					t.Fatalf("GJS %s, CLI %s", view.State, r.Type)
				}
				return
			}
			var load any
			if m := r.Measurements["LoadW"]; m.Quality == "valid" {
				load = m.Value
			}
			if view.Owner != r.Owner || view.Sequence != r.Sequence || view.Source != r.Source ||
				view.Published != r.Published || !reflect.DeepEqual(view.Evaluated, r.Evaluated) ||
				view.Health != r.Health || view.Grid != r.Grid || view.Load != load ||
				(view.Warning == "lost") != (r.Health == "communication lost") {
				t.Fatalf("GJS disagrees with CLI: %+v vs %+v", view, r)
			}
			for name, m := range r.Measurements {
				field := view.Fields[name]
				if field.Quality != m.Quality || field.Value != m.Value || !reflect.DeepEqual(field.Observed, m.Observed) {
					t.Fatalf("%s: GJS %+v vs CLI %+v", name, field, m)
				}
			}
			// The restricted replay has a complete core, then a positive import.
			if r.Source == "LIVE:SG05LP3" && r.Health == "online" && view.Warning != "" {
				t.Fatalf("#%s: unexpected live warning %q", r.Sequence, view.Warning)
			}
			if sim || r.Source == "LIVE:SG05LP3" {
				var soc any
				marker := ""
				if m := r.Measurements["BatteryPercent"]; m.Quality == "valid" {
					soc = m.Value
					charge, _ := r.Measurements["ChargeW"].Value.(float64)
					discharge, _ := r.Measurements["DischargeW"].Value.(float64)
					if charge > 0 && discharge == 0 {
						marker = "charging"
					} else if discharge > 0 && charge == 0 {
						marker = "discharging"
					}
				}
				if view.SOC != soc || view.Marker != marker {
					t.Fatalf("#%s: GJS battery %v/%q, want %v/%q", r.Sequence, view.SOC, view.Marker, soc, marker)
				}
			}
			// Exercise edits inside the counted read window.
			// A repaint must reuse both the publication and the live subscription.
			if r.Health == "online" {
				if view.Connection == "" || view.Subscription == 0 || view.ShowBattery == nil || !*view.ShowBattery {
					t.Fatalf("missing subscription or battery: %+v", view)
				}
				// A redraw of a confirmed transition must not resend the alert.
				view.Alerts = view.Alerts[:0]
				for _, visible := range []bool{false, true} {
					_, err := io.WriteString(input, "toggle-battery\n")
					integrationOK(t, err)
					var redraw publication
					integrationOK(t, views.Decode(&redraw))
					view.ShowBattery = &visible
					if !reflect.DeepEqual(redraw, view) {
						t.Fatalf("battery edit: got %+v, want %+v", redraw, view)
					}
				}
			}
			return
		}
	}
	return compare, func() {
		integrationOK(t, input.Close())
		integrationOK(t, cmd.Wait())
	}
}
