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
		for _, x := range m.Domains {
			keys = append(keys, "domain:"+x.ID)
		}
		for _, x := range m.Systems {
			keys = append(keys, "system:"+x.ID)
		}
		for _, x := range m.Services {
			keys = append(keys, "service:"+x.ID)
		}
		for _, x := range m.Messages {
			keys = append(keys, "message:"+x.ID)
		}
		for _, x := range m.Channels {
			keys = append(keys, "channel:"+x.ID)
		}
		for _, x := range m.Flows {
			keys = append(keys, "flow:"+x.ID)
		}
		for _, x := range m.Owners {
			keys = append(keys, "owner:"+x.ID)
		}
		for _, x := range m.Relationships {
			keys = append(keys, "rel:"+x.ID)
		}
		for _, x := range m.Findings {
			keys = append(keys, "finding:"+x.ID)
		}
		unique(t, keys)
	}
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
