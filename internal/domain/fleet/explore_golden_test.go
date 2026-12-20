package fleet

import (
	"testing"
)

// exploreTargets are the `<type>:<id>` targets of every resource the fixture builds, one per
// resource, in model order.
func exploreTargets(m *Model) [][2]string {
	var out [][2]string
	add := func(typ, id string) { out = append(out, [2]string{typ, id}) }
	for i := range m.Domains {
		typ := TypeDomain
		if m.Domains[i].Parent != nil {
			typ = TypeSubdomain
		}
		add(typ, m.Domains[i].ID)
	}
	for i := range m.Systems {
		add(TypeSystem, m.Systems[i].ID)
	}
	for i := range m.Services {
		add(TypeService, m.Services[i].ID)
	}
	for i := range m.Containers {
		add(TypeContainer, m.Containers[i].ID)
	}
	for i := range m.AgentSurfaces {
		add(TypeAgentSurface, m.AgentSurfaces[i].ID)
	}
	for i := range m.Messages {
		add(m.Messages[i].Kind, m.Messages[i].ID)
	}
	for i := range m.Channels {
		add(TypeChannel, m.Channels[i].ID)
	}
	for i := range m.Flows {
		add(TypeFlow, m.Flows[i].ID)
	}
	for i := range m.Journeys {
		add(TypeJourney, m.Journeys[i].ID)
	}
	for i := range m.Entities {
		add(TypeEntity, m.Entities[i].ID)
	}
	for i := range m.Owners {
		add(m.Owners[i].Type, m.Owners[i].ID)
	}
	return out
}

// briefingView is a briefing as a reader checks it: every sentence, fact, list and count, with
// the findings by id (the model golden pins each finding field by field).
func briefingView(b Briefing) map[string]any {
	top := []string{}
	for _, f := range b.Findings.Top {
		top = append(top, f.ID)
	}
	v := map[string]any{"summary": b.Summary, "description": b.Description, "owners": b.Owners, "facts": b.Facts,
		"upstream": b.Upstream, "downstream": b.Downstream, "impact": b.Impact, "appearsIn": b.AppearsIn,
		"findings":    map[string]any{"error": b.Findings.Error, "warning": b.Findings.Warning, "info": b.Findings.Info, "top": top},
		"suggestions": b.Suggestions}
	if b.Domain != nil {
		v["domain"] = b.Domain.Key()
	}
	if b.System != nil {
		v["system"] = b.System.Key()
	}
	return v
}

// TestEveryBriefingGolden pins the briefing of every resource of the fixture: each sentence of a
// summary is a rule of its own (counts, "1 x" vs "n xs", optional clauses), so the whole set is
// the oracle a reviewer diffs.
func TestEveryBriefingGolden(t *testing.T) {
	ix := index(t)
	all := map[string]any{}
	for _, tg := range exploreTargets(ix.M) {
		b, err := ix.BriefingOf(tg[0], tg[1])
		if err != nil {
			t.Fatalf("%v: %v", tg, err)
		}
		if b.Subject.ID != tg[1] {
			t.Fatalf("%v resolved to %+v", tg, b.Subject)
		}
		all[tg[0]+":"+tg[1]] = briefingView(b)
	}
	golden(t, "briefings-all", all)
}
