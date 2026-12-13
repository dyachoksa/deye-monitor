package main

import (
	"strings"
	"testing"

	"sdyachok.dev/deye-monitor/internal/simulator"
)

func TestList(t *testing.T) {
	var out strings.Builder
	if err := run(&out, []string{"--list"}); err != nil {
		t.Fatal(err)
	}
	if want := strings.Join(simulator.Names(), "\n") + "\n"; out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestRun(t *testing.T) {
	var out strings.Builder
	for _, args := range [][]string{nil, {"unknown"}, {"--list", "outage"}} {
		if run(&out, args) == nil || out.Len() != 0 {
			t.Fatal("unexpected fallback")
		}
	}
	for _, name := range []string{"reference", "phase-loss"} {
		if err := run(&out, []string{name}); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"SIM:reference", "confirmed: connected -> grid unavailable", "load(W)=stale", "communication lost", "phases(V)=230/0/229"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}
