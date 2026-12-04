package fleet

import (
	"encoding/json"

	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files of testdata/")

// golden compares v, as indented JSON, with testdata/<name>.golden.json (go test -update rewrites it).
func golden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", name+".golden.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(got, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // a fixed testdata path
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append(got, '\n'), want) {
		t.Fatalf("%s differs from %s (go test ./internal/domain/fleet -update, then review the diff):\n%s", name, path, got)
	}
}

// TestModelGolden pins the whole model the fixture builds: every resource, relationship and
// finding, field by field.
func TestModelGolden(t *testing.T) {
	m := fixture()
	golden(t, "model", map[string]any{"domains": m.Domains, "systems": m.Systems, "services": m.Services, "containers": m.Containers, "agentSurfaces": m.AgentSurfaces,
		"messages": m.Messages, "channels": m.Channels, "flows": m.Flows, "journeys": m.Journeys, "entities": m.Entities, "owners": m.Owners,
		"actors": m.Actors, "relationships": m.Relationships, "findings": m.Findings})
}

// TestBuildIsDeterministic builds the model many times: map iteration never leaks into it.
func TestBuildIsDeterministic(t *testing.T) {
	first, _ := json.Marshal(fixture())
	for range 20 {
		again, _ := json.Marshal(fixture())
		if !bytes.Equal(first, again) {
			t.Fatal("two builds of the same inputs differ")
		}
	}
}
