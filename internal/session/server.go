package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	"sdyachok.dev/deye-monitor/internal/daemon"
	"sdyachok.dev/deye-monitor/internal/simulator"
)

const (
	Name                       = "dev.sdyachok.DeyeMonitor"
	Path       dbus.ObjectPath = "/dev/sdyachok/DeyeMonitor"
	Monitor                    = Name + ".Monitor1"
	Simulation                 = Name + ".Simulation1"
	updated                    = "SnapshotUpdated"
)

var ErrOwned = errors.New(Name + " already has an owner")

type monitor struct{ service *daemon.Service }

func (m monitor) GetSnapshot() (Snapshot, *dbus.Error) { return encode(m.service.Latest()), nil }

type simulation struct {
	ctx     context.Context
	service *daemon.Service
}

func (s simulation) ListScenarios() ([]string, *dbus.Error) { return simulator.Names(), nil }
func (s simulation) GetSimulationStatus() (string, string, *dbus.Error) {
	v := s.service.Status()
	return v.Scenario, v.State, nil
}
func (s simulation) SelectScenario(name string) *dbus.Error { return s.control("SelectScenario", name) }
func (s simulation) Play() *dbus.Error                      { return s.control("Play", "") }
func (s simulation) Pause() *dbus.Error                     { return s.control("Pause", "") }
func (s simulation) Step() *dbus.Error                      { return s.control("Step", "") }
func (s simulation) Restart() *dbus.Error                   { return s.control("Restart", "") }
func (s simulation) control(action, name string) *dbus.Error {
	err := s.service.Control(s.ctx, action, name)
	if errors.Is(err, daemon.ErrScenario) {
		return dbus.NewError(dbus.ErrMsgInvalidArg.Name, []any{err.Error()})
	}
	if err != nil {
		return dbus.MakeFailedError(err)
	}
	return nil
}

func export(conn *dbus.Conn, service *daemon.Service) error {
	m := monitor{service}
	if err := conn.Export(m, Path, Monitor); err != nil {
		return err
	}
	signal := introspect.Signal{Name: updated, Args: []introspect.Arg{{Name: "snapshot", Type: dbus.SignatureOf(Snapshot{}).String()}}}
	node := introspect.Node{Name: string(Path), Interfaces: []introspect.Interface{
		{Name: Monitor, Methods: introspect.Methods(m), Signals: []introspect.Signal{signal}},
	}}
	if service.Status().Scenario != "" {
		s := simulation{conn.Context(), service}
		if err := conn.Export(s, Path, Simulation); err != nil {
			return err
		}
		node.Interfaces = append(node.Interfaces, introspect.Interface{Name: Simulation, Methods: introspect.Methods(s)})
	}
	return conn.Export(introspect.NewIntrospectable(&node), Path, "org.freedesktop.DBus.Introspectable")
}

// Serve owns a private connection. Closing it releases the name and all exports.
func Serve(ctx context.Context, service *daemon.Service) error {
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if address == "" {
		return errors.New("DBUS_SESSION_BUS_ADDRESS is unset; run inside a user session")
	}
	conn, err := dbus.Connect(address, dbus.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("connect to session bus: %w", err)
	}
	defer conn.Close()
	slog.Info("connected to session bus")
	if err := export(conn, service); err != nil {
		return fmt.Errorf("export service: %w", err)
	}
	reply, err := conn.RequestName(Name, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("request bus name: %w", err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return ErrOwned
	}
	slog.Info("service ready", "name", Name, "source", service.Latest().Frame.Source, "sequence", service.Latest().Sequence)
	err = service.Run(conn.Context(), func(p daemon.Publication) error { return conn.Emit(Path, Monitor+"."+updated, encode(p)) })
	if ctx.Err() != nil {
		return nil
	}
	if err != nil {
		return fmt.Errorf("publish snapshot: %w", err)
	}
	return errors.New("session bus disconnected")
}
