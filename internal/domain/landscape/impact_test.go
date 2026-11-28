package landscape

import (
	"errors"
	"reflect"
	"testing"
)

func impactFixture() Landscape {
	l := fixture()
	l.Relations = append(l.Relations,
		Relation{ID: "rel-console-gamma", Kind: RelationInteraction, Technology: TechREST, From: "console", To: "gamma", Provenance: ProvenancePinned,
			Operation: OperationRef{AssetID: "gamma/openapi"}},
		Relation{ID: "rel-console-beta", Kind: RelationInteraction, Technology: TechA2A, From: "console", To: "beta", Provenance: ProvenanceDeclared,
			Operation: OperationRef{AssetID: "beta/a2a", OperationID: "plan"}},
		Relation{ID: "rel-ops-console", Kind: RelationInteraction, Technology: TechREST, From: "ops", To: "console", Provenance: ProvenanceDeclared,
			Operation: OperationRef{AssetID: "console/openapi"}},
	)
	l.Applications = append(l.Applications, Application{ID: "ops"})
	return l
}

func affectedBy(im Impact) map[string]Affected {
	out := map[string]Affected{}
	for _, a := range im.Affected {
		out[a.ApplicationID] = a
	}
	return out
}

func TestParseImpactTarget(t *testing.T) {
	ok := map[string]ImpactTarget{
		"application:alpha":                 {Type: TargetApplication, ID: "alpha"},
		"event:" + tCreated:                 {Type: TargetEvent, ID: tCreated},
		"operation:alpha/openapi#listItems": {Type: TargetOperation, ID: "alpha/openapi#listItems"},
	}
	for in, want := range ok {
		got, err := ParseImpactTarget(in)
		if err != nil || got != want {
			t.Fatalf("ParseImpactTarget(%q) = %+v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "alpha", "application:", "domain:wms", "operation:alpha/openapi", "operation:#x", "operation:a#"} {
		if _, err := ParseImpactTarget(in); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("ParseImpactTarget(%q) err = %v", in, err)
		}
	}
}

func TestImpactOfAnApplication(t *testing.T) {
	l := impactFixture()
	im, err := l.Impact(ImpactTarget{Type: TargetApplication, ID: "alpha"}, 4)
	same(t, "error", err, nil)
	got := affectedBy(im)
	same(t, "affected count", len(got), 4)
	beta := got["beta"]
	same(t, "beta", []any{beta.Distance, beta.Path, len(beta.RelationIDs), beta.Technologies},
		[]any{1, []string{"alpha", "beta"}, 6, []string{TechEvent, TechMCP, TechREST}})
	g := got["gamma"]
	same(t, "gamma", []any{g.Distance, len(g.RelationIDs), g.Technologies}, []any{1, 2, []string{TechEvent}})
	console := got["console"]
	same(t, "console (reached twice at distance 2)", []any{console.Distance, console.Path, console.RelationIDs, console.Technologies},
		[]any{2, []string{"alpha", "beta", "console"}, []string{"rel-console-beta", "rel-console-gamma"}, []string{TechA2A, TechREST}})
	ops := got["ops"]
	same(t, "ops (distance 3)", []any{ops.Distance, ops.Path}, []any{3, []string{"alpha", "beta", "console", "ops"}})
	var order []string
	for _, a := range im.Affected {
		order = append(order, a.ApplicationID)
	}
	same(t, "affected order is distance then id", order, []string{"beta", "gamma", "console", "ops"})
	same(t, "relations", len(im.Relations), 11)
	for i := 1; i < len(im.Relations); i++ {
		same(t, "relations are sorted by id", im.Relations[i-1].ID < im.Relations[i].ID, true)
	}
	depths := map[int][]string{}
	for _, d := range []int{1, 2, 3} {
		shallow, _ := l.Impact(ImpactTarget{Type: TargetApplication, ID: "alpha"}, d)
		for _, a := range shallow.Affected {
			depths[d] = append(depths[d], a.ApplicationID)
		}
	}
	same(t, "depth limits", depths, map[int][]string{1: {"beta", "gamma"}, 2: {"beta", "gamma", "console"}, 3: {"beta", "gamma", "console", "ops"}})
	same(t, "target", im.Target, ImpactTarget{Type: TargetApplication, ID: "alpha"})
}

func TestImpactNeverRevisitsTheTarget(t *testing.T) {
	l := impactFixture()
	// gamma -> alpha closes a cycle alpha -> gamma -> alpha
	l.Relations = append(l.Relations, Relation{ID: "rel-cycle", Technology: TechEvent, From: "gamma", To: "alpha", Provenance: ProvenanceDerived})
	im, _ := l.Impact(ImpactTarget{Type: TargetApplication, ID: "alpha"}, 6)
	if _, ok := affectedBy(im)["alpha"]; ok {
		t.Fatalf("the target is not affected by itself: %+v", im.Affected)
	}
	if len(im.Affected) != 4 {
		t.Fatalf("affected = %+v", im.Affected)
	}
}

func TestImpactOfAnEvent(t *testing.T) {
	l := impactFixture()
	cases := []struct {
		event string
		want  []string
	}{
		{tCreated, []string{"beta", "gamma", "console", "ops"}},
		{tLost, []string{"gamma", "console", "ops"}}, // the whole-asset pin of gamma
		{tWave, []string{"beta", "console", "ops"}},
		{tDone, []string{}},
	}
	for _, tc := range cases {
		im, err := l.Impact(ImpactTarget{Type: TargetEvent, ID: tc.event}, 3)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, a := range im.Affected {
			got = append(got, a.ApplicationID)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("impact of %s = %v, want %v", tc.event, got, tc.want)
		}
	}
	im, _ := l.Impact(ImpactTarget{Type: TargetEvent, ID: tCreated}, 1)
	b := affectedBy(im)["beta"]
	if !reflect.DeepEqual(b.Path, []string{"alpha", "beta"}) || len(b.RelationIDs) != 2 {
		t.Fatalf("only the relations carrying the type: %+v", b)
	}
}

func TestImpactOfAnOperation(t *testing.T) {
	l := impactFixture()
	cases := []struct {
		target string
		want   map[string]int
	}{
		{"alpha/openapi#createItem", map[string]int{"beta": 2}},
		{"alpha/openapi#listItems", map[string]int{"beta": 1}},
		{"alpha/asyncapi#publishAlphaEvents", map[string]int{"beta": 2, "gamma": 2}},
		{"alpha/asyncapi#subscribe warehouse.alpha.analytics", map[string]int{"beta": 2, "gamma": 2}},
		{"beta/a2a#plan", map[string]int{"console": 1}},
	}
	for _, tc := range cases {
		im, err := l.Impact(ImpactTarget{Type: TargetOperation, ID: tc.target}, 1)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for _, a := range im.Affected {
			got[a.ApplicationID] = len(a.RelationIDs)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("impact of %s = %v, want %v", tc.target, got, tc.want)
		}
	}
}

func TestImpactUnknownTargets(t *testing.T) {
	l := impactFixture()
	for _, tg := range []ImpactTarget{
		{Type: TargetApplication, ID: "nope"},
		{Type: TargetEvent, ID: tMissing},
		{Type: TargetOperation, ID: "alpha/openapi#nope"},
		{Type: TargetOperation, ID: "zeta/openapi#x"},
	} {
		if _, err := l.Impact(tg, 3); !errors.Is(err, ErrUnknownTarget) {
			t.Fatalf("%+v err = %v", tg, err)
		}
	}
	if _, err := l.Impact(ImpactTarget{Type: "domain", ID: "wms"}, 3); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("unknown target type err = %v", err)
	}
}

