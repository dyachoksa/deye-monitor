package modbus

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

const local = "127.0.0.1:1"

func TestConfiguration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for _, bad := range []func(*source){
		func(s *source) { s.address = "" },
		func(s *source) { s.address = "example.invalid:502" },
		func(s *source) { s.address = "127.0.0.1:0" },
		func(s *source) { s.address = "192.0.2.1:502" },
		func(s *source) { s.unit = 0 },
		func(s *source) { s.unit = 248 },
		func(s *source) { s.blocks[1].count = 126 },
		func(s *source) { s.blocks[0].count = 0 },
		func(s *source) { s.blocks[1].start = 65535 },
		func(s *source) { s.blocks[0].decode = nil },
	} {
		s := fixtureSource(local)
		bad(s)
		if _, err := s.read(ctx, func(context.Context, string, string) (net.Conn, error) { t.Fatal("dial"); return nil, nil }); err == nil {
			t.Fatal("accepted unsafe plan")
		}
	}
	if _, err := fixtureSource(local).Read(context.Background()); err == nil {
		t.Fatal("missing deadline")
	}
	cancel()
	if _, err := fixtureSource(local).Read(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Each Read gets a new stream. Virtual time advances only when all participants block.
type script struct {
	*source
	t    *testing.T
	a, b string
}

func (s script) Read(ctx context.Context) (telemetry.Measurements, error) {
	return s.read(ctx, func(context.Context, string, string) (net.Conn, error) {
		c, peer := net.Pipe()
		go func() {
			defer peer.Close()
			for i, response := range []string{s.a, s.b} {
				var req [12]byte
				if _, err := io.ReadFull(peer, req[:]); err != nil || !bytes.Equal(req[:], raw([]string{requestA, requestB}[i])) {
					s.t.Errorf("request %x: %v", req, err)
					return
				}
				time.Sleep(time.Second)
				if response == "late" {
					time.Sleep(5 * time.Second)
					if _, err := peer.Write(raw(replyB)); err == nil {
						s.t.Error("accepted late response")
					}
					return
				}
				if _, err := peer.Write(raw(response)); err != nil {
					s.t.Error(err)
					return
				}
				if len(response) < len([]string{replyA, replyB}[i]) {
					return
				}
			}
		}()
		return c, nil
	})
}

func TestAcquisition(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &script{fixtureSource(local), t, replyA, replyB}
		p, err := telemetry.NewProcessor(s, time.Now, telemetry.DefaultPolicy())
		if err != nil {
			t.Fatal(err)
		}
		poll := func(failed bool) telemetry.Snapshot {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			f, err := p.Poll(ctx)
			if (err != nil) != failed || (f.Health == telemetry.Lost) != failed || f.Change.To != "" || f.Source != "MODBUS-TCP" {
				t.Fatalf("bad poll %+v %v", f, err)
			}
			return f
		}
		start := time.Now()
		f := poll(false)
		ac := func(v float64) telemetry.Reading[float64] { return telemetry.Sample(v, start.Add(time.Second)) }
		dc := func(v float64) telemetry.Reading[float64] { return telemetry.Sample(v, start.Add(2*time.Second)) }
		want := telemetry.Measurements{
			LoadW:          ac(1200),
			PhaseLoadW:     [3]telemetry.Reading[float64]{ac(300), ac(400), ac(500)},
			GridImportW:    ac(0),
			GridExportW:    ac(100),
			RelayClosed:    telemetry.Sample(true, start.Add(time.Second)),
			GridV:          [3]telemetry.Reading[float64]{ac(230), ac(231), ac(229)},
			GridHz:         ac(50),
			BatteryPercent: dc(65),
			BatteryV:       dc(51.2),
			BatteryA:       dc(-12.3),
			ChargeW:        dc(250),
			DischargeW:     dc(0),
			SolarW:         dc(1500),
		}
		if f.Measurements != want || f.Grid != telemetry.Connected {
			t.Fatalf("unexpected fixture %+v", f)
		}
		for _, bad := range []string{replyB[:22], "000200000003078302", replyB[:16] + "08" + replyB[18:], "late"} {
			s.b = bad
			before := time.Now()
			partial := poll(false)
			if partial.BatteryA != f.BatteryA || partial.SolarW != f.SolarW || !partial.LoadW.At.After(before) {
				t.Fatal(partial)
			}
			if bad == "late" && time.Since(before) != 4*time.Second {
				t.Fatal("renewed deadline")
			}
		}
		time.Sleep(7 * time.Second)
		aged := p.Age()
		if aged.BatteryA.Quality != telemetry.Stale || aged.BatteryA.Value != -12.3 || aged.LoadW.Quality != telemetry.Valid {
			t.Fatal(aged)
		}
		for _, bad := range []string{replyA[:22], "late"} {
			s.a = bad
			lost := poll(true)
			if lost.LoadW.At != aged.LoadW.At || lost.Grid == telemetry.GridUnavailable {
				t.Fatal(lost)
			}
		}
		time.Sleep(15 * time.Second)
		if expired := p.Age(); expired.Grid != telemetry.Unknown || expired.LoadW.Quality != telemetry.Stale || expired.Health != telemetry.Lost {
			t.Fatal(expired)
		}
		s.a, s.b = replyA, replyB
		if recovered := poll(false); recovered.Grid != telemetry.Connected || recovered.BatteryA.Quality != telemetry.Valid {
			t.Fatal(recovered)
		}
		s.a = replyA[:42] + "0000" + replyA[46:]
		if open := poll(false); open.Grid != telemetry.VoltagePresent || open.RelayClosed.Value {
			t.Fatal(open)
		}
		s.a = replyA[:42] + "0002" + replyA[46:]
		s.b = replyB[:18] + "ffff" + replyB[22:]
		if bad := poll(false); bad.Grid != telemetry.Unknown || bad.RelayClosed.Quality != telemetry.Invalid || bad.BatteryPercent.Quality != telemetry.Invalid {
			t.Fatal(bad)
		}
		s.a = replyA[:46] + "0000" + replyA[50:]
		if contradiction := poll(false); contradiction.Grid != telemetry.Unknown {
			t.Fatal(contradiction)
		}
	})
}

