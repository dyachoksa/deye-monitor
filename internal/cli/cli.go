// Package cli implements the deye-monitor command line.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime/debug"
	"strconv"
	"strings"

	"sdyachok.dev/deye-monitor/internal/client"
	"sdyachok.dev/deye-monitor/internal/protocol"
)

const rootHelp = `Usage: deye-monitor [command]

  status       Show the latest snapshot (default)
  watch        Follow snapshots and service availability
  diagnostics  Show the service owner, publication and playback status
  sim          List scenarios or control shared simulation playback
  version      Show the client version

Use deye-monitor <command> --help for options. Flags follow the command.`

const simHelp = `Usage: deye-monitor sim <command>

  list         List available scenarios
  status       Show the scenario and playback state
  select NAME  Switch to a scenario and pause
  play         Start or resume playback
  pause        Pause playback
  step         Advance one frame
  restart      Rewind and pause`

var usage = map[string]string{
	"status":      "status [--verbose | --json]",
	"watch":       "watch [--verbose | --json] [--count N]\nN is a positive number of snapshots, including baselines and resets. Lifecycle notices do not count.",
	"diagnostics": "diagnostics [--json]",
	"version":     "version",
	"sim list":    "sim list [--json]",
	"sim status":  "sim status [--json]",
	"sim select":  "sim select NAME",
	"sim play":    "sim play",
	"sim pause":   "sim pause",
	"sim step":    "sim step",
	"sim restart": "sim restart",
}

type options struct {
	command, name, help string
	verbose, asJSON     bool
	count               int
}

func parse(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return options{command: "status"}, nil
	}
	o.command, args = args[0], args[1:]
	if strings.Contains(o.command, " ") {
		return o, fmt.Errorf("unknown command %q; see deye-monitor --help", o.command)
	}
	switch o.command {
	case "-h", "--help":
		return options{help: rootHelp}, nil
	case "sim":
		if len(args) == 0 {
			return o, errors.New("missing sim command; see deye-monitor sim --help")
		}
		if args[0] == "-h" || args[0] == "--help" {
			return options{help: simHelp}, nil
		}
		o.command, args = "sim "+args[0], args[1:]
	}
	syntax, ok := usage[o.command]
	if !ok {
		return o, fmt.Errorf("unknown command %q; see deye-monitor --help", o.command)
	}
	fs := flag.NewFlagSet(o.command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	switch o.command {
	case "watch", "status":
		fs.BoolVar(&o.verbose, "verbose", false, "show measurement details")
		fallthrough
	case "diagnostics", "sim list", "sim status":
		fs.BoolVar(&o.asJSON, "json", false, "write JSON")
	}
	if o.command == "watch" {
		fs.Func("count", "stop after N snapshots", func(s string) error {
			n, err := strconv.Atoi(s)
			if err != nil || n <= 0 {
				return errors.New("expected a positive integer")
			}
			o.count = n
			return nil
		})
	}
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		o.help = "Usage: deye-monitor " + syntax
		if fs.Lookup("verbose") != nil {
			o.help += "\n  --verbose  Include individual readings, quality and ages"
		}
		if fs.Lookup("json") != nil {
			o.help += "\n  --json     Write JSON"
			if o.command == "watch" {
				o.help += " (one object per line)"
			}
		}
		if o.command == "sim select" {
			o.help += "\nUse deye-monitor sim list for available names."
		}
		return o, nil
	} else if err != nil {
		return o, fmt.Errorf("%s: %w", o.command, err)
	}
	if o.verbose && o.asJSON {
		return o, errors.New("choose either --verbose or --json")
	}
	if o.command == "sim select" {
		if fs.NArg() != 1 || fs.Arg(0) == "" {
			return o, errors.New("sim select requires one scenario name")
		}
		o.name = fs.Arg(0)
	} else if fs.NArg() != 0 {
		return o, fmt.Errorf("%s: unexpected argument %q", o.command, fs.Arg(0))
	}
	return o, nil
}

// Run takes arguments without the executable name and returns the process exit code.
func Run(ctx context.Context, args []string, out, stderr io.Writer) int {
	o, err := parse(args)
	if err != nil {
		fmt.Fprintln(stderr, "deye-monitor:", err)
		return 2
	}
	if err := o.run(ctx, out); err != nil {
		fmt.Fprintln(stderr, "deye-monitor:", err)
		return exitCode(err)
	}
	return 0
}

func exitCode(err error) int {
	switch {
	case errors.Is(err, client.ErrBus), errors.Is(err, client.ErrService), errors.Is(err, client.ErrTimeout):
		return 3
	case errors.Is(err, client.ErrUnsupported), errors.Is(err, client.ErrScenario), errors.Is(err, client.ErrCompleted):
		return 4
	default:
		return 1
	}
}

