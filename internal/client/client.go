// Package client reads the local Deye Monitor session service. It does not
// acquire or interpret telemetry. Each Client is bound to one unique owner.
package client

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"sdyachok.dev/deye-monitor/internal/protocol"
)

const (
	timeout = 5 * time.Second
	bus     = "org.freedesktop.DBus"
	getter  = protocol.Monitor + ".GetSnapshot"
)

var (
	ErrBus         = errors.New("session bus unavailable; check DBUS_SESSION_BUS_ADDRESS in your user session")
	ErrService     = errors.New("deye-monitord unavailable; start it or inspect systemctl --user status deye-monitord.service")
	ErrTimeout     = errors.New("session request timed out; check deye-monitord before retrying")
	ErrUnsupported = errors.New("simulation controls are unavailable for this source")
	ErrScenario    = errors.New("unknown scenario; see deye-monitor sim list")
	ErrCompleted   = errors.New("scenario completed; use sim play or sim restart")
	ErrProtocol    = errors.New("incompatible monitoring service response; check the daemon version")
)

type Client struct {
	conn    *dbus.Conn
	owner   string
	signals *inbox
	lookup  dbus.Sequence
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) Owner() string { return c.owner }

// godbus.Dial does not accept a dial context. Use a local Unix socket so the
// deadline also covers a full listen backlog, authentication and Hello.
func socket(address string) string {
	for entry := range strings.SplitSeq(address, ";") {
		fields, ok := strings.CutPrefix(entry, "unix:")
		if !ok {
			continue
		}
		for field := range strings.SplitSeq(fields, ",") {
			key, raw, _ := strings.Cut(field, "=")
			value, err := dbus.UnescapeBusAddressValue(raw)
			if err != nil || value == "" {
				continue
			}
			switch key {
			case "path":
				return value
			case "abstract":
				return "@" + value
			}
		}
	}
	return ""
}

func connect(parent context.Context) (*Client, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	address := socket(os.Getenv("DBUS_SESSION_BUS_ADDRESS"))
	if address == "" {
		return nil, ErrBus
	}
	raw, err := new(net.Dialer).DialContext(ctx, "unix", address)
	if err != nil {
		return nil, failure(ctx, err, ErrBus)
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	signals := newInbox()
	conn, err := dbus.NewConn(raw, dbus.WithContext(parent), dbus.WithSignalHandler(signals))
	if err != nil {
		raw.Close()
		return nil, ErrBus
	}
	if err = conn.Auth(nil); err == nil {
		err = conn.Hello()
	}
	if err == nil {
		err = conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(bus), dbus.WithMatchInterface(bus), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, protocol.Name))
	}
	if err != nil {
		conn.Close()
		return nil, failure(ctx, err, ErrBus)
	}
	return &Client{conn: conn, signals: signals}, nil
}

func (c *Client) discover(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	call := c.conn.BusObject().CallWithContext(ctx, bus+".GetNameOwner", 0, protocol.Name)
	c.lookup = call.ResponseSequence
	if call.Err != nil {
		return failure(ctx, call.Err, ErrBus)
	}
	if call.Store(&c.owner) != nil || !strings.HasPrefix(c.owner, ":") {
		return ErrProtocol
	}
	return c.check()
}

// Open never requests activation. The caller must Close the returned client.
func Open(ctx context.Context) (*Client, error) {
	c, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	if err = c.discover(ctx); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func failure(ctx context.Context, err, fallback error) error {
	if ctx.Err() == context.Canceled {
		return context.Canceled
	}
	if ctx.Err() == context.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded) {
		return ErrTimeout
	}
	var remote dbus.Error
	if errors.As(err, &remote) {
		switch remote.Name {
		case bus + ".Error.NameHasNoOwner", bus + ".Error.ServiceUnknown", bus + ".Error.NoReply":
			return ErrService
		case bus + ".Error.UnknownInterface", bus + ".Error.UnknownMethod":
			return ErrUnsupported
		case bus + ".Error.InvalidArgs":
			return ErrScenario
		case bus + ".Error.Failed":
			return ErrCompleted
		}
	}
	return fallback
}

// Only interpret application-specific failures for the methods that define them.
func callFailure(ctx context.Context, method string, err error) error {
	result := failure(ctx, err, ErrProtocol)
	switch result {
	case ErrUnsupported:
		if method == getter {
			return ErrProtocol
		}
	case ErrScenario:
		if method != protocol.Simulation+".SelectScenario" {
			return ErrProtocol
		}
	case ErrCompleted:
		if method != protocol.Simulation+".Step" {
			return ErrProtocol
		}
	}
	return result
}

func (c *Client) request(parent context.Context, method string, args []any, dest ...any) error {
	if err := c.check(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	pending := c.conn.Object(c.owner, protocol.Path).GoWithContext(ctx, method, dbus.FlagNoAutoStart, nil, args...)
	for {
		select {
		case <-c.signals.changed:
			if err := c.check(); err != nil {
				return err
			}
		case call := <-pending.Done:
			if err := c.check(); err != nil {
				return err
			}
			if call.Err != nil {
				return callFailure(ctx, method, call.Err)
			}
			if call.Store(dest...) != nil {
				return ErrProtocol
			}
			return nil
		}
	}
}

func sequence(s string) (uint64, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 || s[0] == '0' {
		return 0, ErrProtocol
	}
	return n, nil
}

func (c *Client) Snapshot(ctx context.Context) (s protocol.Snapshot, err error) {
	if err = c.request(ctx, getter, nil, &s); err == nil {
		_, err = sequence(s.Sequence)
	}
	return
}

func (c *Client) Scenarios(ctx context.Context) (names []string, err error) {
	err = c.request(ctx, protocol.Simulation+".ListScenarios", nil, &names)
	return
}

func (c *Client) Status(ctx context.Context) (name, state string, err error) {
	err = c.request(ctx, protocol.Simulation+".GetSimulationStatus", nil, &name, &state)
	return
}

func (c *Client) Control(ctx context.Context, action, name string) error {
	var args []any
	var method string
	switch action {
	case "select":
		method = "SelectScenario"
		args = []any{name}
	case "play":
		method = "Play"
	case "pause":
		method = "Pause"
	case "step":
		method = "Step"
	case "restart":
		method = "Restart"
	default:
		return ErrUnsupported
	}
	return c.request(ctx, protocol.Simulation+"."+method, args)
}
