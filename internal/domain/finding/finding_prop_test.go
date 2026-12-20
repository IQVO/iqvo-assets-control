package finding_test

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

var (
	propApps   = []string{"alpha", "beta", "gamma", "process-path-management", "labor-performance", "console"}
	propTypes  = []string{"com.warehouse.wms.alpha.item.ItemCreated", "com.warehouse.wms.alpha.item.ItemLost", "com.retailnetwork.rn.gamma.order.OrderPlaced"}
	propChans  = []string{"warehouse.alpha.events", "warehouse.alpha.analytics", "retailnetwork.gamma.events", "other.topic"}
	propDomain = []landscape.Domain{{ID: "wms", TypeOrg: "warehouse"}, {ID: "rn", TypeOrg: "retailnetwork"}, {ID: "ox"}}
	propIDRE   = regexp.MustCompile(`^fnd-[0-9a-f]{16}$`)
)

// propSpec is a drawn landscape in plain data, so the same landscape can be built twice (once to evaluate, once
// to compare with the input afterwards) and in any order.
type propSpec struct {
	apps      map[string]propApp
	events    []landscape.EventType
	decls     []landscape.Declaration
	relations []landscape.Relation
}

type propApp struct{ domain, level string }

func (s propSpec) build(reverse bool) *landscape.Landscape {
	l := &landscape.Landscape{Domains: slices.Clone(propDomain)}
	for _, id := range slices.Sorted(maps.Keys(s.apps)) {
		a := s.apps[id]
		l.Applications = append(l.Applications, landscape.Application{ID: id, DomainID: a.domain, Standard: landscape.Standard{Level: a.level}})
	}
	for _, e := range s.events {
		e.Channels, e.ConsumerIDs = slices.Clone(e.Channels), slices.Clone(e.ConsumerIDs)
		l.EventTypes = append(l.EventTypes, e)
	}
	l.Declarations = slices.Clone(s.decls)
	for _, r := range s.relations {
		r.Evidence = slices.Clone(r.Evidence)
		l.Relations = append(l.Relations, r)
	}
	if reverse {
		slices.Reverse(l.Applications)
		slices.Reverse(l.EventTypes)
		slices.Reverse(l.Declarations)
		slices.Reverse(l.Relations)
	}
	return l
}

func genSpec(t *rapid.T) propSpec {
	app := rapid.SampledFrom(propApps)
	s := propSpec{apps: map[string]propApp{}}
	for _, id := range propApps {
		s.apps[id] = propApp{domain: rapid.SampledFrom([]string{"wms", "rn", "ox"}).Draw(t, "domain"), level: rapid.SampledFrom([]string{landscape.LevelBundle, landscape.LevelCatalog}).Draw(t, "level")}
	}
	ev := rapid.Custom(func(t *rapid.T) landscape.EventType {
		return landscape.EventType{Type: rapid.SampledFrom(propTypes).Draw(t, "type"), ProducerID: app.Draw(t, "producer"),
			Channels:         rapid.SliceOfN(rapid.SampledFrom(propChans), 0, 2).Draw(t, "channels"),
			ConsumerIDs:      rapid.SliceOfN(app, 0, 2).Draw(t, "consumers"),
			NoConsumerReason: rapid.SampledFrom([]string{"", "fire and forget"}).Draw(t, "reason")}
	})
	decl := rapid.Custom(func(t *rapid.T) landscape.Declaration {
		return landscape.Declaration{ApplicationID: app.Draw(t, "declarer"), Channel: rapid.SampledFrom(propChans).Draw(t, "channel"),
			Owner: app.Draw(t, "owner"), EventTypes: rapid.SliceOfN(rapid.SampledFrom(propTypes), 0, 2).Draw(t, "declared"),
			Evidence: landscape.Evidence{Repository: "r", Path: "p"}}
	})
	rel := rapid.Custom(func(t *rapid.T) landscape.Relation {
		return landscape.Relation{ID: rapid.StringMatching(`rel-[0-9]{1,2}`).Draw(t, "id"),
			Kind:       rapid.SampledFrom([]string{landscape.RelationInteraction, landscape.RelationSubscription}).Draw(t, "kind"),
			Technology: rapid.SampledFrom([]string{landscape.TechREST, landscape.TechEvent, landscape.TechMCP, landscape.TechA2A}).Draw(t, "tech"),
			From:       app.Draw(t, "from"), To: app.Draw(t, "to"),
			Provenance: rapid.SampledFrom([]string{landscape.ProvenanceDeclared, landscape.ProvenancePinned}).Draw(t, "provenance"),
			Operation:  landscape.OperationRef{AssetID: rapid.SampledFrom([]string{"alpha/openapi", "ghost/openapi"}).Draw(t, "asset"), OperationID: "op"},
			Evidence:   []landscape.Evidence{{Repository: "r", Path: "p"}}}
	})
	s.events = rapid.SliceOfN(ev, 0, 6).Draw(t, "events")
	s.decls = rapid.SliceOfN(decl, 0, 6).Draw(t, "declarations")
	s.relations = rapid.SliceOfN(rel, 0, 8).Draw(t, "relations")
	return s
}

