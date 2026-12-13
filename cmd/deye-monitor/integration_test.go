//go:build integration

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/cli"
	"sdyachok.dev/deye-monitor/internal/testbus"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func runCLI(t *testing.T, ctx context.Context, want int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	code := cli.Run(ctx, args, &out, &stderr)
	if code != want || (out.Len() == 0) != (want != 0) || (stderr.Len() == 0) != (want == 0) {
		t.Fatalf("%v: want exit %d, got %d, stdout %q, stderr %q", args, want, code, out.String(), stderr.String())
	}
	return out.String()
}

func decode[T any](t *testing.T, line string) T {
	t.Helper()
	if !strings.HasSuffix(line, "\n") || strings.Count(line, "\n") != 1 {
		t.Fatalf("expected one JSON line, got %q", line)
	}
	var result T
	must(t, json.Unmarshal([]byte(line), &result))
	return result
}

type reading struct {
	Value    any
	Quality  string
	Observed any `json:"observed_ms"`
}

type change struct {
	From, To string
	Live     bool
}

type snapshot struct {
	Type, Owner, Source, Sequence, Health, Grid string
	Schema                                      int
	Published                                   int64 `json:"published_ms"`
	Evaluated                                   any   `json:"evaluated_ms"`
	Baseline                                    *bool
	Transition                                  json.RawMessage
	Measurements                                map[string]reading
}

func publication(t *testing.T, line string, baseline bool) snapshot {
	t.Helper()
	s := decode[snapshot](t, line)
	if s.Type != "snapshot" || s.Schema != 1 || !strings.HasPrefix(s.Owner, ":") || s.Published <= 0 || s.Baseline == nil || *s.Baseline != baseline || len(s.Transition) == 0 {
		t.Fatalf("invalid publication (want baseline=%t): %s", baseline, line)
	}
	return s
}

func (s snapshot) empty(t *testing.T, seq int, name string) {
	t.Helper()
	if s.Sequence != strconv.Itoa(seq) || s.Source != "SIM:"+name || s.Evaluated != nil || s.Health != "" || s.Grid != "unknown" || string(s.Transition) != "null" || len(s.Measurements) != 17 {
		t.Fatalf("expected empty %s at %d: %+v", name, seq, s)
	}
	for key, r := range s.Measurements {
		if r != (reading{Quality: "unavailable"}) {
			t.Fatalf("%s survived reset: %+v", key, r)
		}
	}
}

func (s snapshot) check(t *testing.T, key string, want reading) {
	t.Helper()
	if got := s.Measurements[key]; got != want {
		t.Fatalf("%s #%s %s: got %+v, want %+v", s.Source, s.Sequence, key, got, want)
	}
}

func next(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	line, err := reader.ReadString('\n')
	must(t, err)
	return line
}

