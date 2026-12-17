// Command deye-monitord publishes local telemetry on the user's session bus.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/session"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	flags := flag.NewFlagSet("deye-monitord", flag.ContinueOnError)
	var name string
	selected := false
	flags.Func("simulate", "required simulation `scenario` (e.g. reference)", func(value string) error {
		if selected {
			return errors.New("select a source only once")
		}
		name, selected = value, true
		return nil
	})
	interval := flags.Duration("interval", telemetry.PollInterval, "wall time between simulated frames")
	paused := flags.Bool("paused", false, "start before the first observation")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		slog.Error("unexpected positional arguments")
		return 2
	}
	service, err := daemon.NewSimulation(name, *interval, *paused)
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	slog.Info("starting service", "source", service.Latest().Frame.Source, "interval", *interval, "paused", *paused)
	if err := session.Serve(ctx, service); err != nil && ctx.Err() == nil {
		slog.Error("service failed", "error", err)
		if errors.Is(err, session.ErrOwned) {
			return 2
		}
		return 1
	}
	slog.Info("service stopped")
	return 0
}