func propIDs(fs []landscape.Finding) []string {
	ids := make([]string, len(fs))
	for i, f := range fs {
		ids[i] = f.ID
	}
	return ids
}

// TestEvaluateProp: for any landscape the findings are well formed (stable fnd- id, the rule's severity,
// evidence never nil), unique by id, sorted by severity, code and subject, unchanged by evaluating twice or by
// the order the landscape lists its parts, and the landscape itself is left untouched.
func TestEvaluateProp(t *testing.T) {
	severity := map[string]string{}
	for _, r := range finding.Rules {
		severity[r.Code] = r.Severity
	}
	rank := map[string]int{finding.Error: 0, finding.Warning: 1, finding.Info: 2}
	rapid.Check(t, func(rt *rapid.T) {
		spec := genSpec(rt)
		l := spec.build(false)
		fs := finding.Evaluate(l)
		if !reflect.DeepEqual(l, spec.build(false)) {
			rt.Fatalf("Evaluate changed the landscape")
		}
		seen := map[string]bool{}
		for _, f := range fs {
			if !propIDRE.MatchString(f.ID) || seen[f.ID] || f.Severity != severity[f.Code] || f.Evidence == nil || f.Message == "" {
				rt.Fatalf("malformed or duplicate finding %+v", f)
			}
			seen[f.ID] = true
		}
		if !slices.IsSortedFunc(fs, func(a, b landscape.Finding) int {
			return cmp.Or(cmp.Compare(rank[a.Severity], rank[b.Severity]), cmp.Compare(a.Code, b.Code), cmp.Compare(a.SubjectID+a.ApplicationID, b.SubjectID+b.ApplicationID))
		}) {
			rt.Fatalf("findings are not sorted: %v", propIDs(fs))
		}
		if again := finding.Evaluate(l); !reflect.DeepEqual(fs, again) {
			rt.Fatalf("evaluating twice gives different findings")
		}
		reordered := slices.Sorted(slices.Values(propIDs(finding.Evaluate(spec.build(true)))))
		if !slices.Equal(slices.Sorted(slices.Values(propIDs(fs))), reordered) {
			rt.Fatalf("the findings depend on the order the landscape lists its parts")
		}
	})
}

// TestMissingBundleAndSiblingCallRulesProp: two rules checked against a restatement of their definition:
// MISSING_BUNDLE is one finding per application that is not at bundle level, and FORBIDDEN_SIBLING_CALL one
// per non-event relation from a context that forbids sibling calls to another application.
func TestMissingBundleAndSiblingCallRulesProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		spec := genSpec(rt)
		fs := finding.Evaluate(spec.build(false))
		gotBundle, gotSibling := map[string]bool{}, map[string]bool{}
		for _, f := range fs {
			switch f.Code {
			case finding.MissingBundle:
				gotBundle[f.SubjectID] = true
			case finding.ForbiddenSiblingCall:
				gotSibling[f.SubjectID+"|"+f.ApplicationID] = true
			}
		}
		wantBundle, wantSibling := map[string]bool{}, map[string]bool{}
		for id, a := range spec.apps {
			if a.level != landscape.LevelBundle {
				wantBundle[id] = true
			}
		}
		for _, r := range spec.relations {
			if r.Technology != landscape.TechEvent && r.From != r.To && (r.From == "process-path-management" || r.From == "labor-performance") {
				wantSibling[r.ID+"|"+r.From] = true
			}
		}
		if fmt.Sprint(gotBundle) != fmt.Sprint(wantBundle) || fmt.Sprint(gotSibling) != fmt.Sprint(wantSibling) {
			rt.Fatalf("bundle %v want %v; sibling %v want %v", gotBundle, wantBundle, gotSibling, wantSibling)
		}
	})
}
