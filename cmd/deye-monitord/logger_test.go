package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerPreference(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("DEYE_LOGGER_IPV4", "invalid")
	dir := filepath.Join(home, ".config", "deye-monitor")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "logger.ipv4")
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Construct only; no service, bus or polling loop is started.
	write("172.16.0.1\n")
	if _, err := liveSource(nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEYE_LOGGER_IPV4", "10.0.0.1")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	for _, bad := range []string{"", "192.0.2.1", "10.0.0.1:502", "10.0.0.1\n\n", "logger.local"} {
		write(bad)
		if _, err := liveSource(nil); err == nil || bad != "" && strings.Contains(err.Error(), bad) {
			t.Fatal("invalid preference accepted or disclosed")
		}
	}
	write("172.16.0.1")
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := liveSource(nil); err == nil {
		t.Fatal("accepted shared preference")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := liveSource(nil); err != nil {
		t.Fatal("environment fallback failed", err)
	}
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	if _, err := liveSource(nil); err == nil {
		t.Fatal("followed symlink or fell back")
	}
}
