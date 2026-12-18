package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestConfiguration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	const live = "--live-sg05lp3"
	t.Setenv("DEYE_LOGGER_IPV4", "")
	for _, args := range [][]string{
		nil,
		{live}, {live + "=false"},
		{live, "--unit", "2"}, {live, "--port", "502"}, {live, "extra"},
		{"--simulate", "missing"},
		{"--simulate", "reference", "extra"},
		{"--interval", "0", "--simulate", "reference"},
		{"--hardware"},
		{"--version", "--simulate", "reference"},
		{"--version", live},
		{"--version", "extra"},
		{"--simulate", "sg05lp3-plan"},
		{"--simulate", "sg05lp3-replay"},
		{"--profile", "sg05lp3"},
		{"--logger", "127.0.0.1:502"},
		{"--modbus-tcp"},
		{"--simulate", "reference", "--modbus-tcp"},
		{"--simulate", "reference", "--simulate", "outage"},
		{"--interval", "bad"},
	} {
		if code := run(args); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	t.Setenv("DEYE_LOGGER_IPV4", "10.0.0.1")
	if run(nil) != 2 {
		t.Fatal("environment selected a source")
	}
	if run([]string{"--version"}) != 0 || run([]string{"--help"}) != 0 || run([]string{"--simulate", "reference"}) != 1 {
		t.Fatal("unexpected help or missing bus exit status")
	}
}

func TestPrivateRelayRecording(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("DEYE_LOGGER_IPV4", "10.0.0.1")
	const live = "--live-sg05lp3"
	const record = "--record-relays"
	path := filepath.Join(dir, "relay.jsonl")
	deny := func(context.Context, *daemon.Service) error { t.Fatal("unexpected service"); return nil }
	for _, args := range [][]string{{record, path}, {"--simulate", "reference", record, path}, {live, record, "relative"}, {live, record, path, record, path}, {live, record, path, "--paused=false"}, {live, record, path, "--interval=5s"}} {
		if runWithService(args, deny) != 2 {
			t.Fatal(args)
		}
	}
	if code := runWithService([]string{live, record, path}, func(_ context.Context, s *daemon.Service) error {
		if s.Latest().Frame.Grid != telemetry.Unknown {
			t.Fatal("unexpected grid state")
		}
		return nil
	}); code != 0 {
		t.Fatal(code)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 || info.Size() != 0 {
		t.Fatal(info, err)
	}
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, path + ".link"} {
		if runWithService([]string{live, record, p}, deny) != 2 {
			t.Fatal(p)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "keep" {
		t.Fatal(string(b), err)
	}
}

func TestLiveSelection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("DEYE_LOGGER_IPV4", "10.0.0.1")
	const live = "--live-sg05lp3"
	for _, args := range [][]string{
		{live, live}, {live, "--paused=false"}, {"--interval=5s", live},
		{live, "--version"}, {"--version=false", live},
		{live, "--simulate", "reference"}, {"--simulate", "reference", live},
	} {
		if runWithService(args, func(context.Context, *daemon.Service) error { t.Fatal("unexpected service", args); return nil }) != 2 {
			t.Fatal(args)
		}
	}
	called := false
	code := runWithService([]string{live}, func(ctx context.Context, s *daemon.Service) error {
		called = true
		f := s.Latest().Frame
		if f.Source != "LIVE:SG05LP3" || f.Grid != telemetry.Unknown || s.Status() != (daemon.Status{}) || s.Control(ctx, "Play", "") == nil {
			t.Fatal(f)
		}
		return nil
	})
	if !called || code != 0 {
		t.Fatal(called, code)
	}
}
