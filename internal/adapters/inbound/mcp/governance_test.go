package mcp_test

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// update regenerates testdata/tool_registry.golden.json:
//
//	go test ./internal/adapters/inbound/mcp -run TestToolRegistryGolden -update
var update = flag.Bool("update", false, "rewrite the MCP tool registry golden file")

// wantTools is the curated tool set (ADR 0005's reads, ADR 0007's read parity and its one write, ADR 0010's
// agent registry reads, ADR 0012's journey reads, ADR 0015's explorer reads),
// alphabetical like the SDK lists them.
var wantTools = []string{"diff_snapshots", "find_capability", "find_consumers", "find_path", "find_producers", "get_briefing",
	"get_container", "get_context_map", "get_decision", "get_flow", "get_graph_summary", "get_impact", "get_integration_options", "get_journey",
	"get_message", "get_resource", "get_resources", "get_service", "get_specification", "get_system", "list_agent_surfaces",
	"list_channels", "list_containers", "list_decisions", "list_domains", "list_findings", "list_journeys", "list_related", "list_resources",
	"list_specifications", "list_systems", "request_snapshot_refresh", "search"}

// allowedWrite is the ONE tool of this surface that writes (ADR 0007): it queues an import.
const allowedWrite = "request_snapshot_refresh"

func listTools(t *testing.T, session *sdk.ClientSession) []*sdk.Tool {
	t.Helper()
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	return listed.Tools
}

func TestToolSurfaceIsExactlyTheCuratedTools(t *testing.T) {
	names := []string{}
	for _, tool := range listTools(t, connect(t, nil)) {
		names = append(names, tool.Name)
	}
	if strings.Join(names, ",") != strings.Join(wantTools, ",") {
		t.Fatalf("advertised tools %v, want exactly %v", names, wantTools)
	}
}

// annotationViolations: every read tool is read-only, idempotent, closed-world and L1; the one write
// is not read-only, not destructive, idempotent (through its key), closed-world and L3.
func annotationViolations(tools []*sdk.Tool) []string {
	var out []string
	for _, tool := range tools {
		a := tool.Annotations
		level, _ := tool.Meta["com.warehouse/authority"].(string)
		if a == nil || !a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint {
			out = append(out, tool.Name+": not idempotent and closed-world")
			continue
		}
		if tool.Name == allowedWrite {
			if a.ReadOnlyHint || a.DestructiveHint == nil || *a.DestructiveHint || level != "L3" {
				out = append(out, tool.Name+": the write must be readOnly=false, destructive=false, L3")
			}
			continue
		}
		if !a.ReadOnlyHint || level != "L1" {
			out = append(out, tool.Name+": a read must be readOnly and L1")
		}
	}
	return out
}

// writeToolViolations: exactly one advertised tool writes (ReadOnlyHint false), and it is allowedWrite.
func writeToolViolations(tools []*sdk.Tool) []string {
	var writes []string
	for _, tool := range tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			writes = append(writes, tool.Name)
		}
	}
	if len(writes) != 1 || writes[0] != allowedWrite {
		return []string{"write tools " + strings.Join(writes, ",") + ", want exactly " + allowedWrite}
	}
	return nil
}

func TestToolAnnotationsAndAuthority(t *testing.T) {
	tools := listTools(t, connect(t, nil))
	for _, v := range append(annotationViolations(tools), writeToolViolations(tools)...) {
		t.Error(v)
	}
}

// The single-write sensors go red when a second write appears, or when the write is mislabelled.
func TestASecondWriteToolIsRefused(t *testing.T) {
	tools := listTools(t, connect(t, nil))
	notDestructive := false
	second := &sdk.Tool{Name: "push_bundle", Annotations: &sdk.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &notDestructive,
		DestructiveHint: &notDestructive}, Meta: sdk.Meta{"com.warehouse/authority": "L3"}}
	if got := writeToolViolations(append(tools, second)); len(got) != 1 || !strings.Contains(got[0], "push_bundle") {
		t.Fatalf("a second write tool passed: %v", got)
	}
	var write *sdk.Tool
	for _, tool := range tools {
		if tool.Name == allowedWrite {
			c := *tool
			write = &c
		}
	}
	write.Meta = sdk.Meta{"com.warehouse/authority": "L1"}
	if got := annotationViolations([]*sdk.Tool{write}); len(got) != 1 {
		t.Fatalf("an L1 write passed: %v", got)
	}
	if got := writeToolViolations(nil); len(got) != 1 {
		t.Fatalf("a surface without its write passed: %v", got)
	}
}

// writeVerbViolations is the write-verb sensor: no tool name but allowedWrite may start with a write
// verb of this context (import, push, prune, request, fail, schedule) or a generic mutator.
func writeVerbViolations(names []string) []string {
	verbs := []string{"import", "push", "prune", "request", "fail", "schedule", "run", "create", "delete", "update", "set",
		"post", "put", "patch", "send", "save", "write", "refresh"}
	var out []string
	for _, n := range names {
		if n == allowedWrite {
			continue
		}
		for _, v := range verbs {
			if strings.HasPrefix(n, v+"_") || n == v {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

func TestWriteVerbSensorAllowsExactlyTheOneWrite(t *testing.T) {
	if got := writeVerbViolations(wantTools); len(got) != 0 {
		t.Fatalf("write verbs beside %s: %v", allowedWrite, got)
	}
	if got := writeVerbViolations(append(slices.Clone(wantTools), "request_import", "push_bundle", "prune", "get_x")); len(got) != 3 {
		t.Fatalf("sensor missed a second write verb: %v", got)
	}
}

// TestOptionalInputsAreNotRequired: what a tool's schema requires is exactly its id-like argument.
func TestOptionalInputsAreNotRequired(t *testing.T) {
	want := map[string]string{"find_consumers": "message_id", "find_producers": "message_id", "get_flow": "id", "get_impact": "target",
		"get_message": "id", "get_resources": "type,id", "get_service": "id", "get_system": "id", "search": "q",
		"diff_snapshots": "snapshot_id", "get_context_map": "system_id", "get_resource": "collection,id",
		"list_related": "collection,id,relation", "list_resources": "collection", "request_snapshot_refresh": "idempotency_key",
		"get_specification": "system_id,kind", "list_specifications": "system_id", "get_container": "id",
		"find_capability": "q", "get_journey": "id", "get_decision": "id", "get_briefing": "type,id", "find_path": "from,to", "get_integration_options": "provider"}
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