func TestBoundaries(t *testing.T) {
	for _, tc := range []struct {
		load, signed                    string
		watts, positive, negative, amps float64
	}{
		{"00000000", "0000", 0, 0, 0, 0},
		{"00010002", "7fff", 65538, 32767, 0, 3276.7},
		{"ffffffff", "8000", 4294967295, 0, 32768, -3276.8},
	} {
		var m telemetry.Measurements
		at := time.Unix(1, 0)
		decodeAC(&m, raw(tc.load+"000000000000"+tc.signed+"00000000000000000000"), at)
		decodeDC(&m, raw("00000000"+tc.signed+tc.signed+"0000"), at)
		if m.LoadW != telemetry.Sample(tc.watts, at) ||
			m.GridImportW.Value != tc.positive ||
			m.GridExportW.Value != tc.negative ||
			m.ChargeW != m.GridImportW ||
			m.DischargeW != m.GridExportW ||
			m.BatteryA.Value != tc.amps ||
			m.RelayClosed != telemetry.Sample(false, at) {
			t.Fatal(m)
		}
	}
}

func TestInterrupt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, phase := range []string{"dial", "write", "read", "second"} {
			ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
			start := time.Now()
			c, peer := net.Pipe()
			done := make(chan error, 1)
			go func() {
				_, err := fixtureSource(local).read(ctx, func(ctx context.Context, _, _ string) (net.Conn, error) {
					if phase == "dial" {
						<-ctx.Done()
						return nil, ctx.Err()
					}
					return c, nil
				})
				done <- err
			}()
			if phase == "second" {
				expect := make([]byte, 12)
				if _, err := io.ReadFull(peer, expect); err != nil {
					t.Fatal(err)
				}
				if _, err := peer.Write(raw(replyA)); err != nil {
					t.Fatal(err)
				}
			}
			if phase == "read" || phase == "second" {
				if _, err := io.ReadFull(peer, make([]byte, 12)); err != nil {
					t.Fatal(err)
				}
			}
			synctest.Wait()
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) || time.Now() != start {
				t.Fatalf("%s: %v", phase, err)
			}
			peer.Close()
			c.Close()
		}
	})
}
