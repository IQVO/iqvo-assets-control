package fleet

import (
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func TestDedupeKeepsTheEvidenceOfBoth(t *testing.T) {
	s := Ref{Type: TypeSystem, ID: "a"}
	e1, e2 := landscape.Evidence{Path: "x"}, landscape.Evidence{Path: "y"}
	a := newFinding("C", SeverityInfo, s, &s, "m", []landscape.Evidence{e1})
	b := newFinding("C", SeverityInfo, s, &s, "m", []landscape.Evidence{e1, e2})
	c := newFinding("C", SeverityInfo, s, &s, "other", nil)
	got := dedupe([]Finding{a, b, c})
	same(t, "deduped", []any{len(got), got[0].Evidence, got[1].Message}, []any{2, []landscape.Evidence{e1, e2}, "other"})
	if a.ID == c.ID {
		t.Fatal("the message is part of a finding's identity")
	}
}

// TestIdentitiesAreUnique: every resource, relationship and finding id is unique (they are
// the primary keys of the PostgreSQL rows).
func TestIdentitiesAreUnique(t *testing.T) {
	for _, m := range []Model{fixture(), edgeModel()} {
		var keys []string
		keys = keysOf(keys, "domain:", m.Domains, func(x Domain) string { return x.ID })
		keys = keysOf(keys, "system:", m.Systems, func(x System) string { return x.ID })
		keys = keysOf(keys, "service:", m.Services, func(x Service) string { return x.ID })
		keys = keysOf(keys, "message:", m.Messages, func(x Message) string { return x.ID })
		keys = keysOf(keys, "channel:", m.Channels, func(x Channel) string { return x.ID })
		keys = keysOf(keys, "flow:", m.Flows, func(x Flow) string { return x.ID })
		keys = keysOf(keys, "journey:", m.Journeys, func(x Journey) string { return x.ID })
		keys = keysOf(keys, "owner:", m.Owners, func(x Owner) string { return x.ID })
		keys = keysOf(keys, "rel:", m.Relationships, func(x Relationship) string { return x.ID })
		keys = keysOf(keys, "finding:", m.Findings, func(x Finding) string { return x.ID })
		unique(t, keys)
	}
}

// keysOf appends the prefixed id of every item.
func keysOf[T any](keys []string, prefix string, items []T, id func(T) string) []string {
	for _, x := range items {
		keys = append(keys, prefix+id(x))
	}
	return keys
}

func unique(t *testing.T, keys []string) {
	t.Helper()
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			t.Fatalf("%s is not unique", k)
		}
		seen[k] = true
	}
}
