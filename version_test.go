package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestProductVersion(t *testing.T) {
	for _, file := range []string{"npm/package.json", "button/orca-plugin.json", "plugin/orca-plugin.json"} {
		raw, err := os.ReadFile(file)
		var manifest struct{ Version string }
		if err != nil || json.Unmarshal(raw, &manifest) != nil || manifest.Version != version {
			t.Errorf("%s version %q must match bridge %s", file, manifest.Version, version)
		}
	}
}