func start(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	cmd.Stderr = os.Stderr
	must(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
}

func terminate(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	must(t, cmd.Process.Signal(syscall.SIGTERM))
	must(t, cmd.Wait())
}

func TestCommandLine(t *testing.T) {
	dir := t.TempDir()
	buildCtx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	build := exec.CommandContext(buildCtx, "go", "build", "-o", dir, ".", "../deye-monitord")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	bus := testbus.New(t)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", bus.Address)
	t.Setenv("XDG_RUNTIME_DIR", strings.TrimPrefix(bus.Runtime, "XDG_RUNTIME_DIR="))
	ctx := bus.Ctx
	daemon := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, filepath.Join(dir, "deye-monitord"), "--simulate", "reference", "--paused", "--interval", "1h")
		start(t, cmd)
		return cmd
	}
	binary := filepath.Join(dir, "deye-monitor")
	runCLI(t, ctx, 3, "status", "--json")
	for _, args := range [][]string{{"version"}, {"--help"}, {"status", "--json"}, {"bad"}} {
		cmd := exec.CommandContext(ctx, binary, args...)
		var out, diagnostic bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &diagnostic
		code := 0
		switch args[0] {
		case "status":
			code = 3
		case "bad":
			code = 2
		default:
			cmd.Env = append(os.Environ(), "DBUS_SESSION_BUS_ADDRESS=")
		}
		_ = cmd.Run()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || (out.Len() == 0) != (code != 0) || (diagnostic.Len() == 0) != (code == 0) {
			t.Fatalf("%v: %v stdout=%q stderr=%q", args, cmd.ProcessState, out.String(), diagnostic.String())
		}
	}

	// Two owner baselines, two complete runs and one replay reset. Lifecycle
	// records must not consume the count. Closing the pipe bounds blocked reads.
	r, w := io.Pipe()
	defer r.Close()
	stop := context.AfterFunc(ctx, func() { _ = r.CloseWithError(ctx.Err()) })
	defer stop()
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- cli.Run(ctx, []string{"watch", "--json", "--count", "31"}, w, &stderr)
		_ = w.Close()
	}()
	stream := bufio.NewReader(r)
	unavailable := func() {
		t.Helper()
		line := next(t, stream)
		if decode[struct{ Type string }](t, line).Type != "service_unavailable" {
			t.Fatalf("expected service loss, got %s", line)
		}
	}
	unavailable()
	first := daemon()
	initial := publication(t, next(t, stream), true)
	initial.empty(t, 1, "reference")
	checkState(t, ctx, "reference", "paused")
	runCLI(t, ctx, 4, "sim", "select", "not-a-scenario")
	checkState(t, ctx, "reference", "paused")
	publication(t, runCLI(t, ctx, 0, "status", "--json"), true).empty(t, 1, "reference")

	process := exec.CommandContext(ctx, binary, "watch", "--json", "--count", "15")
	pipe, err := process.StdoutPipe()
	must(t, err)
	start(t, process)
	records := bufio.NewReader(pipe)
	publication(t, next(t, records), true).empty(t, 1, "reference")
	for pass := range 2 {
		base := 1 + pass*15
		if pass == 1 {
			runCLI(t, ctx, 0, "sim", "play")
			checkState(t, ctx, "reference", "playing")
			publication(t, next(t, stream), false).empty(t, base, "reference")
			runCLI(t, ctx, 0, "sim", "pause")
			checkState(t, ctx, "reference", "paused")
		}
		for frame := 1; frame <= 14; frame++ {
			runCLI(t, ctx, 0, "sim", "step")
			if pass == 0 {
				checkReference(t, publication(t, next(t, records), false), initial.Owner, base+frame, frame)
			}
		}
		if pass == 0 {
			must(t, process.Wait())
		}
		checkState(t, ctx, "reference", "completed")
		runCLI(t, ctx, 4, "sim", "step")
		for frame := 1; frame <= 14; frame++ {
			s := publication(t, next(t, stream), false)
			checkReference(t, s, initial.Owner, base+frame, frame)
		}
		last := publication(t, runCLI(t, ctx, 0, "status", "--json"), true)
		checkReference(t, last, initial.Owner, base+14, 14)
	}
	terminate(t, first)
	unavailable()
	second := daemon()
	fresh := publication(t, next(t, stream), true)
	fresh.empty(t, 1, "reference")
	if fresh.Owner == initial.Owner {
		t.Fatal("owner did not change")
	}
	if extra, err := stream.ReadString('\n'); err != io.EOF || extra != "" {
		t.Fatalf("watch did not finish at count: %q, %v", extra, err)
	}
	if code := <-done; code != 0 || stderr.Len() != 0 {
		t.Fatalf("watch exited %d: %s", code, stderr.String())
	}
	checkClients(t, ctx, binary, fresh.Owner)
	checkScenarios(t, ctx)
	checkBlockedPipe(t, ctx, binary)
	terminate(t, second)
}

func checkState(t *testing.T, ctx context.Context, name, state string) {
	t.Helper()
	got := decode[struct{ Scenario, State string }](t, runCLI(t, ctx, 0, "sim", "status", "--json"))
	if got.Scenario != name || got.State != state {
		t.Fatalf("want %s %s, got %+v", name, state, got)
	}
}

const (
	connected = "connected"
	outage    = "grid unavailable"
	voltage   = "voltage present, disconnected"
)

