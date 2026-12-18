// Package buildinfo identifies the local binaries without contacting a service.
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Version is the development target, not a published release.
const Version = "0.9.0-dev"

func String() string {
	rev := "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		rev = revision(info.Settings)
	}
	return fmt.Sprintf("%s (%s/%s, %s)", Version, runtime.GOOS, runtime.GOARCH, rev)
}

func revision(settings []debug.BuildSetting) string {
	var commit, suffix string
	for _, setting := range settings {
		switch setting.Key {
		case "vcs.revision":
			commit = setting.Value
		case "vcs.modified":
			if setting.Value == "true" {
				suffix = "-dirty"
			}
		}
	}
	if commit == "" {
		return "unknown"
	}
	return commit[:min(len(commit), 12)] + suffix
}
