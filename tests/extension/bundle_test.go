//go:build integration && extension && bundle

package extension_test

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

// tools/test_bundle.py runs this test from the unpacked tree with a disposable
// environment. Never rebuild the commands or import modules from the checkout.
func TestPackagedReference(t *testing.T) {
	if _, err := os.Stat("../../SHA256SUMS"); os.IsNotExist(err) {
		t.Skip("use make test-bundle to stage the verified archive")
	} else {
		must(t, err)
	}
	dir, err := filepath.Abs("../../bin")
	must(t, err)
	h := newHarness(t, dir, os.Environ()...)
	watch := h.command("deye-monitor", "watch", "--json")
	records := h.stream(watch)
	absent := func() {
		t.Helper()
		r := decode[object](t, h.line(records))
		if !reflect.DeepEqual(r, object{"schema": 1., "type": "service_unavailable"}) {
			t.Fatalf("expected clean service loss, got %v", r)
		}
	}
	absent()

	// Keep both subscriptions alive across SIGTERM. A second run must start
	// empty, not replay an old confirmation or suppress a new one at the same ID.
	alerts := map[int]string{4: "outage", 6: "voltage", 8: "reconnected"}
	var previous string
	for range 2 {
		daemon := h.daemon()
		owner := ""
		for seq := 1; seq <= 15; seq++ {
			if seq > 1 {
				h.cli("sim", "step")
			}
			s := h.check(owner, "reference", seq, seq == 1, alerts[seq])
			if seq == 1 {
				owner = s.Owner
				if owner == previous {
					t.Fatal("restarted daemon reused its D-Bus owner")
				}
				h.state("reference", "paused")
			} else {
				s.reference(t, seq-1)
			}
			// Unlike a status getter, watch marks only the first record as a
			// baseline and subsequent signal confirmations as live.
			s.Baseline = seq == 1
			if s.Transition != nil {
				s.Transition.Live = true
			}
			if got := decode[snapshot](t, h.line(records)); !reflect.DeepEqual(got, s) {
				t.Fatalf("watch disagrees with status for %s #%d: %+v", owner, seq, got)
			}
		}
		h.state("reference", "completed")
		previous = owner
		must(t, daemon.Process.Signal(syscall.SIGTERM))
		must(t, daemon.Wait())
		absent()
		h.event("absent")
	}
	must(t, watch.Process.Signal(os.Interrupt))
	if extra, err := records.ReadString('\n'); err != io.EOF || extra != "" {
		t.Fatalf("unexpected watch output at shutdown: %q, %v", extra, err)
	}
	must(t, watch.Wait())
	h.control("stop")
	must(t, h.input.Close())
	must(t, h.consumer.Wait())
}