func checkReference(t *testing.T, s snapshot, owner string, seq, frame int) {
	t.Helper()
	at := float64((frame - 1) * 5000)
	observed, grid, health, quality := at, connected, "online", "valid"
	var want *change
	switch frame {
	case 2, 3:
		grid = outage
		s.check(t, "DischargeW", reading{1200., "valid", at})
	case 4, 5:
		grid = voltage
		s.check(t, "GridV1", reading{230., "valid", at})
	case 9, 10, 11, 12:
		health, observed = "communication lost", 35000
		if frame >= 11 {
			grid, quality = "unknown", "stale"
		}
	}
	switch frame {
	case 3:
		want = &change{connected, outage, true}
	case 5:
		want = &change{outage, voltage, true}
	case 7:
		want = &change{voltage, connected, true}
	}
	var got *change
	must(t, json.Unmarshal(s.Transition, &got))
	if s.Owner != owner || s.Sequence != strconv.Itoa(seq) || s.Source != "SIM:reference" || s.Evaluated != at || s.Grid != grid || s.Health != health || !reflect.DeepEqual(got, want) {
		t.Fatalf("reference frame %d (#%d): %+v transition=%s", frame, seq, s, s.Transition)
	}
	s.check(t, "LoadW", reading{1200., quality, observed})
	solar := 1200.0
	if frame == 2 || frame == 3 {
		solar = 0
		for _, key := range []string{"GridV1", "GridV2", "GridV3"} {
			s.check(t, key, reading{0., quality, observed})
		}
	}
	s.check(t, "SolarW", reading{solar, quality, observed})
	s.check(t, "GridImportW", reading{0., quality, observed})
	s.check(t, "RelayClosed", reading{frame < 2 || frame > 5, quality, observed})
}

func checkClients(t *testing.T, ctx context.Context, binary, owner string) {
	t.Helper()
	for range 3 {
		runCLI(t, ctx, 0, "sim", "step")
	}
	// Join on a retained confirmation. Neither the getter nor the new watch
	// should present it as live; both watchers must see the next confirmation.
	var clients []*exec.Cmd
	var readers []*bufio.Reader
	for range 2 {
		cmd := exec.CommandContext(ctx, binary, "watch", "--json")
		pipe, err := cmd.StdoutPipe()
		must(t, err)
		start(t, cmd)
		reader := bufio.NewReader(pipe)
		s := publication(t, next(t, reader), true)
		var retained change
		must(t, json.Unmarshal(s.Transition, &retained))
		if s.Owner != owner || s.Sequence != "4" || retained != (change{connected, outage, false}) {
			t.Fatalf("unexpected baseline: %+v %s", s, s.Transition)
		}
		clients = append(clients, cmd)
		readers = append(readers, reader)
	}
	for frame := 4; frame <= 5; frame++ {
		runCLI(t, ctx, 0, "sim", "step")
		for _, reader := range readers {
			checkReference(t, publication(t, next(t, reader), false), owner, frame+1, frame)
		}
	}
	for _, cmd := range clients {
		terminate(t, cmd)
	}
	for _, args := range [][]string{nil, {"status", "--verbose"}, {"diagnostics"}} {
		if out := runCLI(t, ctx, 0, args...); !strings.Contains(out, "SIM") {
			t.Fatalf("%v omitted simulation marker: %s", args, out)
		}
	}
	d := decode[struct {
		Type, Owner, Source, Sequence, Grid string
		Simulation                          struct{ Scenario, State string }
	}](t, runCLI(t, ctx, 0, "diagnostics", "--json"))
	if d.Type != "diagnostics" || d.Owner != owner || d.Source != "SIM:reference" || d.Sequence != "6" || d.Grid != voltage || d.Simulation.Scenario != "reference" || d.Simulation.State != "paused" {
		t.Fatalf("unexpected monitoring or playback diagnostics: %+v", d)
	}

	// Close the reader before starting so the very first write fails.
	r, w, err := os.Pipe()
	must(t, err)
	defer w.Close()
	must(t, r.Close())
	cmd := exec.CommandContext(ctx, binary, "status", "--json")
	cmd.Stdout = w
	err = cmd.Run()
	if cmd.ProcessState == nil || (cmd.ProcessState.ExitCode() != 1 && cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGPIPE) {
		t.Fatalf("expected output failure or SIGPIPE, got %v", err)
	}
}

