package buildinfo

import (
	"encoding/json"
	"os"
	"runtime/debug"
	"testing"
)

func TestRevision(t *testing.T) {
	commit := debug.BuildSetting{Key: "vcs.revision", Value: "abcdef0123456789"}
	dirty := debug.BuildSetting{Key: "vcs.modified", Value: "true"}
	for want, settings := range map[string][]debug.BuildSetting{
		"unknown":            nil,
		"abcdef012345":       {commit},
		"abcdef012345-dirty": {dirty, commit},
	} {
		if got := revision(settings); got != want {
			t.Errorf("revision = %q, want %q", got, want)
		}
	}
}

func TestExtensionVersion(t *testing.T) {
	data, err := os.ReadFile("../../extension/metadata.json")
	if err != nil {
		t.Fatal(err)
	}
	var metadata struct {
		Version string `json:"version-name"`
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.Version != Version {
		t.Fatalf("extension version-name = %q, want %q", metadata.Version, Version)
	}
}