func (o options) run(ctx context.Context, out io.Writer) error {
	if o.help != "" {
		_, err := fmt.Fprintln(out, o.help)
		return err
	}
	switch o.command {
	case "version":
		version := "devel"
		if info, ok := debug.ReadBuildInfo(); ok {
			v := info.Main.Version
			if v != "" && v != "(devel)" && !strings.Contains(v, "+dirty") && !strings.Contains(v, "-0.") && !strings.HasPrefix(v, "v0.0.0-") {
				version = v
			}
		}
		_, err := fmt.Fprintln(out, "deye-monitor", version)
		return err
	case "watch":
		return o.watch(ctx, out, client.Watch)
	}
	c, err := client.Open(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	return o.once(ctx, out, c)
}

func (o options) watch(ctx context.Context, out io.Writer, follow func(context.Context, func(client.Event) error) error) error {
	done := errors.New("snapshot count reached")
	err := follow(ctx, func(e client.Event) error {
		if err := render(out, e, true, o.verbose, o.asJSON); err != nil {
			return err
		}
		if e.Type == "snapshot" && o.count > 0 {
			o.count--
			if o.count == 0 {
				return done
			}
		}
		return nil
	})
	if errors.Is(err, done) || (ctx.Err() != nil && errors.Is(err, ctx.Err())) {
		return nil
	}
	return err
}

type service interface {
	Owner() string
	Snapshot(context.Context) (protocol.Snapshot, error)
	Scenarios(context.Context) ([]string, error)
	Status(context.Context) (string, string, error)
	Control(context.Context, string, string) error
}

type playback struct {
	Scenario string `json:"scenario"`
	State    string `json:"state"`
}

func (o options) once(ctx context.Context, out io.Writer, c service) error {
	switch o.command {
	case "status", "diagnostics":
		s, err := c.Snapshot(ctx)
		if err != nil {
			return err
		}
		if o.command == "diagnostics" {
			return o.diagnostics(ctx, out, c, s)
		}
		return render(out, client.Event{Type: "snapshot", Owner: c.Owner(), Snapshot: s, Baseline: true}, false, o.verbose, o.asJSON)
	case "sim list":
		names, err := c.Scenarios(ctx)
		if err != nil {
			return err
		}
		if o.asJSON {
			if names == nil {
				names = []string{}
			}
			return json.NewEncoder(out).Encode(map[string]any{"schema": 1, "type": "scenarios", "scenarios": names})
		}
		for _, name := range names {
			if _, err := fmt.Fprintln(out, name); err != nil {
				return err
			}
		}
		return nil
	case "sim status":
		name, state, err := c.Status(ctx)
		if err != nil {
			return err
		}
		if o.asJSON {
			return json.NewEncoder(out).Encode(map[string]any{"schema": 1, "type": "simulation", "scenario": name, "state": state})
		}
		_, err = fmt.Fprintf(out, "SIM:%s %s\n", name, state)
		return err
	default:
		action := strings.TrimPrefix(o.command, "sim ")
		if err := c.Control(ctx, action, o.name); err != nil {
			return err
		}
		_, err := fmt.Fprintf(out, "SIM %s: ok\n", strings.TrimSpace(action+" "+o.name))
		return err
	}
}

func (o options) diagnostics(ctx context.Context, out io.Writer, c service, s protocol.Snapshot) error {
	var sim *playback
	name, state, err := c.Status(ctx)
	if err == nil {
		sim = &playback{name, state}
	} else if !errors.Is(err, client.ErrUnsupported) {
		return err
	}
	if o.asJSON {
		return json.NewEncoder(out).Encode(map[string]any{
			"schema": 1, "type": "diagnostics", "owner": c.Owner(), "source": s.Source,
			"sequence": s.Sequence, "published_ms": timestampMS(s.PublishedMS), "evaluated_ms": timestampMS(s.AtMS),
			"health": s.Health, "grid": s.Grid, "simulation": sim,
		})
	}
	health, evaluated := s.Health, "waiting for data"
	if health == "" {
		health = "waiting for data"
	}
	if s.AtMS >= 0 {
		evaluated = fmt.Sprintf("%d ms", s.AtMS)
	}
	status := "unsupported"
	if sim != nil {
		status = name + " " + state
	}
	_, err = fmt.Fprintf(out, "Owner: %s\nSource: %s\nSequence: %s\nPublished: %d ms (Unix)\nEvaluated: %s\nHealth: %s\nGrid: %s\nSimulation: %s\n",
		c.Owner(), s.Source, s.Sequence, s.PublishedMS, evaluated, health, s.Grid, status)
	return err
}
