package fleet

import (
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// writeVerbs are the leading name tokens that say a tool or skill changes state (ADR 0011). The
// list is a heuristic: it raises an info, never a warning, and an explicit read-only hint or `read`
// tag beats it.
var writeVerbs = []string{"create", "update", "delete", "remove", "register", "declare", "publish", "request", "book", "reschedule",
	"cancel", "mint", "inject", "clear", "reset", "set", "add", "approve", "assign", "submit", "close", "release", "write"}

// tokens splits a tool or skill name into lower-case words (snake, kebab and dotted names).
func tokens(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == '_' || r == '-' || r == '.' })
}

func firstToken(name string) string {
	if t := tokens(name); len(t) > 0 {
		return t[0]
	}
	return ""
}

// isWrite tells a declared write level: L3 (act on approval) or L4 (act within an envelope).
func isWrite(level string) bool { return AuthorityRank(level) >= 3 }

// pairs tells whether an MCP tool is the counterpart of a skill by the documented name pairing: the
// tool's words after its verb all occur in the skill's id (so `request_move` pairs with
// `request_yard_move`, `book_appointment` with `book_or_reschedule_appointment` and `create_capacity_plan`
// with `evaluate_capacity_plan`); a one-word tool pairs only with a skill id that holds that word.
func pairs(tool, skill string) bool {
	t, s := tokens(tool), tokens(skill)
	if len(t) == 0 {
		return false
	}
	need := t[1:]
	if len(need) == 0 {
		need = t
	}
	for _, w := range need {
		if !slices.Contains(s, w) {
			return false
		}
	}
	return true
}

// skillsWithoutWrite: a write skill (L3 or more) of a system whose MCP surface offers no L3 tool it
// wraps. The wrapped tool is the one the skill declares (tag `mcpTool:<name>` or the metadata key
// com.warehouse/mcpTool): then a miss is a warning. Otherwise the name pairing decides: a miss is a
// warning when the system has no L3 tool at all, an info when it has some (the pairing is a heuristic).
func skillsWithoutWrite(surfaces []*AgentSurface, facts *agentFacts) []Finding {
	var tools []*AgentSurface
	for _, s := range surfaces {
		if s.Kind == SurfaceMCPTool && isWrite(s.Authority) {
			tools = append(tools, s)
		}
	}
	var out []Finding
	for _, s := range surfaces {
		if s.Kind != SurfaceA2ASkill || !isWrite(s.Authority) {
			continue
		}
		fact := facts.surface[s.ID]
		if f, miss := missingWrite(s, fact, tools); miss {
			out = append(out, f)
		}
	}
	return out
}

func missingWrite(s *AgentSurface, fact surfaceFact, tools []*AgentSurface) (Finding, bool) {
	has := func(match func(name string) bool) bool {
		return slices.ContainsFunc(tools, func(t *AgentSurface) bool { return match(t.Name) })
	}
	if len(fact.mcpTools) > 0 {
		if has(func(n string) bool { return slices.Contains(fact.mcpTools, n) }) {
			return Finding{}, false
		}
		return agentFinding(ruleSkillWithoutWrite, SeverityWarning, subjectOf(s), s.System, fmt.Sprintf(
			"skill %s of %s is a write but its declared MCP tool %s is not an L3 tool of the MCP surface",
			s.Name, s.System.ID, strings.Join(fact.mcpTools, ", ")), evidenceAt(fact.evidence, fact.declaredAt, "declared mcpTool")), true
	}
	if has(func(n string) bool { return pairs(n, s.Name) }) {
		return Finding{}, false
	}
	sev, note := SeverityInfo, "no L3 tool name pairs with the skill id"
	if len(tools) == 0 {
		sev, note = SeverityWarning, "the MCP surface has no L3 tool"
	}
	return agentFinding(ruleSkillWithoutWrite, sev, subjectOf(s), s.System, fmt.Sprintf(
		"skill %s of %s is a write but the MCP surface offers no L3 tool of the same write (%s)", s.Name, s.System.ID, note),
		evidenceAt(fact.evidence, fact.pointer, note)), true
}

// mcpWithoutAgent: a system with an MCP asset and no A2A asset, unless its id is in the registry's
// MCP-only exemptions.
func (b *builder) mcpWithoutAgent(svc *Service, facts *agentFacts) []Finding {
	mcp, ok := facts.mcp[svc.System.ID]
	if _, agent := facts.a2a[svc.System.ID]; !ok || agent {
		return nil
	}
	if slices.ContainsFunc(b.in.Registry.MCPOnly, func(e landscape.MCPOnly) bool { return e.ID == svc.System.ID }) {
		return nil
	}
	return []Finding{agentFinding(ruleMCPWithoutAgent, SeverityInfo, serviceRef(svc, mcp.release), svc.System, fmt.Sprintf(
		"%s offers an MCP server but no A2A agent", svc.System.ID), evidenceAt(mcp.evidence, mcp.evidence.Field, "mcp asset "+mcp.id+"; no a2a asset"))}
}
