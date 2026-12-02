package fleet

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// AC-F2 (ADR 0011): governance findings over the agent surfaces of the bundles. Report-only: warning
// or info, never an error, never a failed import. The fixture's beta bundle has two tools (get_task:
// L1 read-only, close_task: undeclared) and one skill (plan: authority:L2); a clean variant of it
// declares every level and a matching L3 pair.

const (
	primitivesFile     = "mcp/primitives.json"
	cardFile           = "a2a/agent-card.json"
	betaPrimitivesPath = "system/1.4.0/mcp/primitives.json"
	betaCardPath       = "system/1.4.0/a2a/agent-card.json"
)

type D = landscape.Doc

func tool(name, level string, ann D) D {
	t := D{"name": name, "description": "Does " + name + "."}
	if level != "" {
		t["_meta"] = D{"com.warehouse/authority": level}
	}
	if ann != nil {
		t["annotations"] = ann
	}
	return t
}

func skill(id string, tags ...string) D {
	ts := make([]any, len(tags))
	for i, x := range tags {
		ts[i] = x
	}
	return D{"id": id, "name": id, "description": "Skill " + id + ".", "tags": ts}
}

// betaWith builds the model with beta's tools and skills replaced (nil leaves the fixture's).
func betaWith(t *testing.T, tools, skills []any, edit func(*landscape.Inputs)) Model {
	t.Helper()
	in := fixtureInputs()
	if tools != nil {
		in.Bundles[0].Files[primitivesFile]["tools"] = tools
	}
	if skills != nil {
		in.Bundles[0].Files[cardFile]["skills"] = skills
	}
	if edit != nil {
		edit(&in)
	}
	l := landscape.Build(in)
	return Build(&l, in)
}

// agentFindings are the AC-F2 findings of the model, by rule id.
func agentFindings(m Model) map[string][]Finding {
	out := map[string][]Finding{}
	for _, f := range m.Findings {
		if f.Rule != "" {
			out[f.Rule] = append(out[f.Rule], f)
		}
	}
	return out
}

func only(t *testing.T, got map[string][]Finding, rule string) Finding {
	t.Helper()
	if len(got[rule]) != 1 {
		t.Fatalf("%s: want exactly one finding, got %d: %#v", rule, len(got[rule]), got[rule])
	}
	return got[rule][0]
}

func ids(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Subject.ID)
	}
	return out
}

func cleanTools() []any {
	return []any{
		tool("get_task", "L1", D{"readOnlyHint": true}),
		tool("request_move", "L3", D{"readOnlyHint": false, "destructiveHint": true}),
	}
}

func cleanSkills() []any {
	return []any{skill("task_status", "read", "authority:L1"), skill("request_yard_move", "write", "authority:L3")}
}

func TestACleanBundleHasNoAgentFinding(t *testing.T) {
	m := betaWith(t, cleanTools(), cleanSkills(), nil)
	same(t, "agent findings", agentFindings(m), map[string][]Finding{})
}

func TestAToolOrSkillWithoutAuthorityIsAWarningWithItsEvidence(t *testing.T) {
	m := betaWith(t, nil, []any{skill("plan", "read")}, nil)
	got := agentFindings(m)
	same(t, "both surfaces", ids(got["agent-surface-no-authority"]), []string{"beta:a2a-skill:plan", "beta:mcp-tool:close_task"})

	tf := got["agent-surface-no-authority"][1]
	same(t, "code", tf.Code, "AGENT_SURFACE_NO_AUTHORITY")
	same(t, "severity", tf.Severity, SeverityWarning)
	same(t, "system", tf.System.ID, "beta")
	same(t, "subject", tf.Subject, Ref{Type: TypeAgentSurface, ID: "beta:mcp-tool:close_task", Version: "1.4.0", Name: "close_task"})
	same(t, "evidence", tf.Evidence, []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: betaPrimitivesPath,
		Field: "/tools/1/_meta/com.warehouse~1authority"}})
	if !strings.Contains(tf.Message, "close_task") || !strings.Contains(tf.Message, "declares no authority") {
		t.Fatalf("message %q", tf.Message)
	}
	sf := got["agent-surface-no-authority"][0]
	same(t, "skill evidence", sf.Evidence, []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: betaCardPath, Field: "/skills/0/tags"}})
}

func TestAMalformedLevelIsNoAuthorityToo(t *testing.T) {
	m := betaWith(t, []any{tool("get_task", "L9", D{"readOnlyHint": true})}, cleanSkills(), nil)
	same(t, "ids", ids(agentFindings(m)["agent-surface-no-authority"]), []string{"beta:mcp-tool:get_task"})
	same(t, "field points at the bad value", agentFindings(m)["agent-surface-no-authority"][0].Evidence[0].Field, "/tools/0/_meta/com.warehouse~1authority")
}

