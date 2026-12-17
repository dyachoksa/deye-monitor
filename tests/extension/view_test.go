//go:build integration && extension

package extension_test

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

type object = map[string]any

type reading struct {
	Value         any
	Quality, Unit string
	Observed      *int64 `json:"observed_ms"`
}

type change struct {
	From, To string
	Live     bool
}

type snapshot struct {
	Schema                                      int
	Type, Owner, Sequence, Source, Grid, Health string
	Published                                   int64  `json:"published_ms"`
	Evaluated                                   *int64 `json:"evaluated_ms"`
	Measurements                                map[string]reading
	Baseline                                    bool
	Transition                                  *change
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return result
}

func current(r reading) any {
	if r.Quality == "valid" {
		return r.Value
	}
	return nil
}

func millis(ms *int64) any {
	if ms == nil {
		return nil
	}
	return float64(*ms)
}

// Check key presence too: an omitted payload isn't an explicit null.
func match(t *testing.T, label string, got, want object) {
	t.Helper()
	for key, value := range want {
		if actual, ok := got[key]; !ok || actual != value {
			t.Fatalf("%s.%s: got %#v (present=%t), want %#v", label, key, actual, ok, value)
		}
	}
}

func (s snapshot) compare(t *testing.T, view object, owner, scenario string, seq int) {
	t.Helper()
	if s.Schema != 1 || s.Type != "snapshot" || !s.Baseline || s.Owner == "" || (owner != "" && s.Owner != owner) || s.Source != "SIM:"+scenario || s.Sequence != strconv.Itoa(seq) || s.Published <= 0 {
		t.Fatalf("expected %s %s #%d, got status %+v", owner, scenario, seq, s)
	}
	label := s.Source + " " + s.Owner + " #" + s.Sequence
	match(t, label, view, object{
		"state": "snapshot", "owner": s.Owner, "sequence": s.Sequence, "source": s.Source,
		"published": float64(s.Published), "evaluated": millis(s.Evaluated), "health": s.Health,
		"grid": s.Grid, "sim": true, "load": current(s.Measurements["LoadW"]),
	})
	match(t, label, view, object{"soc": current(s.Measurements["BatteryPercent"])})
	if scenario == "phase-loss" && s.Grid == voltage {
		match(t, label, view, object{"icon": "phase-loss", "gridText": "Phase loss: L2"})
	}
	var warning any
	if s.Health == "communication lost" {
		warning = "lost"
	}
	fields, _ := view["fields"].(object)
	if len(s.Measurements) != 17 || len(fields) != 17 {
		t.Fatalf("%s: expected 17 measurements and fields", label)
	}
	for name, r := range s.Measurements {
		var age any
		if r.Observed != nil {
			if s.Evaluated == nil {
				t.Fatalf("%s: %s observed before evaluation", label, name)
			}
			age = float64(*s.Evaluated - *r.Observed)
		}
		if s.Health == "online" && (r.Quality != "valid" || age != float64(0)) {
			warning = "partial"
		}
		field, _ := fields[name].(object)
		match(t, label+" "+name, field, object{
			"quality": r.Quality, "value": r.Value, "current": current(r), "unit": r.Unit,
			"observed": millis(r.Observed), "age": age,
		})
	}
	match(t, label, view, object{"warning": warning})
}

const (
	connected = "connected"
	outage    = "grid unavailable"
	voltage   = "voltage present, disconnected"
)

func (s snapshot) reference(t *testing.T, frame int) {
	t.Helper()
	grid, health, quality := connected, "online", "valid"
	at := int64(frame-1) * 5000
	observed := at
	switch frame {
	case 2, 3:
		grid = outage
	case 4, 5:
		grid = voltage
	case 9, 10, 11, 12:
		health, observed = "communication lost", 35000
		if frame >= 11 {
			grid, quality = "unknown", "stale"
		}
	}
	// Status retains confirmations but never marks them live.
	transition := map[int]*change{3: {connected, outage, false}, 5: {outage, voltage, false}, 7: {voltage, connected, false}}[frame]
	if s.Grid != grid || s.Health != health || millis(s.Evaluated) != float64(at) || !reflect.DeepEqual(s.Transition, transition) {
		t.Fatalf("reference frame %d: got %+v transition=%+v, want %s %s at %d transition=%+v", frame, s, s.Transition, grid, health, at, transition)
	}
	expected := object{"LoadW": 1200., "GridImportW": 0., "RelayClosed": frame < 2 || frame > 5}
	for name, value := range expected {
		r := s.Measurements[name]
		if r.Value != value || r.Quality != quality || millis(r.Observed) != float64(observed) {
			t.Fatalf("reference frame %d: %s %+v, want %v %s at %d", frame, name, r, value, quality, observed)
		}
	}
}
