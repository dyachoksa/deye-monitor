package session

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestWireSnapshot(t *testing.T) {
	at := time.UnixMilli(0)
	f := telemetry.Snapshot{Source: "fixture", Sequence: 1, At: at, Health: telemetry.Lost, Grid: telemetry.Unknown}
	f.LoadW = telemetry.Sample(0., at)
	f.RelayClosed = telemetry.Sample(false, at)
	f.BatteryV = telemetry.Reading[float64]{Quality: telemetry.Invalid, At: at}
	f.GridV[2] = telemetry.Reading[float64]{Quality: telemetry.Stale, Value: 220, At: at}
	s := encode(daemon.Publication{Frame: f, Sequence: math.MaxUint64, Published: time.UnixMilli(1234567890123)})
	sig := dbus.SignatureOf(s)
	if sig.String() != "(sxsxssssa{s(sxd)}(sxb))" {
		t.Fatal(sig)
	}
	msg := dbus.Message{Type: dbus.TypeMethodReply, Headers: map[dbus.HeaderField]dbus.Variant{dbus.FieldReplySerial: dbus.MakeVariant(uint32(1)), dbus.FieldSignature: dbus.MakeVariant(sig)}, Body: []any{s}}
	var buf bytes.Buffer
	if err := msg.EncodeTo(&buf, binary.LittleEndian); err != nil {
		t.Fatal(err)
	}
	decoded, err := dbus.DecodeMessage(&buf)
	if err != nil {
		t.Fatal(err)
	}
	var got Snapshot
	if err := dbus.Store(decoded.Body, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) || len(got.Values) != 16 || got.Sequence != "18446744073709551615" || got.PublishedMS != 1234567890123 || got.Health != "communication lost" || got.Relay != (Relay{Quality: "valid", AtMS: 0, Value: false}) {
		t.Fatal(got)
	}
	for key, want := range map[string]Number{
		"LoadW":    {Quality: "valid"},
		"BatteryV": {Quality: "invalid"},
		"GridV3":   {Quality: "stale", Value: 220},
		"SolarW":   {Quality: "unavailable", AtMS: -1},
	} {
		if got.Values[key] != want {
			t.Error(key, got.Values[key])
		}
	}
}

func TestMethods(t *testing.T) {
	service, err := daemon.NewSimulation("outage", time.Hour, true)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- service.Run(t.Context(), func(daemon.Publication) error { return nil }) }()
	t.Cleanup(func() {
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	sim := simulation{t.Context(), service}
	m := monitor{service}
	if names, e := sim.ListScenarios(); e != nil || len(names) != 15 {
		t.Fatal(names, e)
	}
	if e := sim.SelectScenario("bad"); e == nil || e.Name != dbus.ErrMsgInvalidArg.Name {
		t.Fatal(e)
	}
	if sim.Play() != nil || sim.Pause() != nil {
		t.Fatal("play/pause")
	}
	for range 3 {
		if e := sim.Step(); e != nil {
			t.Fatal(e)
		}
	}
	if e := sim.Step(); e == nil || e.Name != "org.freedesktop.DBus.Error.Failed" {
		t.Fatal(e)
	}
	if s, e := m.GetSnapshot(); e != nil || s.From != "connected" || s.To != "grid unavailable" || s.Grid != s.To {
		t.Fatal(s, e)
	}
	if sim.SelectScenario("phase-loss") != nil || sim.Step() != nil || sim.Step() != nil {
		t.Fatal("phase-loss playback")
	}
	if s, e := m.GetSnapshot(); e != nil || s.AtMS != 5000 || s.Values["MissingPhaseMask"] != (Number{Quality: "valid", AtMS: 5000, Value: 2}) {
		t.Fatal(s, e)
	}
	if sim.Restart() != nil || sim.SelectScenario("partial") != nil {
		t.Fatal("reset")
	}
	if name, state, e := sim.GetSimulationStatus(); name != "partial" || state != "paused" || e != nil {
		t.Fatal(name, state, e)
	}
}