func TestWriteBelowL3(t *testing.T) {
	tools := []any{
		tool("set_a", "L1", D{"readOnlyHint": false}),                         // explicit hint, L1 -> warning
		tool("set_b", "L2", D{"readOnlyHint": true, "destructiveHint": true}), // destructive wins over read-only -> warning
		tool("create_c", "L1", nil),                                           // name only -> info
		tool("create_d", "L1", D{"readOnlyHint": true}),                       // the explicit read-only hint beats the name -> none
		tool("create_e", "L3", D{"readOnlyHint": false}),                      // L3: fine
		tool("create_f", "L4", D{"readOnlyHint": false}),                      // L4: fine
		tool("update_g", "", D{"readOnlyHint": false}),                        // unknown: only no-authority
		tool("get_h", "L1", D{"readOnlyHint": true}),                          // a read
		tool("list_i", "L1", nil),                                             // a read, no hint
		tool("request_move", "L3", nil),
	}
	skills := []any{skill("write_j", "write", "authority:L2"), skill("peek", "read", "authority:L1"), skill("book_k", "authority:L1")}
	got := agentFindings(betaWith(t, tools, skills, nil))
	var by = map[string]Finding{}
	for _, f := range got["agent-write-below-l3"] {
		by[f.Subject.ID] = f
	}
	same(t, "flagged (warnings first)", ids(got["agent-write-below-l3"]), []string{"beta:a2a-skill:write_j", "beta:mcp-tool:set_a", "beta:mcp-tool:set_b",
		"beta:a2a-skill:book_k", "beta:mcp-tool:create_c"})
	same(t, "set_a", by["beta:mcp-tool:set_a"].Severity, SeverityWarning)
	same(t, "set_b", by["beta:mcp-tool:set_b"].Severity, SeverityWarning)
	same(t, "tag", by["beta:a2a-skill:write_j"].Severity, SeverityWarning)
	same(t, "name only", by["beta:mcp-tool:create_c"].Severity, SeverityInfo)
	same(t, "skill name only", by["beta:a2a-skill:book_k"].Severity, SeverityInfo)
	same(t, "evidence field of a hint", by["beta:mcp-tool:set_a"].Evidence, []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: betaPrimitivesPath,
		Field: "/tools/0/annotations/readOnlyHint", Note: "readOnlyHint=false"}})
	same(t, "evidence field of a destructive hint", by["beta:mcp-tool:set_b"].Evidence[0].Field, "/tools/1/annotations/destructiveHint")
	same(t, "evidence of a skill tag", by["beta:a2a-skill:write_j"].Evidence[0].Field, "/skills/0/tags")
	same(t, "evidence of a name", by["beta:mcp-tool:create_c"].Evidence[0].Field, "/tools/2/name")
	same(t, "message names the authority", strings.Contains(by["beta:mcp-tool:set_a"].Message, "L1"), true)
	// the unknown write tool is in the no-authority rule only
	if !strings.Contains(strings.Join(ids(got["agent-surface-no-authority"]), ","), "beta:mcp-tool:update_g") {
		t.Fatalf("update_g must be a no-authority finding: %v", ids(got["agent-surface-no-authority"]))
	}
}

func TestMoreThanTwoSkillsInOneCard(t *testing.T) {
	three := []any{skill("a", "read", "authority:L1"), skill("b", "read", "authority:L1"), skill("c", "read", "authority:L1")}
	got := agentFindings(betaWith(t, cleanTools()[:1], three, nil))
	f := only(t, got, "a2a-too-many-skills")
	same(t, "code", f.Code, "A2A_TOO_MANY_SKILLS")
	same(t, "severity", f.Severity, SeverityWarning)
	same(t, "subject is the service", f.Subject.Type, TypeService)
	same(t, "subject id", f.Subject.ID, "beta")
	same(t, "system", f.System.ID, "beta")
	same(t, "evidence", f.Evidence, []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: betaCardPath, Field: "/skills", Note: "3 skills"}})
	if !strings.Contains(f.Message, "3 skills") {
		t.Fatalf("message %q", f.Message)
	}
	// two skills are the limit
	same(t, "two skills", len(agentFindings(betaWith(t, cleanTools()[:1], three[:2], nil))["a2a-too-many-skills"]), 0)
}

