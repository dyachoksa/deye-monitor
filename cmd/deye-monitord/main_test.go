package main

import "testing"

func TestConfiguration(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	for _, args := range [][]string{
		nil,
		{"--simulate", "missing"},
		{"--simulate", "reference", "extra"},
		{"--interval", "0", "--simulate", "reference"},
		{"--hardware"},
		{"--simulate", "sg05lp3-plan"},
		{"--simulate", "sg05lp3-replay"},
		{"--profile", "sg05lp3"},
		{"--logger", "127.0.0.1:502"},
		{"--modbus-tcp"},
		{"--simulate", "reference", "--modbus-tcp"},
		{"--simulate", "reference", "--simulate", "outage"},
		{"--interval", "bad"},
	} {
		if code := run(args); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
	if run([]string{"--help"}) != 0 || run([]string{"--simulate", "reference"}) != 1 {
		t.Fatal("unexpected help or missing bus exit status")
	}
}
