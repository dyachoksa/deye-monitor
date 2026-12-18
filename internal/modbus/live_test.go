package modbus

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestLiveConfiguration(t *testing.T) {
	for _, address := range []string{"", "logger.local", "10.0.0.1:502", "10.0.0.1\n", "127.0.0.1", "0.0.0.0", "169.254.0.1", "100.64.0.1", "172.32.0.1", "192.0.2.1", "224.0.0.1", "::ffff:10.0.0.1", "fd00::1"} {
		src, err := NewLiveSG05LP3(address, nil)
		if err == nil || src != nil || address != "" && strings.Contains(err.Error(), address) {
			t.Errorf("accepted or disclosed %q: %v", address, err)
		}
	}
	for _, address := range []string{"10.0.0.1", "172.16.0.1", "192.168.0.1"} {
		src, err := NewLiveSG05LP3(address, nil)
		if err != nil || src.ID() != "LIVE:SG05LP3" {
			t.Fatal(err)
		}
	}
}

// Verify the live transport's intended destination, then use only net.Pipe.
func offlineLive(t *testing.T, peer dialFunc) telemetry.Source {
	t.Helper()
	return offlineRecording(t, peer, nil)
}

func offlineRecording(t *testing.T, peer dialFunc, record io.Writer) telemetry.Source {
	t.Helper()
	src, err := newLiveSG05LP3("10.0.0.1", func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "10.0.0.1:502" || network != "tcp" {
			t.Errorf("unexpected destination %s %s", network, address)
		}
		return peer(ctx, network, local)
	}, record)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestLiveShortResume(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		src := offlineLive(t, scriptedDial(t, coreSteps))
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		for range 2 {
			m, err := src.Read(ctx)
			if err != nil || m.LoadW.Value != 650 || m.RelayClosed.Quality != telemetry.Valid || !m.RelayClosed.Value {
				t.Fatal(m, err)
			}
			time.Sleep(5 * time.Second)
			src.(interface{ ResetAcquisition() }).ResetAcquisition()
		}
	})
}