func checkScenarios(t *testing.T, ctx context.Context) {
	t.Helper()
	cases := []struct {
		name              string
		steps             int
		grid, health, key string
		want              reading
	}{
		{"normal", 1, connected, "online", "GridImportW", reading{800., "valid", 0.}},
		{"zero-import", 2, connected, "online", "GridImportW", reading{0., "valid", 5000.}},
		{"outage", 3, outage, "online", "RelayClosed", reading{false, "valid", 10000.}},
		{"voltage-return", 3, voltage, "online", "GridV2", reading{231., "valid", 10000.}},
		{"reconnection", 7, connected, "online", "RelayClosed", reading{true, "valid", 30000.}},
		{"charging", 2, connected, "online", "BatteryA", reading{-20., "valid", 5000.}},
		{"discharging", 2, connected, "online", "BatteryA", reading{16., "valid", 5000.}},
		{"low-battery", 1, connected, "online", "BatteryPercent", reading{9., "valid", 0.}},
		{"solar", 3, connected, "online", "GridExportW", reading{600., "valid", 10000.}},
		{"phase-loss", 2, voltage, "online", "GridV2", reading{0., "valid", 5000.}},
		{"partial", 4, connected, "online", "BatteryPercent", reading{65., "stale", 0.}},
		{"timeout", 2, connected, "communication lost", "LoadW", reading{1200., "valid", 0.}},
		{"loss", 5, "unknown", "communication lost", "LoadW", reading{1200., "stale", 0.}},
		{"recovery", 6, connected, "online", "LoadW", reading{1200., "valid", 25000.}},
		{"reference", 1, connected, "online", "SolarW", reading{1200., "valid", 0.}},
	}
	list := decode[struct{ Scenarios []string }](t, runCLI(t, ctx, 0, "sim", "list", "--json"))
	if len(list.Scenarios) != len(cases) {
		t.Fatalf("unexpected scenarios: %v", list.Scenarios)
	}
	for _, tc := range cases {
		if !slices.Contains(list.Scenarios, tc.name) {
			t.Fatal("missing scenario", tc.name)
		}
		runCLI(t, ctx, 0, "sim", "select", tc.name)
		checkState(t, ctx, tc.name, "paused")
		for range tc.steps {
			runCLI(t, ctx, 0, "sim", "step")
		}
		s := publication(t, runCLI(t, ctx, 0, "status", "--json"), true)
		if s.Source != "SIM:"+tc.name || s.Health != tc.health || s.Grid != tc.grid || s.Evaluated != float64((tc.steps-1)*5000) {
			t.Fatalf("%s: %+v", tc.name, s)
		}
		s.check(t, tc.key, tc.want)
		if tc.name == "outage" {
			var retained change
			must(t, json.Unmarshal(s.Transition, &retained))
			if retained != (change{connected, outage, false}) {
				t.Fatalf("getter transition: %s", s.Transition)
			}
		}
	}
	before := publication(t, runCLI(t, ctx, 0, "status", "--json"), true)
	seq, err := strconv.Atoi(before.Sequence)
	must(t, err)
	runCLI(t, ctx, 0, "sim", "restart")
	publication(t, runCLI(t, ctx, 0, "status", "--json"), true).empty(t, seq+1, "reference")
	checkState(t, ctx, "reference", "paused")
}

func checkBlockedPipe(t *testing.T, ctx context.Context, binary string) {
	t.Helper()
	cmd := exec.CommandContext(ctx, binary, "watch", "--json")
	r, w, err := os.Pipe()
	must(t, err)
	defer r.Close()
	defer w.Close()
	cmd.Stdout = w
	start(t, cmd)
	publication(t, next(t, bufio.NewReader(r)), true)
	// The simulator is paused. Fill the pipe exactly, then publish without
	// reading. Use the kernel's actual capacity, not an assumed page size.
	capacity, _, errno := syscall.Syscall(syscall.SYS_FCNTL, w.Fd(), syscall.F_GETPIPE_SZ, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	_, err = w.Write(make([]byte, capacity))
	must(t, err)
	runCLI(t, ctx, 0, "sim", "restart")
	runCLI(t, ctx, 0, "sim", "step")
	terminate(t, cmd)
}
