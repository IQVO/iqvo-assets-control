package mcp_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// ADR 0011 (AC-F2): list_findings, list_resources(findings) and list_related(systems/findings) filter
// by the rule id or a prefix of it (agent-, a2a-, context-).

func governanceHarness(t *testing.T) *harness {
	t.Helper()
	sys := func(id string) *fleet.Ref { return &fleet.Ref{Type: fleet.TypeSystem, ID: id, Name: id} }
	f := func(id, rule, severity, system string) fleet.Finding {
		code := strings.ToUpper(strings.ReplaceAll(rule, "-", "_"))
		if rule == "" {
			code = "ORPHAN_EVENT"
		}
		return fleet.Finding{ID: id, Code: code, Rule: rule, Severity: severity, System: sys(system), Message: id,
			Subject:  fleet.Ref{Type: fleet.TypeAgentSurface, ID: system + ":mcp-tool:x", Name: "x", Version: "1.0.0"},
			Evidence: []landscape.Evidence{{Repository: "IQVO/" + system, Path: "system/1.0.0/mcp/primitives.json", Field: "/tools/0"}}}
	}
	m := &fleet.Model{Systems: []fleet.System{{ID: "dock"}, {ID: "yard"}}, Findings: []fleet.Finding{
		f("fnd-1", "agent-surface-no-authority", "warning", "dock"),
		f("fnd-2", "agent-write-below-l3", "warning", "yard"),
		f("fnd-3", "a2a-too-many-skills", "warning", "dock"),
		f("fnd-4", "context-mcp-without-agent", "info", "yard"),
		f("fnd-5", "", "warning", "dock"),
	}}
	store := memory.NewStore()
	at := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	sn, err := snapshot.Request("snap-1", at, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sn.Start(at); err != nil {
		t.Fatal(err)
	}
	if err := sn.Complete(at, []snapshot.Source{{Kind: snapshot.SourceEcosystem, Repository: "IQVO/ecosystem", Ref: "develop", Commit: "c"}}, snapshot.Stats{}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveCompleted(context.Background(), sn, m); err != nil {
		t.Fatal(err)
	}
	r, err := usecases.NewReader(store, store)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, session: connect(t, r), world: world{reader: r, snapshot: "snap-1", store: store}}
}

func ruleIDs(items []fleet.Finding) []string {
	return ids(items, func(f fleet.Finding) string { return f.ID })
}

func TestListFindingsFiltersByRulePrefix(t *testing.T) {
	h := governanceHarness(t)
	for args, want := range map[string]string{
		`{"rule":"agent-"}`:                      "fnd-1,fnd-2",
		`{"rule":"a2a-"}`:                        "fnd-3",
		`{"rule":"context-"}`:                    "fnd-4",
		`{"rule":"agent-write-below-l3"}`:        "fnd-2",
		`{"rule":"agent-","system":"yard"}`:      "fnd-2",
		`{"rule":"agent-","severity":"info"}`:    "",
		`{"rule":"a2a-too-many-skills"}`:         "fnd-3",
		`{"rule":"orphan-"}`:                     "",
		`{"severity":"warning","rule":"agent-"}`: "fnd-1,fnd-2",
	} {
		var l list[fleet.Finding]
		h.structured("list_findings", args, &l)
		if got := strings.Join(ruleIDs(l.Items), ","); got != want {
			t.Errorf("list_findings %s = %q, want %q", args, got, want)
		}
	}
	var l list[fleet.Finding]
	h.structured("list_findings", `{"rule":"agent-write-below-l3"}`, &l)
	f := l.Items[0]
	if f.Rule != "agent-write-below-l3" || f.Code != "AGENT_WRITE_BELOW_L3" || f.Subject.Type != fleet.TypeAgentSurface || f.Subject.Version != "1.0.0" ||
		f.Evidence[0].Field != "/tools/0" {
		t.Fatalf("finding = %+v", f)
	}
}

func TestParityToolsFilterFindingsByRule(t *testing.T) {
	h := governanceHarness(t)
	got := func(tool, args string) string {
		return strings.Join(itemIDs(h.page(tool, args).Items), ",")
	}
	if g := got("list_resources", `{"collection":"findings","rule":"a2a-"}`); g != "fnd-3" {
		t.Errorf("list_resources = %q", g)
	}
	if g := got("list_related", `{"collection":"systems","id":"dock","relation":"findings","rule":"agent-"}`); g != "fnd-1" {
		t.Errorf("list_related = %q", g)
	}
	for tool, args := range map[string]string{
		"list_resources": `{"collection":"systems","rule":"agent-"}`,
		"list_related":   `{"collection":"systems","id":"dock","relation":"services","rule":"agent-"}`,
	} {
		if g := h.failure(tool, args); !strings.HasPrefix(g, "invalid-parameter: rule: does not filter") {
			t.Errorf("%s %s = %q", tool, args, g)
		}
	}
}

func TestAMalformedRuleFilterIsAnInvalidParameter(t *testing.T) {
	h := governanceHarness(t)
	for tool, args := range map[string]string{
		"list_findings":  `{"rule":"AGENT-"}`,
		"list_resources": `{"collection":"findings","rule":"agent_"}`,
		"list_related":   `{"collection":"systems","id":"dock","relation":"findings","rule":"a b"}`,
	} {
		if g := h.failure(tool, args); !strings.HasPrefix(g, "invalid-parameter: rule: must be a rule id") {
			t.Errorf("%s %s = %q", tool, args, g)
		}
	}
}
