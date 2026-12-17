//go:build integration

package daemon

import (
	"time"

	"sdyachok.dev/deye-monitor/internal/telemetry"
)

// NewPacedReplay compresses the paced schedule for private-bus tests. External
// CLI and GJS processes cannot participate in a testing/synctest clock.
func NewPacedReplay(source telemetry.Source) (*Service, error) {
	return newPacedPolling(source, time.Second)
}
