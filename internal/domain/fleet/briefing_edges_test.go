package fleet

import (
	"testing"
)

// Briefing sentences at the edges the fixture does not reach on its own: each test edits the built
// fixture model the way another snapshot would look and pins the exact sentence.

func briefingOf(t *testing.T, m *Model, typ, id string) Briefing {
	t.Helper()
	b, err := NewIndex(m).BriefingOf(typ, id)
	if err != nil {
		t.Fatalf("%s:%s: %v", typ, id, err)
	}
	return b
}

func factOf(t *testing.T, b Briefing, key string) any {
	t.Helper()
	for _, f := range b.Facts {
		if f.Key == key {
			return f.Value
		}
	}
	t.Fatalf("%s has no fact %q: %+v", b.Subject.Key(), key, b.Facts)
	return nil
}

func TestAFlowOfNoJourneyLeavesTheStageSentenceOut(t *testing.T) {
	m := fixture()
	for i := range m.Flows {
		if m.Flows[i].ID == "intake" {
			m.Flows[i].Journeys = nil
		}
	}
	b := briefingOf(t, &m, TypeFlow, "intake")
	if want := "Intake is a business flow (derived) of 7 steps across 3 systems in 2 domains."; b.Summary != want {
		t.Fatalf("summary = %q, want %q", b.Summary, want)
	}
	if factOf(t, b, "journeys") != 0 {
		t.Fatalf("facts = %+v", b.Facts)
	}
}

// An owner of more than three systems names the first three and counts the rest.
func TestAnOwnerOfManySystemsNamesThreeAndCountsTheRest(t *testing.T) {
	m := fixture()
	owner := Ref{Type: TypeUser, ID: "claudioed", Name: "Claudio"}
	for _, id := range []string{"omega", "psi"} {
		m.Systems = append(m.Systems, System{ID: id, Name: titleCase(id), Domain: Ref{Type: TypeDomain, ID: "wms"}, Owners: []Ref{owner}})
	}
	b := briefingOf(t, &m, TypeUser, "claudioed")
	want := "Claudio is a user that owns 5 systems (Alpha, Beta Service and Console and 2 more). " +
		"Its systems depend on 2 systems outside it and 1 system outside depends on them."
	if b.Summary != want {
		t.Fatalf("summary = %q, want %q", b.Summary, want)
	}
	if factOf(t, b, "systems") != 5 {
		t.Fatalf("facts = %+v", b.Facts)
	}
	// four: one counted
	m = fixture()
	m.Systems = append(m.Systems, System{ID: "omega", Name: "Omega", Domain: Ref{Type: TypeDomain, ID: "wms"}, Owners: []Ref{owner}})
	contains(t, briefingOf(t, &m, TypeUser, "claudioed").Summary, "owns 4 systems (Alpha, Beta Service and Console and 1 more). ")
}

// A system of a subdomain is one of its members: the subdomain's boundary is that system's.
func TestASubdomainAggregatesTheSystemsInIt(t *testing.T) {
	m := fixture()
	storage := Ref{Type: TypeSubdomain, ID: "storage", Name: "Storage"}
	for i := range m.Systems {
		if m.Systems[i].ID == "alpha" {
			m.Systems[i].Subdomain = &storage
		}
	}
	b := briefingOf(t, &m, TypeSubdomain, "storage")
	if len(b.Downstream) != 2 || b.Downstream[0].System.ID != "beta" || b.Downstream[1].System.ID != "gamma" || len(b.Upstream) != 0 {
		t.Fatalf("upstream %+v downstream %+v", b.Upstream, b.Downstream)
	}
	contains(t, b.Summary, "Its systems depend on no system outside it and 2 systems outside depend on them.")
	if b.Impact.Dependents != 2 {
		t.Fatalf("impact = %+v", b.Impact)
	}
}

// A message that names no owner of its own is owned by its system's owners.
func TestAMessageWithoutOwnersIsOwnedByItsSystemsOwners(t *testing.T) {
	m := fixture()
	for i := range m.Messages {
		if m.Messages[i].ID == tCreated {
			m.Messages[i].Owners = nil
		}
	}
	b := briefingOf(t, &m, TypeEvent, tCreated)
	keys := []string{}
	for _, o := range b.Owners {
		keys = append(keys, o.Key())
	}
	if len(keys) != 2 || keys[0] != "team:platform" || keys[1] != "user:claudioed" {
		t.Fatalf("owners = %v", keys)
	}
}
