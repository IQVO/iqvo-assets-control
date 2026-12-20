package finding

import (
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Findings of one severity and code whose subject and application read the same once joined keep the
// order the rules produced them in: the last sort key is a strict "less", so two equal keys never swap.
func TestFindingsOfEqualSortKeysKeepTheirRuleOrder(t *testing.T) {
	l := base()
	l.Relations = []landscape.Relation{
		// "rel-a" + "beta" and "rel-ab" + "eta" both read "rel-abeta"
		rel("rel-a", landscape.ProvenanceDeclared, landscape.TechREST, landscape.RelationInteraction, "beta", "alpha", "alpha/gone", ""),
		rel("rel-ab", landscape.ProvenanceDeclared, landscape.TechREST, landscape.RelationInteraction, "eta", "alpha", "alpha/gone", ""),
	}
	fs := codes(Evaluate(l), UnresolvedInteract)
	if len(fs) != 2 || fs[0].SubjectID != "rel-a" || fs[1].SubjectID != "rel-ab" {
		t.Fatalf("unresolved = %+v", fs)
	}
	// and the other way round: the rule order, not the ids, decides
	l.Relations[0], l.Relations[1] = l.Relations[1], l.Relations[0]
	fs = codes(Evaluate(l), UnresolvedInteract)
	if len(fs) != 2 || fs[0].SubjectID != "rel-ab" || fs[1].SubjectID != "rel-a" {
		t.Fatalf("unresolved = %+v", fs)
	}
}
