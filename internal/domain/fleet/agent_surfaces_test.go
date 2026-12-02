package fleet

import (
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// AC-F1 (ADR 0010): every MCP tool and A2A skill of a bundle is one agent-surface record. The
// fixture's beta bundle has two tools (get_task: L1 in _meta, close_task: undeclared) and one skill
// (plan: tag authority:L2), a server card and an agent card.

func betaSurfaces(t *testing.T, edit func(*landscape.Bundle)) map[string]AgentSurface {
	t.Helper()
	in := fixtureInputs()
	if edit != nil {
		edit(&in.Bundles[0])
	}
	m := buildSpecs(in)
	out := map[string]AgentSurface{}
	for _, s := range m.AgentSurfaces {
		out[s.ID] = s
	}
	return out
}

func TestEveryToolAndSkillOfABundleIsAnAgentSurface(t *testing.T) {
	m := fixture()
	var ids []string
	for _, s := range m.AgentSurfaces {
		ids = append(ids, s.ID)
	}
	same(t, "ids (sorted)", ids, []string{"beta:a2a-skill:plan", "beta:mcp-tool:close_task", "beta:mcp-tool:get_task"})
}

func TestAnAgentSurfaceCarriesWhatTheBundleDeclares(t *testing.T) {
	got := betaSurfaces(t, nil)
	tool := got["beta:mcp-tool:get_task"]
	same(t, "tool", tool, AgentSurface{ID: "beta:mcp-tool:get_task", Name: "get_task", Kind: SurfaceMCPTool,
		Description: "Fetch one task by id.", Authority: AuthorityL1, Release: "1.4.0",
		Endpoint: "http://localhost:8010/api/mcp/beta", Tags: []string{},
		System: tool.System, Service: tool.Service, Interface: "beta-mcp", Domain: tool.Domain,
		Evidence: []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: "system/1.4.0/mcp/primitives.json"}}})
	same(t, "system ref", tool.System.ID+"|"+tool.Service.ID+"|"+tool.Domain.ID, "beta|beta|wes")

	skill := got["beta:a2a-skill:plan"]
	same(t, "skill authority", skill.Authority, AuthorityL2)
	same(t, "skill kind", skill.Kind, SurfaceA2ASkill)
	same(t, "skill description", skill.Description, "Plan the work of a wave.")
	same(t, "skill endpoint", skill.Endpoint, "http://beta-a2a.warehouse-systems.svc.cluster.local:8093/")
	same(t, "skill tags", skill.Tags, []string{"read", "authority:L2"})
	same(t, "skill interface", skill.Interface, "beta-a2a")
	same(t, "skill release", skill.Release, "1.4.0")
}

func TestAnUndeclaredAuthorityIsUnknownNeverGuessed(t *testing.T) {
	got := betaSurfaces(t, nil)
	same(t, "close_task", got["beta:mcp-tool:close_task"].Authority, AuthorityUnknown)
	// close_task is not annotated read-only: the level is still not inferred from it.
	same(t, "close_task description", got["beta:mcp-tool:close_task"].Description, "Close a task. Then more.")
}

func TestAuthorityIsReadFromTheMetadataKeyOrTheTagAndNormalised(t *testing.T) {
	got := betaSurfaces(t, func(b *landscape.Bundle) {
		b.Files["mcp/primitives.json"]["tools"] = []any{
			landscape.Doc{"name": "lower", "_meta": landscape.Doc{"com.warehouse/authority": " l3 "}},
			landscape.Doc{"name": "bogus", "_meta": landscape.Doc{"com.warehouse/authority": "L9"}},
			landscape.Doc{"name": "wrongkey", "_meta": landscape.Doc{"authority": "L1"}},
		}
		b.Files["a2a/agent-card.json"]["skills"] = []any{
			landscape.Doc{"id": "meta", "metadata": landscape.Doc{"com.warehouse/authority": "L3"}, "tags": []any{"authority:L1"}},
			landscape.Doc{"id": "tag", "tags": []any{"write", "authority:L3"}},
			landscape.Doc{"id": "none", "tags": []any{"read"}},
			landscape.Doc{"id": "bad", "tags": []any{"authority:high"}},
		}
	})
	want := map[string]string{"beta:mcp-tool:lower": AuthorityL3, "beta:mcp-tool:bogus": AuthorityUnknown, "beta:mcp-tool:wrongkey": AuthorityUnknown,
		"beta:a2a-skill:meta": AuthorityL3, "beta:a2a-skill:tag": AuthorityL3, "beta:a2a-skill:none": AuthorityUnknown, "beta:a2a-skill:bad": AuthorityUnknown}
	levels := map[string]string{}
	for id, s := range got {
		levels[id] = s.Authority
	}
	same(t, "levels", levels, want)
}

func TestAnUnnamedToolOrSkillIsNotARecordAndADuplicateIsOne(t *testing.T) {
	got := betaSurfaces(t, func(b *landscape.Bundle) {
		b.Files["mcp/primitives.json"]["tools"] = []any{landscape.Doc{"name": ""}, landscape.Doc{"name": "dup"}, landscape.Doc{"name": "dup"}, "not an object"}
		b.Files["a2a/agent-card.json"]["skills"] = []any{landscape.Doc{"name": "no id"}}
	})
	same(t, "count", len(got), 1)
	_, ok := got["beta:mcp-tool:dup"]
	same(t, "dup", ok, true)
}

func TestACardWithoutAnEndpointLeavesItEmpty(t *testing.T) {
	got := betaSurfaces(t, func(b *landscape.Bundle) {
		delete(b.Files, "mcp/server-card.json")
		b.Files["a2a/agent-card.json"]["url"] = "https://legacy.example/a2a"
		delete(b.Files["a2a/agent-card.json"], "supportedInterfaces")
	})
	same(t, "mcp endpoint", got["beta:mcp-tool:get_task"].Endpoint, "")
	same(t, "legacy card url", got["beta:a2a-skill:plan"].Endpoint, "https://legacy.example/a2a")
}

func TestASystemWithoutABundleHasNoAgentSurface(t *testing.T) {
	m := fixture()
	for _, s := range m.AgentSurfaces {
		if s.System.ID != "beta" {
			t.Fatalf("%s: only beta has a bundle with agent assets", s.ID)
		}
	}
	same(t, "empty model has an empty (not nil) list", buildSpecs(landscape.Inputs{}).AgentSurfaces != nil, true)
}

func TestTheIndexFindsAnAgentSurfaceByID(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	s, ok := ix.AgentSurface("beta:mcp-tool:get_task")
	same(t, "found", ok, true)
	same(t, "name", s.Name, "get_task")
	_, ok = ix.AgentSurface("beta:mcp-tool:nope")
	same(t, "missing", ok, false)
}
