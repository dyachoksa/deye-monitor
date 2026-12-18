package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"

	"sdyachok.dev/deye-monitor/internal/buildinfo"
	"sdyachok.dev/deye-monitor/internal/client"
	"sdyachok.dev/deye-monitor/internal/protocol"
)

func TestOffline(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	for _, command := range []string{"", "sim", "status", "watch", "diagnostics", "version", "sim list", "sim status", "sim select", "sim play", "sim pause", "sim step", "sim restart"} {
		for _, help := range []string{"-h", "--help"} {
			var out, stderr bytes.Buffer
			args := append(strings.Fields(command), help)
			code := Run(t.Context(), args, &out, &stderr)
			if code != 0 || stderr.Len() != 0 || !strings.HasPrefix(out.String(), "Usage: deye-monitor") {
				t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out.String(), stderr.String())
			}
		}
	}
	for _, arg := range []string{"version", "--version"} {
		var out, stderr bytes.Buffer
		if code := Run(t.Context(), []string{arg}, &out, &stderr); code != 0 || out.String() != "deye-monitor "+buildinfo.String()+"\n" || stderr.Len() != 0 {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", arg, code, out.String(), stderr.String())
		}
	}
}

func TestCommandErrors(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	for code, commands := range map[int][]string{
		2: {"bad", "--json status", "version --json", "status --verbose --json", "status --count 2", "status extra", "watch --count", "watch --count=0", "watch --count -1", "watch --count 1.5", "watch --json --verbose", "diagnostics --verbose", "sim", "sim bad", "sim list --verbose", "sim status extra", "sim select", "sim select a b", "sim step --json", "sim restart extra"},
		3: {"", "status --json", "diagnostics --json", "sim list", "sim select reference"},
	} {
		for _, command := range commands {
			var out, stderr bytes.Buffer
			got := Run(t.Context(), strings.Fields(command), &out, &stderr)
			if got != code || out.Len() != 0 || !strings.HasPrefix(stderr.String(), "deye-monitor: ") || strings.Count(stderr.String(), "\n") != 1 {
				t.Errorf("%q: want exit %d, got %d, stdout %q, stderr %q", command, code, got, out.String(), stderr.String())
			}
		}
	}
}

