// Command sim inspects one finite scenario during development.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"sdyachok.dev/deye-monitor/internal/simulator"
	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func display(r telemetry.Reading[float64]) string {
	switch r.Quality {
	case telemetry.Valid:
		return fmt.Sprintf("%.0f", r.Value)
	case telemetry.Stale:
		return "stale"
	case telemetry.Invalid:
		return "invalid"
	default:
		return "-"
	}
}

func main() {
	if err := run(os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func run(out io.Writer, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: go run ./tools/sim SCENARIO | --list\nscenarios: %s", strings.Join(simulator.Names(), ", "))
	}
	if args[0] == "--list" {
		_, err := fmt.Fprintln(out, strings.Join(simulator.Names(), "\n"))
		return err
	}
	player, err := simulator.New(args[0], telemetry.DefaultPolicy())
	if err != nil {
		return err
	}
	player.Play()
	for !player.Done() {
		s, _, err := player.Tick(context.Background())
		fmt.Fprintf(out, "%s %2ds load(W)=%s import(W)=%s export(W)=%s solar(W)=%s", s.Source, s.At.Unix(), display(s.LoadW), display(s.GridImportW), display(s.GridExportW), display(s.SolarW))
		fmt.Fprintf(out, " battery(%%)=%s charge(W)=%s discharge(W)=%s", display(s.BatteryPercent), display(s.ChargeW), display(s.DischargeW))
		fmt.Fprintf(out, " phases(V)=%s/%s/%s | %s | %s", display(s.GridV[0]), display(s.GridV[1]), display(s.GridV[2]), s.Health, s.Grid)
		if err != nil {
			fmt.Fprintf(out, " (%v)", err)
		}
		if s.Change.To != "" {
			fmt.Fprintf(out, " | confirmed: %s -> %s", s.Change.From, s.Change.To)
		}
		fmt.Fprintln(out)
	}
	return nil
}
