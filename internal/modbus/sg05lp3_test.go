package modbus

import (
	"testing"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

func TestSG05LP3RelayFlags(t *testing.T) {
	at := time.Unix(100, 0)
	for _, tc := range []struct {
		flags  string
		closed bool
	}{
		{"0001", false}, {"0009", false}, {"0005", true}, {"000d", true},
		{"0089", false}, {"0105", true}, {"019b", false}, {"019f", true},
	} {
		c := sg05lp3Cycle{552: {raw(tc.flags), at}}
		if got := c.decode().RelayClosed; got != telemetry.Sample(tc.closed, at) {
			t.Errorf("%s: %+v", tc.flags, got)
		}
		m, err := (restrictedSG05LP3{candidate: c}).Read(t.Context())
		if err != nil || m.RelayClosed != (telemetry.Reading[bool]{}) {
			t.Fatalf("%s escaped verification gate: %+v, %v", tc.flags, m.RelayClosed, err)
		}
	}
	for _, flags := range []string{"", "04", "000400", "0024", "0044", "0204", "8004", "ffff"} {
		got := gridRelay(sg05lp3Payload{raw(flags), at})
		if got != (telemetry.Reading[bool]{At: at, Quality: telemetry.Invalid}) {
			t.Errorf("%s: %+v", flags, got)
		}
	}
}
