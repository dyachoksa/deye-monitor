//go:build integration && extension

package modbus

import (
	"io"
	"reflect"
	"testing"

	"sdyachok.dev/deye-monitor/internal/testbus"
)

func TestPollingExtension(t *testing.T) {
	testPollingClients(t, startConsumer)
}

func startConsumer(t *testing.T, b *testbus.Bus) (func(cliRecord), func()) {
	cmd := busCommand(b, "gjs", "-m", "../../tests/extension/consumer.js", b.Address)
	input, err := cmd.StdinPipe()
	integrationOK(t, err)
	views := jsonStream(t, cmd)
	compare := func(r cliRecord) {
		t.Helper()
		for {
			type publication struct {
				State, Owner, Source, Sequence, Health, Grid, Warning string
				Connection                                            string
				Subscription                                          uint
				ShowBattery                                           *bool
				Alerts                                                []any
				Sim                                                   *bool
				Load                                                  any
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
			if view.Alerts == nil || len(view.Alerts) != 0 {
				t.Fatalf("expected silent polling event: %+v", view)
			}
			if view.Sim == nil || *view.Sim {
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
			// Exercise edits inside testPollingClients' counted read window.
			// A repaint must reuse both the publication and the live subscription.
			if r.Health == "online" {
				if view.Connection == "" || view.Subscription == 0 || view.ShowBattery == nil || !*view.ShowBattery {
					t.Fatalf("missing subscription or battery: %+v", view)
				}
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
