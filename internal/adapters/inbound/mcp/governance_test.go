package mcp_test

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// update regenerates testdata/tool_registry.golden.json:
//
//	go test ./internal/adapters/inbound/mcp -run TestToolRegistryGolden -update
var update = flag.Bool("update", false, "rewrite the MCP tool registry golden file")

// wantTools is the curated, READ-ONLY tool set (plan section 6, EventCatalog brief section 3),
// alphabetical like the SDK lists them.
var wantTools = []string{"find_consumers", "find_producers", "get_flow", "get_impact", "get_message", "get_resources",
	"get_service", "get_specification", "get_system", "list_channels", "list_domains", "list_findings", "list_specifications",
	"list_systems", "search"}

func listTools(t *testing.T, session *sdk.ClientSession) []*sdk.Tool {
	t.Helper()
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	return listed.Tools
}

func TestToolSurfaceIsExactlyTheReadOnlyTools(t *testing.T) {
	names := []string{}
	for _, tool := range listTools(t, connect(t, nil)) {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != strings.Join(wantTools, ",") {
		t.Fatalf("advertised tools %v, want exactly %v", names, wantTools)
	}
}

func TestEveryToolIsReadOnlyIdempotentClosedWorldAndL1(t *testing.T) {
	for _, tool := range listTools(t, connect(t, nil)) {
		a := tool.Annotations
		if a == nil || !a.ReadOnlyHint || !a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Errorf("tool %s annotations = %+v, want read-only, idempotent, closed-world", tool.Name, a)
		}
		if level, _ := tool.Meta["com.warehouse/authority"].(string); level != "L1" {
			t.Errorf("tool %s authority = %v, want L1", tool.Name, tool.Meta)
		}
	}
}

// writeVerbViolations is the write-verb sensor: no tool name may start with a write verb of this
// context (import, push, prune, request, fail, schedule) or a generic mutator.
func writeVerbViolations(names []string) []string {
	verbs := []string{"import", "push", "prune", "request", "fail", "schedule", "run", "create", "delete", "update", "set",
		"post", "put", "patch", "send", "save", "write"}
	var out []string
	for _, n := range names {
		for _, v := range verbs {
			if strings.HasPrefix(n, v+"_") || n == v {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

func TestWriteVerbSensorFailsOnWriteNames(t *testing.T) {
	if got := writeVerbViolations(wantTools); len(got) != 0 {
		t.Fatalf("write verbs on the read-only surface: %v", got)
	}
	if got := writeVerbViolations([]string{"get_x", "request_import", "push_bundle", "prune"}); len(got) != 3 {
		t.Fatalf("sensor missed a write verb: %v", got)
	}
}

// TestOptionalInputsAreNotRequired: what a tool's schema requires is exactly its id-like argument.
func TestOptionalInputsAreNotRequired(t *testing.T) {
	want := map[string]string{"find_consumers": "message_id", "find_producers": "message_id", "get_flow": "id", "get_impact": "target",
		"get_message": "id", "get_resources": "type,id", "get_service": "id", "get_system": "id", "search": "q",
		"get_specification": "system_id,kind", "list_specifications": "system_id"}
	for _, tool := range listTools(t, connect(t, nil)) {
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Required []string `json:"required"`
		}
		_ = json.Unmarshal(raw, &schema)
		if got := strings.Join(schema.Required, ","); got != want[tool.Name] {
			t.Errorf("tool %s requires %q, want %q", tool.Name, got, want[tool.Name])
		}
	}
}

// TestToolRegistryGolden pins the whole advertised registry (names, descriptions, annotations,
// input and output schemas, the resource template and the prompt) byte for byte, so any change an
// MCP client would see is a reviewed diff.
func TestToolRegistryGolden(t *testing.T) {
	session := connect(t, nil)
	tools := listTools(t, session)
	sort.Slice(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	templates, err := session.ListResourceTemplates(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	prompts, err := session.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(map[string]any{"tools": tools, "resourceTemplates": templates.ResourceTemplates,
		"prompts": prompts.Prompts}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "tool_registry.golden.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path) //nolint:gosec // a fixed testdata path
	if err != nil {
		t.Fatalf("read golden (run with -update to create it): %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("the MCP registry drifted from %s; review the change and re-run with -update.\ngot:\n%s", path, got)
	}
}
