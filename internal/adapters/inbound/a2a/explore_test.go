package a2a

import (
	"strings"
	"testing"
)

// ADR 0015: the explorer skills answer the REST read model of their read, with its summary as the text
// part, and refuse bad arguments in band.

func TestExplainElementBriefsAnElement(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, text := w.skill(t, skillExplainElement, map[string]any{"target": "system:product-master"})
	b := env.Data.Briefing
	if env.Problem != nil || b == nil || env.Skill != skillExplainElement || b.Snapshot == "" {
		t.Fatalf("envelope = %+v", env)
	}
	if b.Subject["id"] != "product-master" || len(b.Downstream) == 0 || text != b.Summary || !strings.Contains(text, "Product Master") {
		t.Fatalf("briefing = %+v, text %q", b, text)
	}
	skills := map[string]bool{}
	for _, s := range b.Suggestions {
		skills[s.Skill] = true
	}
	for _, want := range []string{skillAssessChangeImpact, skillPlanIntegration, skillTraceConnection, skillSearchCatalog} {
		if !skills[want] {
			t.Fatalf("suggestions %v lack %s", b.Suggestions, want)
		}
	}
}

func TestTraceConnectionAnswersThePath(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, text := w.skill(t, skillTraceConnection, map[string]any{"from": "system:pick-face-replenishment", "to": "system:product-master"})
	p := env.Data.Paths
	if env.Problem != nil || p == nil || !p.Connected || p.Direct || len(p.Paths) == 0 || p.Paths[0].Length != 2 {
		t.Fatalf("envelope = %+v", env)
	}
	if text != p.Summary || !strings.Contains(text, "A dependency chain of 2 hops") {
		t.Fatalf("summary = %q", text)
	}
}

func TestPlanIntegrationAnswersTheOptions(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, text := w.skill(t, skillPlanIntegration, map[string]any{"provider": "product-master", "consumer": "slotting-optimization"})
	o := env.Data.Integration
	if env.Problem != nil || o == nil || o.Provider["id"] != "product-master" || o.Existing == nil || len(o.Recommendations) == 0 {
		t.Fatalf("envelope = %+v", env)
	}
	if text != o.Summary || !strings.Contains(text, "already depends on it") {
		t.Fatalf("summary = %q", text)
	}
}

func TestSearchCatalogFiltersAndLimits(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, text := w.skill(t, skillSearchCatalog, map[string]any{"q": "product"})
	s := env.Data.Search
	if env.Problem != nil || s == nil || s.Total == 0 || len(s.Hits) > 10 || !strings.Contains(text, "match \"product\"") {
		t.Fatalf("envelope = %+v, text %q", env, text)
	}
	env, text = w.skill(t, skillSearchCatalog, map[string]any{"q": "zzzz-nothing"})
	if env.Data.Search == nil || env.Data.Search.Total != 0 || !strings.HasPrefix(text, "no element") {
		t.Fatalf("no match = %+v %q", env, text)
	}
}

func TestSearchCatalogFiltersByMessageKind(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, _ := w.skill(t, skillSearchCatalog, map[string]any{"q": "product", "type": "message", "limit": 2})
	s := env.Data.Search
	if s == nil || len(s.Hits) == 0 || len(s.Hits) > 2 || s.Type != "message" {
		t.Fatalf("filtered = %+v", s)
	}
	for _, h := range s.Hits {
		if !matchesType("message", h.Type) {
			t.Fatalf("a %s hit for type message", h.Type)
		}
	}
}

func TestExplorerRejectionsAreAnsweredInBand(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	cases := []struct {
		name   string
		skill  string
		args   map[string]any
		status int
		slug   string
	}{
		{"explain: no target", skillExplainElement, map[string]any{}, 400, "invalid-argument"},
		{"explain: malformed target", skillExplainElement, map[string]any{"target": "product-master"}, 400, "invalid-argument"},
		{"explain: unknown type", skillExplainElement, map[string]any{"target": "galaxy:x"}, 400, "invalid-argument"},
		{"explain: unknown element", skillExplainElement, map[string]any{"target": "system:nope"}, 404, "system-not-found"},
		{"explain: unknown snapshot", skillExplainElement, map[string]any{"target": "system:product-master", "snapshot": "nope"}, 404, "snapshot-not-found"},
		{"explain: snake case", skillExplainElement, map[string]any{"target": "system:x", "snapshot_id": "x"}, 400, "invalid-argument"},
		{"trace: no to", skillTraceConnection, map[string]any{"from": "system:checkout"}, 400, "invalid-argument"},
		{"trace: a domain", skillTraceConnection, map[string]any{"from": "domain:wms", "to": "system:product-master"}, 400, "invalid-parameter"},
		{"trace: too far", skillTraceConnection, map[string]any{"from": "system:checkout", "to": "system:product-master", "maxHops": 7}, 400, "invalid-parameter"},
		{"trace: unknown", skillTraceConnection, map[string]any{"from": "system:nope", "to": "system:product-master"}, 404, "system-not-found"},
		{"plan: no provider", skillPlanIntegration, map[string]any{}, 400, "invalid-argument"},
		{"plan: unknown consumer", skillPlanIntegration, map[string]any{"provider": "product-master", "consumer": "nope"}, 404, "system-not-found"},
		{"plan: itself", skillPlanIntegration, map[string]any{"provider": "product-master", "consumer": "product-master"}, 400, "invalid-parameter"},
		{"search: no q", skillSearchCatalog, map[string]any{}, 400, "invalid-argument"},
		{"search: bad type", skillSearchCatalog, map[string]any{"q": "x", "type": "galaxy"}, 400, "invalid-argument"},
		{"search: bad limit", skillSearchCatalog, map[string]any{"q": "x", "limit": 51}, 400, "invalid-argument"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := w.skill(t, tc.skill, tc.args)
			wantProblem(t, env, tc.status, tc.slug)
		})
	}
}
