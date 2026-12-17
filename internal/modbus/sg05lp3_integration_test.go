//go:build integration

package modbus

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/telemetry"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

// No transport or logger settings. Hold the first acquisition until both
// subscribers have consumed the owner's empty baseline.
type pacedReplay struct {
	ready chan struct{}
	reads atomic.Int32
}

func (*pacedReplay) ID() string { return "SIM:sg05lp3-replay" }

func (s *pacedReplay) Read(ctx context.Context) (telemetry.Measurements, error) {
	select {
	case <-ctx.Done():
		return telemetry.Measurements{}, ctx.Err()
	case <-s.ready:
	}
	var words sg05lp3Words
	switch s.reads.Add(1) {
	case 1:
		// Separate acquisition: do not invent a nine-request hardware poll.
		now := time.Now()
		r := gridReplay{exchange: sg05lp3Exchange{
			before: sg05lp3Payload{raw("0000"), now.Add(-200 * time.Millisecond)},
			low:    sg05lp3Payload{raw("0ab6"), now.Add(-100 * time.Millisecond)},
			after:  sg05lp3Payload{raw("0000"), now},
		}}
		return r.Read(ctx)
	case 2:
		words = restoredWords
	case 3, 4, 11, 12:
		words = outageWords
	case 5, 6:
		// Synthetic voltage return while the grid relay is still open.
		words = outageWords
		words[1] = restoredWords[1]
	case 7:
		words = trialStartWords
	case 8:
		words = trialEndWords
	default:
		// Attempts 9 and 10 exhaust the real scaled deadline. No response
		// is produced by the source on the skipped backoff slots.
		<-ctx.Done()
		return telemetry.Measurements{}, ctx.Err()
	}
	cycle := sg05lp3Cycle{}
	cycle.load(words, time.Now().Add(-500*time.Millisecond), 100*time.Millisecond)
	return cycle.decode(), nil
}

func TestSG05LP3CLI(t *testing.T) { testSG05LP3Clients(t, nil) }

func testSG05LP3Clients(t *testing.T, extension consumerFactory) {
	bin := buildCLI(t)
	b := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", b.Address)
	compare, finish := func(cliRecord, string) {}, func() {}
	if extension != nil {
		compare, finish = extension(t, b)
	}
	watch := busCommand(b, bin, "watch", "--json")
	stream := jsonStream(t, watch)
	absent := func() {
		t.Helper()
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		if r.Type != "service_unavailable" || r.Owner != "" || r.Measurements != nil {
			t.Fatalf("unexpected service state: %+v", r)
		}
		compare(r, "")
	}
	absent()
	src := &pacedReplay{ready: make(chan struct{})}
	svc, err := daemon.NewPacedReplay(src)
	integrationOK(t, err)
	stop := servePolling(t, b, svc)
	const connected, outage, voltage = "connected", "grid unavailable", "voltage present, disconnected"
	const online, lost = "online", "communication lost"
	var owner string
	var lastGood cliRecord
	for i, want := range []struct {
		reads                     int32
		health, grid, from, alert string
	}{
		{0, "", "unknown", "", ""},
		{1, online, "unknown", "", ""},
		{2, online, connected, "", ""},
		{3, online, outage, "", ""},
		{4, online, outage, connected, "outage"},
		{5, online, voltage, "", ""},
		{6, online, voltage, outage, "voltage"},
		{7, online, connected, "", ""},
		{8, online, connected, voltage, "reconnected"},
		{9, lost, connected, "", ""},
		{9, lost, connected, "", ""},
		{10, lost, "unknown", "", ""},
		{10, lost, "unknown", "", ""},
		{10, lost, "unknown", "", ""},
		{10, lost, "unknown", "", ""},
		{11, online, outage, "", ""},
		{12, online, outage, "", ""},
	} {
		seq := i + 1
		var r cliRecord
		integrationOK(t, stream.Decode(&r))
		if seq == 1 {
			owner = r.Owner
		}
		if r.Schema != 1 || r.Type != "snapshot" || owner == "" || r.Owner != owner || r.Source != src.ID() || r.Sequence != strconv.Itoa(seq) || r.Baseline != (seq == 1) || r.Health != want.health || r.Grid != want.grid {
			t.Fatalf("#%d: unexpected CLI snapshot %+v", seq, r)
		}
		var change *struct {
			From, To string
			Live     bool
		}
		integrationOK(t, json.Unmarshal(r.Transition, &change))
		if (change != nil) != (want.alert != "") || change != nil && (!change.Live || change.From != want.from || change.To != want.grid) {
			t.Fatalf("#%d: unexpected transition %s", seq, r.Transition)
		}
		check := func(name string, value any) {
			t.Helper()
			m := r.Measurements[name]
			if m.Quality != "valid" || m.Value != value || m.Observed == nil {
				t.Fatalf("#%d %s: %+v, want %v", seq, name, m, value)
			}
		}
		for _, name := range []string{"GridExportW", "SolarW"} {
			if r.Measurements[name].Quality != "unavailable" {
				t.Fatalf("#%d: invented %s", seq, name)
			}
		}
		switch seq {
		case 1:
			if r.Evaluated != nil || r.Measurements["LoadW"].Quality != "unavailable" {
				t.Fatal("dirty baseline")
			}
		case 2:
			check("GridImportW", 2742.)
			if r.Measurements["RelayClosed"].Quality != "unavailable" {
				t.Fatal("relay inferred from import")
			}
		case 3:
			check("LoadW", 650.)
			check("ChargeW", 2542.)
			check("RelayClosed", true)
		case 4, 5, 16, 17:
			check("GridV1", 0.)
			check("RelayClosed", false)
			check("LoadW", 728.)
			check("DischargeW", 838.)
			check("BatteryPercent", 92.)
		case 6, 7:
			check("GridV1", 207.8)
			check("GridV2", 213.6)
			check("GridV3", 212.9)
			check("RelayClosed", false)
		case 8:
			check("BatteryPercent", 93.)
			check("LoadW", 623.)
		case 9:
			check("BatteryPercent", 95.)
			check("ChargeW", 2541.)
			check("LoadW", 498.)
			lastGood = r
		default:
			for name, prev := range lastGood.Measurements {
				if seq >= 12 && prev.Quality == "valid" {
					prev.Quality = "stale"
				}
				if !reflect.DeepEqual(r.Measurements[name], prev) {
					t.Fatalf("#%d: %s changed on loss: %+v, want %+v", seq, name, r.Measurements[name], prev)
				}
			}
		}
		compare(r, want.alert)
		if n := src.reads.Load(); n != want.reads {
			t.Fatalf("#%d: %d reads, want %d", seq, n, want.reads)
		}
		if seq == 1 {
			close(src.ready)
		}
	}
	stop()
	absent()
	integrationOK(t, watch.Process.Signal(os.Interrupt))
	integrationOK(t, watch.Wait())
	finish()
}
