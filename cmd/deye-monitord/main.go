// Command deye-monitord publishes local telemetry on the user's session bus.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"sdyachok.dev/deye-monitor/internal/buildinfo"
	"sdyachok.dev/deye-monitor/internal/daemon"

	"sdyachok.dev/deye-monitor/internal/session"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int { return runWithService(args, session.Serve) }

func runWithService(args []string, serve func(context.Context, *daemon.Service) error) int {
	flags := flag.NewFlagSet("deye-monitord", flag.ContinueOnError)
	// The flag package echoes invalid arguments, which may include a private endpoint.
	flags.SetOutput(io.Discard)
	var version bool
	flags.BoolFunc("version", "print the daemon build and exit", func(value string) error {
		if len(args) != 1 || value != "true" {
			return errors.New("use --version alone")
		}
		version = true
		return nil
	})
	var recordPath string
	flags.Func("record-relays", "record passive live relay changes to a new private absolute `file`", func(path string) error {
		if recordPath != "" || !filepath.IsAbs(path) {
			return errors.New("expected one absolute path")
		}
		recordPath = path
		return nil
	})
	var name string
	selected, live := false, false
	flags.BoolFunc("live-sg05lp3", "read local SG05LP3 using Preferences or DEYE_LOGGER_IPV4 (no grid alerts)", func(value string) error {
		if selected || value != "true" {
			return errors.New("select one source without a flag value")
		}
		selected, live = true, true
		return nil
	})
	flags.Func("simulate", "simulation `scenario` (e.g. reference)", func(value string) error {
		if selected {
			return errors.New("select a source only once")
		}
		name, selected = value, true
		return nil
	})
	interval := flags.Duration("interval", telemetry.PollInterval, "wall time between simulated frames")
	paused := flags.Bool("paused", false, "pause simulation before the first observation")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(os.Stderr)
			flags.Usage()
			return 0
		}
		slog.Error("invalid daemon arguments; see --help")
		return 2
	}
	if flags.NArg() != 0 {
		slog.Error("unexpected positional arguments")
		return 2
	}
	if version {
		fmt.Println("deye-monitord", buildinfo.String())
		return 0
	}
	var service *daemon.Service
	var err error
	if !selected {
		slog.Error("select --simulate SCENARIO or --live-sg05lp3")
		return 2
	}
	if recordPath != "" && !live {
		slog.Error("--record-relays requires --live-sg05lp3")
		return 2
	}
	if live {
		allowed := 1
		if recordPath != "" {
			allowed++
		}
		if flags.NFlag() != allowed {
			slog.Error("--paused and --interval require simulation")
			return 2
		}
		var record io.Writer
		if recordPath != "" {
			file, openErr := os.OpenFile(recordPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if openErr != nil {
				slog.Error("cannot create private relay recording; choose a new file in a writable directory")
				return 2
			}
			defer file.Close()
			record = file
		}
		source, configErr := liveSource(record)
		if configErr != nil {
			slog.Error("invalid live configuration", "error", configErr)
			return 2
		}
		service, err = daemon.NewPacedPolling(source)
	} else {
		service, err = daemon.NewSimulation(name, *interval, *paused)
	}
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	slog.Info("starting service", "source", service.Latest().Frame.Source)
	if err := serve(ctx, service); err != nil && ctx.Err() == nil {
		slog.Error("service failed", "error", err)
		if errors.Is(err, session.ErrOwned) {
			return 2
		}
		return 1
	}
	slog.Info("service stopped")
	return 0
}
