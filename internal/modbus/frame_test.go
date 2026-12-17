package modbus

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

type wire struct {
	io.Reader
	io.Writer
}
type short struct{}

func (short) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestFrames(t *testing.T) {
	plan := fixtureSource("").blocks
	for i, test := range []struct{ request, reply string }{{requestA, replyA}, {requestB, replyB}} {
		reply := raw(test.reply)
		for n := 0; n <= len(reply); n++ {
			var sent bytes.Buffer
			data, err := holding(wire{iotest.OneByteReader(bytes.NewReader(reply[:n])), &sent}, uint16(i+1), 7, plan[i])
			if !bytes.Equal(sent.Bytes(), raw(test.request)) {
				t.Fatalf("unexpected request %x", sent.Bytes())
			}
			if n < len(reply) {
				if err == nil || data != nil {
					t.Fatalf("accepted prefix %d", n)
				}
			} else if err != nil || !bytes.Equal(data, reply[9:]) {
				t.Fatal(data, err)
			}
		}
	}
	if _, err := holding(wire{nil, short{}}, 1, 7, plan[0]); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		index int
		value byte
	}{
		{"transaction", 0, 1},
		{"protocol", 3, 1},
		{"unit", 6, 8},
		{"oversize", 4, 1},
		{"length", 5, 0},
		{"function", 7, 4},
		{"exception length", 7, 0x83},
		{"count", 8, 21},
	} {
		t.Run(test.name, func(t *testing.T) {
			frame := raw(replyA)
			frame[test.index] = test.value
			if _, err := holding(wire{bytes.NewReader(frame), io.Discard}, 1, 7, plan[0]); !errors.Is(err, malformed) {
				t.Fatal(err)
			}
		})
	}
	for _, pdu := range []string{"8302", "8300", "8402", "0300"} {
		_, err := holding(wire{bytes.NewReader(raw("00010000000307" + pdu)), io.Discard}, 1, 7, plan[0])
		if pdu == "8302" {
			if err == nil || !strings.Contains(err.Error(), "exception 0x02") {
				t.Fatal(err)
			}
		} else if !errors.Is(err, malformed) {
			t.Fatal(err)
		}
	}
}
