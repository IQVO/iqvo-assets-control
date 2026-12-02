package usecases_test

import (
	"errors"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0011: the findings of the agent-surface rules carry a rule id, and every findings read filters
// by it (a full id or a prefix such as agent-, a2a-, context-). Nothing else changes.

func ruleModel() *fleet.Model {
	sys := func(id string) *fleet.Ref { return &fleet.Ref{Type: fleet.TypeSystem, ID: id, Name: id} }
	f := func(id, code, rule, severity, system string) fleet.Finding {
		return fleet.Finding{ID: id, Code: code, Rule: rule, Severity: severity, System: sys(system), Message: id}
	}
	return &fleet.Model{Systems: []fleet.System{{ID: "dock"}, {ID: "yard"}}, Findings: []fleet.Finding{
		f("fnd-1", "AGENT_SURFACE_NO_AUTHORITY", "agent-surface-no-authority", "warning", "dock"),
		f("fnd-2", "AGENT_WRITE_BELOW_L3", "agent-write-below-l3", "warning", "yard"),
		f("fnd-3", "A2A_TOO_MANY_SKILLS", "a2a-too-many-skills", "warning", "dock"),
		f("fnd-4", "CONTEXT_MCP_WITHOUT_AGENT", "context-mcp-without-agent", "info", "yard"),
		f("fnd-5", "ORPHAN_EVENT", "", "warning", "dock"),
	}}
}

func findingIDs(l usecases.List[fleet.Finding]) []string {
	return idsOf(l.Items, func(f fleet.Finding) string { return f.ID })
}

func TestFindingsFilterByRuleIDOrPrefix(t *testing.T) {
	r := readerOf(t, ruleModel())
	for _, c := range []struct {
		f    usecases.FindingFilter
		want []string
	}{
		{usecases.FindingFilter{Rule: "agent-"}, []string{"fnd-1", "fnd-2"}},
		{usecases.FindingFilter{Rule: "a2a-"}, []string{"fnd-3"}},
		{usecases.FindingFilter{Rule: "context-"}, []string{"fnd-4"}},
		{usecases.FindingFilter{Rule: "agent-write-below-l3"}, []string{"fnd-2"}},
		{usecases.FindingFilter{Rule: "agent-surface"}, []string{"fnd-1"}},
		{usecases.FindingFilter{Rule: "orphan-"}, nil},
		{usecases.FindingFilter{Rule: "agent-", System: "dock"}, []string{"fnd-1"}},
		{usecases.FindingFilter{Rule: "agent-", Severity: "info"}, nil},
		{usecases.FindingFilter{Rule: "agent-", Code: "AGENT_WRITE_BELOW_L3"}, []string{"fnd-2"}},
		{usecases.FindingFilter{}, []string{"fnd-1", "fnd-2", "fnd-3", "fnd-4", "fnd-5"}},
	} {
		got, err := r.ListFindings(ctx, "", c.f)
		if err != nil {
			t.Fatal(err)
		}
		same(t, "ListFindings", append([]string{}, findingIDs(got)...), append([]string{}, c.want...))
	}
}

func TestSystemFindingsFilterByRule(t *testing.T) {
	r := readerOf(t, ruleModel())
	got, err := r.SystemFindings(ctx, "", "dock", usecases.FindingFilter{Rule: "a2a-"})
	if err != nil {
		t.Fatal(err)
	}
	same(t, "SystemFindings", findingIDs(got), []string{"fnd-3"})
}

func TestAMalformedRuleIsRefused(t *testing.T) {
	r := readerOf(t, ruleModel())
	for _, rule := range []string{"AGENT-", "agent_", "agent surface", "a/b", string(make([]byte, 65)), "agent-\n"} {
		_, err := r.ListFindings(ctx, "", usecases.FindingFilter{Rule: rule})
		var bad *usecases.InvalidParameterError
		if !errors.As(err, &bad) || bad.Name != "rule" {
			t.Errorf("rule %q: err = %v, want an invalid rule parameter", rule, err)
		}
	}
}