func TestAWriteSkillNeedsTheSameWriteOverMCP(t *testing.T) {
	writeSkill := []any{skill("request_yard_move", "write", "authority:L3")}

	// no L3 tool at all: warning
	f := only(t, agentFindings(betaWith(t, []any{tool("get_task", "L1", D{"readOnlyHint": true})}, writeSkill, nil)), "a2a-skill-without-mcp-write")
	same(t, "code", f.Code, "A2A_SKILL_WITHOUT_MCP_WRITE")
	same(t, "severity", f.Severity, SeverityWarning)
	same(t, "subject", f.Subject.ID, "beta:a2a-skill:request_yard_move")
	same(t, "evidence", f.Evidence, []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: betaCardPath, Field: "/skills/0", Note: "the MCP surface has no L3 tool"}})

	// the documented name pairing finds request_move: nothing
	same(t, "paired by name", len(agentFindings(betaWith(t, cleanTools(), writeSkill, nil))["a2a-skill-without-mcp-write"]), 0)

	// an L3 tool exists but none pairs: info (the heuristic is the only evidence)
	other := []any{tool("publish_plan", "L3", D{"readOnlyHint": false})}
	f = only(t, agentFindings(betaWith(t, other, writeSkill, nil)), "a2a-skill-without-mcp-write")
	same(t, "heuristic severity", f.Severity, SeverityInfo)

	// a paired tool that is not L3 does not count
	same(t, "paired tool is L1", len(agentFindings(betaWith(t, []any{tool("request_move", "L1", nil)}, writeSkill, nil))["a2a-skill-without-mcp-write"]), 1)

	// the verb may differ when the nouns are the skill's (evaluate_capacity_plan / create_capacity_plan)
	plan := []any{skill("evaluate_capacity_plan", "write", "authority:L3")}
	same(t, "noun pairing", len(agentFindings(betaWith(t, []any{tool("create_capacity_plan", "L3", nil)}, plan, nil))["a2a-skill-without-mcp-write"]), 0)
	// a single shared verb alone is no pairing
	same(t, "verb only", len(agentFindings(betaWith(t, []any{tool("request_snapshot_refresh", "L3", nil)}, writeSkill, nil))["a2a-skill-without-mcp-write"]), 1)

	// an L1 skill is nobody's business
	same(t, "read skill", len(agentFindings(betaWith(t, cleanTools()[:1], cleanSkills()[:1], nil))["a2a-skill-without-mcp-write"]), 0)
}

func TestADeclaredMCPToolTagOverridesTheHeuristic(t *testing.T) {
	tools := []any{tool("request_move", "L3", nil), tool("other_write", "L3", nil), tool("read_only_thing", "L1", nil)}
	declared := func(tag string) []any { return []any{skill("request_yard_move", "write", "authority:L3", tag)} }

	same(t, "declared and L3", len(agentFindings(betaWith(t, tools, declared("mcpTool:other_write"), nil))["a2a-skill-without-mcp-write"]), 0)

	// the declared tool wins over the name pairing: request_move would pair by name, but the card says otherwise
	f := only(t, agentFindings(betaWith(t, tools, declared("mcpTool:read_only_thing"), nil)), "a2a-skill-without-mcp-write")
	same(t, "declared but not L3: warning", f.Severity, SeverityWarning)
	same(t, "field", f.Evidence[0].Field, "/skills/0/tags")
	f = only(t, agentFindings(betaWith(t, tools, declared("mcpTool:nope"), nil)), "a2a-skill-without-mcp-write")
	same(t, "declared tool absent: warning", f.Severity, SeverityWarning)
	if !strings.Contains(f.Message, "nope") {
		t.Fatalf("message %q", f.Message)
	}

	// the metadata form: a string or a list
	meta := func(v any) []any {
		s := skill("request_yard_move", "write", "authority:L3")
		s["metadata"] = D{"com.warehouse/mcpTool": v}
		return []any{s}
	}
	same(t, "metadata string", len(agentFindings(betaWith(t, tools, meta("other_write"), nil))["a2a-skill-without-mcp-write"]), 0)
	same(t, "metadata list", len(agentFindings(betaWith(t, tools, meta([]any{"nope", "other_write"}), nil))["a2a-skill-without-mcp-write"]), 0)
	f = only(t, agentFindings(betaWith(t, tools, meta("nope"), nil)), "a2a-skill-without-mcp-write")
	same(t, "metadata field", f.Evidence[0].Field, "/skills/0/metadata/com.warehouse~1mcpTool")
}

func withoutAsset(kind string) func(*landscape.Inputs) {
	return func(in *landscape.Inputs) {
		files := in.Bundles[0].Files[landscape.BundleAssetsFile]
		var keep []any
		for _, a := range files["assets"].([]any) {
			if a.(landscape.Doc)["kind"] != kind {
				keep = append(keep, a)
			}
		}
		files["assets"] = keep
	}
}