func TestExitCode(t *testing.T) {
	for code, errs := range map[int][]error{
		1: {io.ErrClosedPipe, errors.New("invalid reply")},
		3: {client.ErrBus, client.ErrService, client.ErrTimeout},
		4: {client.ErrUnsupported, client.ErrScenario, client.ErrCompleted},
	} {
		for _, err := range errs {
			if got := exitCode(fmt.Errorf("call: %w", err)); got != code {
				t.Errorf("%v: got %d, want %d", err, got, code)
			}
		}
	}
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestOutputFailure(t *testing.T) {
	var stderr bytes.Buffer
	if code := Run(t.Context(), []string{"--help"}, brokenOutput{}, &stderr); code != 1 || !strings.Contains(stderr.String(), io.ErrClosedPipe.Error()) {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	for _, command := range []string{"status", "diagnostics", "diagnostics --json", "sim list", "sim status --json", "sim play"} {
		o := parseCommand(t, command)
		if err := o.once(t.Context(), brokenOutput{}, &fakeService{}); !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("%s: %v", command, err)
		}
	}
}

type fakeService struct {
	calls []string
	err   error
}

func (*fakeService) Owner() string { return ":1.5" }

func (c *fakeService) Snapshot(context.Context) (protocol.Snapshot, error) {
	c.calls = append(c.calls, "snapshot")
	return protocol.Snapshot{Sequence: "7", PublishedMS: 123, Source: "SIM:reference", AtMS: -1, Grid: "unknown"}, nil
}

func (c *fakeService) Scenarios(context.Context) ([]string, error) {
	c.calls = append(c.calls, "list")
	return []string{"reference", "phase-loss"}, c.err
}

func (c *fakeService) Status(context.Context) (string, string, error) {
	c.calls = append(c.calls, "status")
	return "reference", "paused", c.err
}

func (c *fakeService) Control(_ context.Context, action, name string) error {
	c.calls = append(c.calls, action+":"+name)
	return c.err
}

func parseCommand(t *testing.T, command string) options {
	t.Helper()
	o, err := parse(strings.Fields(command))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestOneShot(t *testing.T) {
	for _, tc := range []struct{ command, calls, contains string }{
		{"", "snapshot", "SIM:reference"},
		{"status --verbose", "snapshot", "SIM:reference"},
		{"diagnostics", "snapshot,status", "Simulation: reference paused"},
		{"sim list", "list", "reference\nphase-loss\n"},
		{"sim status", "status", "SIM:reference paused"},
		{"sim select reference", "select:reference", "SIM select reference: ok"},
		{"sim play", "play:", "SIM play: ok"},
		{"sim pause", "pause:", "SIM pause: ok"},
		{"sim step", "step:", "SIM step: ok"},
		{"sim restart", "restart:", "SIM restart: ok"},
	} {
		var c fakeService
		var out bytes.Buffer
		err := parseCommand(t, tc.command).once(t.Context(), &out, &c)
		if err != nil || strings.Join(c.calls, ",") != tc.calls || !strings.Contains(out.String(), tc.contains) {
			t.Errorf("%q: calls %v, output %q, error %v", tc.command, c.calls, out.String(), err)
		}
	}
}

func TestSimulationAndDiagnosticsJSON(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{"sim list", `{"schema":1,"type":"scenarios","scenarios":["reference","phase-loss"]}`},
		{"sim status", `{"schema":1,"type":"simulation","scenario":"reference","state":"paused"}`},
		{"diagnostics", `{"schema":1,"type":"diagnostics","owner":":1.5","sequence":"7","source":"SIM:reference","published_ms":123,"evaluated_ms":null,"health":"","grid":"unknown","simulation":{"scenario":"reference","state":"paused"}}`},
	} {
		var out bytes.Buffer
		if err := parseCommand(t, tc.command+" --json").once(t.Context(), &out, &fakeService{}); err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if json.Unmarshal(out.Bytes(), &got) != nil || json.Unmarshal([]byte(tc.want), &want) != nil || !reflect.DeepEqual(got, want) || !strings.HasSuffix(out.String(), "\n") {
			t.Errorf("%s: got %q, want %s", tc.command, out.String(), tc.want)
		}
	}
}

func TestOptionalPlayback(t *testing.T) {
	for _, command := range []string{"diagnostics --json", "sim status", "sim step"} {
		for _, failure := range []error{client.ErrUnsupported, client.ErrTimeout} {
			c := &fakeService{err: failure}
			var out bytes.Buffer
			err := parseCommand(t, command).once(t.Context(), &out, c)
			if command == "diagnostics --json" && failure == client.ErrUnsupported {
				if err != nil || !strings.Contains(out.String(), `"simulation":null`) {
					t.Errorf("unsupported diagnostics: %q, %v", out.String(), err)
				}
			} else if !errors.Is(err, failure) || out.Len() != 0 || (command == "sim step" && len(c.calls) != 1) {
				t.Errorf("%s: calls %v, output %q, error %v", command, c.calls, out.String(), err)
			}
		}
	}
}

func TestWatchLimit(t *testing.T) {
	o := parseCommand(t, "watch --json --count 2")
	s, _ := (&fakeService{}).Snapshot(t.Context())
	follow := func(_ context.Context, emit func(client.Event) error) error {
		for _, e := range []client.Event{
			{Type: "service_unavailable"},
			{Type: "snapshot", Owner: ":1.5", Snapshot: s, Baseline: true},
			{Type: "resync"},
			{Type: "snapshot", Owner: ":1.6", Snapshot: s, Baseline: true},
		} {
			if err := emit(e); err != nil {
				return err
			}
		}
		return errors.New("watch did not stop")
	}
	var out bytes.Buffer
	if err := o.watch(t.Context(), &out, follow); err != nil || strings.Count(out.String(), "\n") != 4 {
		t.Fatalf("watch: %q, %v", out.String(), err)
	}
	if err := o.watch(t.Context(), brokenOutput{}, follow); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("watch output error: %v", err)
	}
}

func TestWatchCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stderr bytes.Buffer
	if code := Run(ctx, []string{"watch"}, io.Discard, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("watch: exit %d, stderr %q", code, stderr.String())
	}
}
