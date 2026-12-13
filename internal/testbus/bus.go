//go:build integration

// Package testbus starts isolated session buses for integration tests only.
package testbus

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type Bus struct {
	Ctx              context.Context
	Address, Runtime string
	Process          *os.Process
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func New(t *testing.T) *Bus {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	dir := t.TempDir()
	b := &Bus{Ctx: ctx, Runtime: "XDG_RUNTIME_DIR=" + dir}
	cmd := exec.CommandContext(ctx, "dbus-daemon", "--session", "--address=unix:path="+dir+"/bus", "--nofork", "--print-address=1")
	cmd.Env = append(os.Environ(), b.Runtime)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	check(t, err)
	check(t, cmd.Start())
	b.Process = cmd.Process
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	line, err := bufio.NewReader(out).ReadString('\n')
	check(t, err)
	b.Address = strings.TrimSpace(line)
	if !strings.HasPrefix(b.Address, "unix:") {
		t.Fatalf("unexpected private bus address %q", b.Address)
	}
	return b
}