func TestAnMCPContextWithoutAnAgentCardIsInfo(t *testing.T) {
	got := agentFindings(betaWith(t, cleanTools(), cleanSkills(), withoutAsset("a2a")))
	f := only(t, got, "context-mcp-without-agent")
	same(t, "code", f.Code, "CONTEXT_MCP_WITHOUT_AGENT")
	same(t, "severity", f.Severity, SeverityInfo)
	same(t, "subject", f.Subject, Ref{Type: TypeService, ID: "beta", Version: "1.4.0", Name: "Beta Service"})
	same(t, "system", f.System.ID, "beta")
	same(t, "evidence", f.Evidence, []landscape.Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: "system/1.4.0/system-assets.yaml",
		Field: "/assets/1", Note: "mcp asset beta/mcp; no a2a asset"}})
	// no MCP descriptor: nothing to say
	same(t, "no mcp", len(agentFindings(betaWith(t, cleanTools(), cleanSkills(), withoutAsset("mcp")))["context-mcp-without-agent"]), 0)
	// both: fine
	same(t, "both", len(agentFindings(betaWith(t, cleanTools(), cleanSkills(), nil))["context-mcp-without-agent"]), 0)
}

func TestAnExemptedMCPOnlyContextHasNoFinding(t *testing.T) {
	exempt := func(in *landscape.Inputs) {
		withoutAsset("a2a")(in)
		in.Registry.MCPOnly = []landscape.MCPOnly{{ID: "beta", Reason: "ADR 0007: read-mostly emulator, MCP only"}}
	}
	same(t, "exempted", len(agentFindings(betaWith(t, cleanTools(), cleanSkills(), exempt))["context-mcp-without-agent"]), 0)
	other := func(in *landscape.Inputs) {
		withoutAsset("a2a")(in)
		in.Registry.MCPOnly = []landscape.MCPOnly{{ID: "gamma", Reason: "x"}}
	}
	same(t, "another system's exemption", len(agentFindings(betaWith(t, cleanTools(), cleanSkills(), other))["context-mcp-without-agent"]), 1)
}

func TestAgentFindingsAreReportOnlyAndCountedOnTheirSystem(t *testing.T) {
	m := betaWith(t, nil, nil, nil)
	for _, f := range m.Findings {
		if f.Rule != "" && f.Severity == SeverityError {
			t.Fatalf("%s is an error: agent findings are report-only", f.Code)
		}
	}
	n := 0
	for _, f := range m.Findings {
		if f.Rule != "" && f.System != nil && f.System.ID == "beta" {
			n++
		}
	}
	if n == 0 {
		t.Fatal("the fixture's untagged close_task must be a finding")
	}
	var beta System
	for _, s := range m.Systems {
		if s.ID == "beta" {
			beta = s
		}
	}
	all := 0
	for _, f := range m.Findings {
		if f.System != nil && f.System.ID == "beta" {
			all++
		}
	}
	same(t, "the system's finding count includes them", beta.Counts.Findings, all)
}

func TestAgentFindingIDsAreStableAcrossReleases(t *testing.T) {
	a := betaWith(t, nil, nil, nil)
	b := betaWith(t, nil, nil, func(in *landscape.Inputs) { in.Bundles[0].Version = "1.5.0"; in.Bundles[0].Path = "system/1.5.0" })
	pick := func(m Model) map[string]Finding {
		out := map[string]Finding{}
		for _, f := range m.Findings {
			if f.Rule != "" {
				out[f.ID] = f
			}
		}
		return out
	}
	pa, pb := pick(a), pick(b)
	if len(pa) == 0 || len(pa) != len(pb) {
		t.Fatalf("%d vs %d", len(pa), len(pb))
	}
	for id, f := range pa {
		g, ok := pb[id]
		if !ok {
			t.Fatalf("%s lost its id across releases", id)
		}
		same(t, "release", [2]string{f.Subject.Version, g.Subject.Version}, [2]string{"1.4.0", "1.5.0"})
	}
}

func TestEveryAgentRuleIsDocumentedInTheRuleTable(t *testing.T) {
	var rules []string
	for _, r := range AgentRules {
		rules = append(rules, r.ID)
		same(t, r.ID+" code", r.Code, strings.ToUpper(strings.ReplaceAll(r.ID, "-", "_")))
	}
	same(t, "rules", rules, []string{"agent-surface-no-authority", "agent-write-below-l3", "a2a-too-many-skills", "a2a-skill-without-mcp-write", "context-mcp-without-agent"})
}
