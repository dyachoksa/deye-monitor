package modbus

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func privateLogger(ip netip.Addr) bool {
	return ip.Is4() && ip.IsPrivate()
}

// NewLiveSG05LP3 validates configuration only. Read is called by the
// paced daemon after it has acquired the session bus name.
func NewLiveSG05LP3(address string) (telemetry.Source, error) {
	return newLiveSG05LP3(address, new(net.Dialer).DialContext)
}

func newLiveSG05LP3(address string, dial dialFunc) (telemetry.Source, error) {
	ip, err := netip.ParseAddr(address)
	if err != nil || !privateLogger(ip) {
		return nil, errors.New("expected a numeric RFC 1918 IPv4 address without a port")
	}
	s := &liveSG05LP3{pacedSource: pacedSource{
		transport: transport{live: true, address: netip.AddrPortFrom(ip, 502).String(), unit: 1, now: time.Now},
		core:      sg05lp3Core, exchange: sg05lp3Grid,
	}, dial: dial}
	return restrictedSG05LP3{candidate: s}, nil
}

type liveSG05LP3 struct {
	pacedSource
	dial dialFunc
}

func (*liveSG05LP3) ID() string { return "LIVE:SG05LP3" }

func (s *liveSG05LP3) Read(ctx context.Context) (telemetry.Measurements, error) {
	return s.read(ctx, s.dial)
}

// Even a short clock discontinuity invalidates the pending exchange slot.
func (s *liveSG05LP3) ResetAcquisition() { s.lastCore = time.Time{} }
