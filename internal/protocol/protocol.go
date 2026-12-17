// Package protocol defines the shared Monitor1 and Simulation1 session bus contract.
package protocol

import "github.com/godbus/dbus/v5"

const (
	Name                             = "dev.sdyachok.DeyeMonitor"
	Path             dbus.ObjectPath = "/dev/sdyachok/DeyeMonitor"
	Monitor                          = Name + ".Monitor1"
	Simulation                       = Name + ".Simulation1"
	Updated                          = "SnapshotUpdated"
	MissingPhaseMask                 = "MissingPhaseMask"
)

// Field order is part of the Monitor1 wire contract.
type Snapshot struct {
	Sequence               string
	PublishedMS            int64
	Source                 string
	AtMS                   int64
	Health, Grid, From, To string
	Values                 map[string]Number
	Relay                  Relay
}

type Number struct {
	Quality string
	AtMS    int64
	Value   float64
}
type Relay struct {
	Quality string
	AtMS    int64
	Value   bool
}