func TestOperationMatches(t *testing.T) {
	op := Operation{ID: "send", Channel: "c.events", EventTypes: []string{"t1"}}
	cases := []struct {
		name string
		r    Relation
		want bool
	}{
		{"same channel", Relation{Technology: TechEvent, Operation: OperationRef{AssetID: "x/asyncapi", Channel: "c.events"}}, true},
		{"shared type", Relation{Technology: TechEvent, Operation: OperationRef{AssetID: "x/asyncapi", Channel: "other", EventTypes: []string{"t0", "t1"}}}, true},
		{"other channel and types", Relation{Technology: TechEvent, Operation: OperationRef{AssetID: "x/asyncapi", Channel: "other", EventTypes: []string{"t2"}}}, false},
		{"whole-asset pin", Relation{Technology: TechEvent, Operation: OperationRef{AssetID: "x/asyncapi"}}, true},
		{"whole pin of another asset", Relation{Technology: TechEvent, Operation: OperationRef{AssetID: "y/asyncapi"}}, false},
		{"rest naming it", Relation{Technology: TechREST, Operation: OperationRef{AssetID: "x/asyncapi", OperationID: "send"}}, true},
		{"rest naming another", Relation{Technology: TechREST, Operation: OperationRef{AssetID: "x/asyncapi", OperationID: "other"}}, false},
	}
	for _, tc := range cases {
		if got := operationMatches(&tc.r, "x/asyncapi", op); got != tc.want {
			t.Fatalf("%s: got %v", tc.name, got)
		}
	}
	http := Operation{ID: "get"}
	if !operationMatches(&Relation{Technology: TechEvent, Operation: OperationRef{AssetID: "x/openapi"}}, "x/openapi", http) {
		t.Fatal("an operation without a channel matches whole-asset relations of any technology")
	}
}
