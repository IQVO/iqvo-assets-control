package fleet

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func sysRef(id string) *Ref { return &Ref{Type: TypeSystem, ID: id, Name: id} }

func evRef(id string) *Ref { return &Ref{Type: TypeEvent, ID: id, Name: id} }

// journeyFlows are four flows: placement (shop publishes OrderPlaced, calls reserve on stock),
// release (node handles OrderPlaced), reservation (stock runs a job), and titled (a step whose
// title says "publishes" but that has no kind, so it proves nothing).
func journeyFlows() (map[string]*Flow, map[string]map[string]stepFact) {
	placement := &Flow{ID: "placement", Name: "Placement", Systems: []Ref{*sysRef("shop"), *sysRef("stock")},
		Domains: []Ref{{Type: TypeDomain, ID: "retail", Name: "retail"}}, Steps: []FlowStep{
			{ID: "p1", Title: "shop publishes OrderPlaced", Kind: StepPublish, System: sysRef("shop"), Resource: evRef("OrderPlaced")},
			{ID: "p2", Title: "shop calls reserve on stock", Kind: StepCall, System: sysRef("shop"),
				Resource: &Ref{Type: TypeCommand, ID: "stock-reserve", Name: "reserve"}},
			{ID: "p3", Title: "A client calls unknown on stock", Kind: StepCall, Resource: &Ref{Type: TypeSystem, ID: "stock", Name: "stock"}},
		}}
	release := &Flow{ID: "release", Name: "Release", Systems: []Ref{*sysRef("node")},
		Domains: []Ref{{Type: TypeDomain, ID: "wms", Name: "wms"}}, Steps: []FlowStep{
			{ID: "r1", Title: "node handles OrderPlaced", Kind: StepHandle, System: sysRef("node"), Resource: evRef("OrderPlaced")},
		}}
	reservation := &Flow{ID: "reservation", Name: "Reservation", Systems: []Ref{*sysRef("stock")}, Steps: []FlowStep{
		{ID: "s1", Title: "stock runs schedule sweep", Kind: StepRun, System: sysRef("stock")},
		{ID: "s2", Title: "stock publishes Swept", Kind: StepPublish, System: sysRef("stock"), Resource: evRef("Swept")},
	}}
	titled := &Flow{ID: "titled", Name: "Titled", Systems: []Ref{*sysRef("node")}, Steps: []FlowStep{
		{ID: "t1", Title: "node publishes Swept", System: sysRef("node"), Resource: evRef("Swept")},
	}}
	// no catalog page names com.x.Ghost: the steps carry no resource, the builder still knows the type
	unpaged := &Flow{ID: "unpaged", Name: "Unpaged", Steps: []FlowStep{{ID: "u1", Kind: StepPublish, System: sysRef("shop")}}}
	ghostly := &Flow{ID: "ghostly", Name: "Ghostly", Steps: []FlowStep{{ID: "g1", Kind: StepHandle, System: sysRef("node")}}}
	// a packer starts packing: an actor step calls pack on the packer system, which works in the flow;
	// the caller of nameless only names the system, so it starts nothing
	packing := &Flow{ID: "packing", Name: "Packing", Systems: []Ref{*sysRef("packer")}, Steps: []FlowStep{
		{ID: "k1", Kind: StepActor, Actor: &FlowActor{Kind: "human", Name: "packer"}, Resource: &Ref{Type: TypeCommand, ID: "packer-pack", Name: "pack"}},
		{ID: "k2", Kind: StepActor, Actor: &FlowActor{Kind: "agent", Name: "mcp-client"}, Resource: &Ref{Type: TypeSystem, ID: "packer", Name: "packer"}},
		{ID: "k3", Kind: StepPublish, System: sysRef("packer"), Resource: evRef("Packed")},
	}}
	// an operator calls a system that does no work in the flow, and an agent only reads: no starter
	elsewhere := &Flow{ID: "elsewhere", Name: "Elsewhere", Systems: []Ref{*sysRef("packer")}, Steps: []FlowStep{
		{ID: "e1", Kind: StepActor, Actor: &FlowActor{Kind: "human", Name: "operator"}, Resource: &Ref{Type: TypeCommand, ID: "stock-reserve", Name: "reserve"}},
		{ID: "e2", Kind: StepActor, Actor: &FlowActor{Kind: "agent", Name: "reader"}, Resource: &Ref{Type: TypeQuery, ID: "packer-get", Name: "get"}},
		{ID: "e3", Kind: StepRun, System: sysRef("packer")},
	}}
	flows := map[string]*Flow{"placement": placement, "release": release, "reservation": reservation, "titled": titled,
		"unpaged": unpaged, "ghostly": ghostly, "packing": packing, "elsewhere": elsewhere}
	facts := map[string]map[string]stepFact{
		"placement": {"p1": {event: "OrderPlaced"}, "p2": {provider: "stock", technology: landscape.TechREST},
			"p3": {provider: "stock", technology: landscape.TechREST}},
		"release":     {"r1": {event: "OrderPlaced"}},
		"reservation": {"s2": {event: "Swept"}},
		// titled's step has the event fact but no kind: still no proof
		"titled":  {"t1": {event: "Swept"}},
		"unpaged": {"u1": {event: "com.x.Ghost"}},
		"ghostly": {"g1": {event: "com.x.Ghost"}},
		"packing": {"k1": {provider: "packer", technology: landscape.TechREST}, "k2": {provider: "packer", technology: landscape.TechMCP},
			"k3": {event: "Packed"}},
		"elsewhere": {"e1": {provider: "stock", technology: landscape.TechREST}, "e2": {provider: "packer", technology: landscape.TechMCP}},
	}
	return flows, facts
}

func TestJourneyHandoffs(t *testing.T) {
	two := func(a, b []string) landscape.Journey {
		return landscape.Journey{ID: "j", Name: "J", Path: "config/journeys/j.yaml", Stages: []landscape.JourneyStage{
			{ID: "s", Name: "S", Flows: a}, {ID: "t", Name: "T", Flows: b}}}
	}
	for _, c := range []struct {
		name    string
		def     landscape.Journey
		status  string
		proofs  []string // technology message from->to; a starter: actor technology message system/flow
		codes   []string
		missing int
	}{
		{"proven by event", two([]string{"placement"}, []string{"release"}), HandoffProven,
			[]string{"event OrderPlaced shop/placement->node/release"}, nil, 0},
		{"proven by an event no page names", two([]string{"unpaged"}, []string{"ghostly"}), HandoffProven,
			[]string{"event com.x.Ghost shop/unpaged->node/ghostly"}, nil, 0},
		{"proven by call", two([]string{"placement"}, []string{"reservation"}), HandoffProven,
			[]string{"rest stock-reserve shop/placement->stock/reservation"}, nil, 0},
		{"both, sorted", two([]string{"placement"}, []string{"reservation", "release"}), HandoffProven,
			[]string{"event OrderPlaced shop/placement->node/release", "rest stock-reserve shop/placement->stock/reservation"}, nil, 0},
		{"broken: the wrong direction", two([]string{"release"}, []string{"placement"}), HandoffBroken, nil,
			[]string{JourneyBrokenHandoff}, 0},
		{"broken: a title is no verb", two([]string{"titled"}, []string{"reservation"}), HandoffBroken, nil,
			[]string{JourneyBrokenHandoff}, 0},
		{"unknown flow, still proven", two([]string{"placement", "ghost"}, []string{"release"}), HandoffProven,
			[]string{"event OrderPlaced shop/placement->node/release"}, []string{JourneyUnknownFlow}, 1},
		{"every flow unknown: broken", two([]string{"ghost"}, []string{"other"}), HandoffBroken, nil,
			[]string{JourneyUnknownFlow, JourneyUnknownFlow, JourneyBrokenHandoff}, 2},
		{"manual: a person starts the next stage", two([]string{"release"}, []string{"packing"}), HandoffManual,
			[]string{"starter human:packer rest packer-pack packer/packing"}, nil, 0},
		{"broken: no system works for the operator, and a query starts nothing", two([]string{"release"}, []string{"elsewhere"}),
			HandoffBroken, nil, []string{JourneyBrokenHandoff}, 0},
		{"proven wins over manual, starters still listed", two([]string{"placement"}, []string{"release", "packing"}), HandoffProven,
			[]string{"event OrderPlaced shop/placement->node/release", "starter human:packer rest packer-pack packer/packing"}, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			flows, calls := journeyFlows()
			b := &builder{flowFacts: calls, owners: map[string]*Owner{}}
			j, fs := b.journey(c.def, flows)
			h := j.Handoffs[0]
			var proofs []string
			for _, p := range h.Proofs {
				proofs = append(proofs, p.Technology+" "+p.Message.ID+" "+p.From.System.ID+"/"+p.From.Flow.ID+"->"+p.To.System.ID+"/"+p.To.Flow.ID)
			}
			for _, s := range h.Starters {
				proofs = append(proofs, "starter "+s.Actor.Kind+":"+s.Actor.Name+" "+s.Technology+" "+s.Message.ID+" "+s.System.ID+"/"+s.Flow.ID)
			}
			var codes []string
			for _, f := range fs {
				codes = append(codes, f.Code)
				if f.Subject.Key() != "journey:j" || f.Severity != SeverityWarning || f.Evidence[0].Path != "config/journeys/j.yaml" {
					t.Fatalf("finding = %+v", f)
				}
			}
			same(t, "status", h.Status, c.status)
			same(t, "proofs", proofs, c.proofs)
			same(t, "codes", codes, c.codes)
			same(t, "missing", j.Health.MissingFlows, c.missing)
			want := JourneyHealth{Stages: 2, Flows: j.Health.Flows, MissingFlows: c.missing, Handoffs: 1}
			switch c.status {
			case HandoffProven:
				want.Proven = 1
			case HandoffManual:
				want.Manual = 1
			default:
				want.Broken = 1
			}
			same(t, "health", j.Health, want)
		})
	}
}

func TestJourneyShape(t *testing.T) {
	flows, calls := journeyFlows()
	b := &builder{flowFacts: calls, owners: map[string]*Owner{}}
	j, fs := b.journey(landscape.Journey{ID: "j", Name: "J", Actor: "agent:ops", Path: "config/journeys/j.yaml", Stages: []landscape.JourneyStage{
		{ID: "a", Name: "A", Flows: []string{"placement"}}, {ID: "b", Name: "B", Flows: []string{"release", "placement"}},
		{ID: "c", Name: "C", Flows: []string{"titled"}}}}, flows)
	same(t, "actor", *j.Actor, JourneyActor{Kind: "agent", Name: "ops"})
	same(t, "source", j.Source, JourneySourceConfig)
	same(t, "systems", systemIDs(j.Systems), "node, shop, stock")
	same(t, "domains", len(j.Domains), 2)
	same(t, "stage systems", systemIDs(j.Stages[1].Systems), "node, shop, stock")
	same(t, "health", j.Health, JourneyHealth{Stages: 3, Flows: 3, Handoffs: 2, Proven: 1, Broken: 1})
	if len(fs) != 1 || !strings.Contains(fs[0].Message, "from stage b (node, shop, stock) to stage c (node)") {
		t.Fatalf("findings = %+v", fs)
	}
	if again, _ := b.journey(landscape.Journey{ID: "j", Name: "J", Stages: j2stages()}, flows); again.Actor != nil {
		t.Fatal("a journey without an actor has none")
	}
}

func j2stages() []landscape.JourneyStage {
	return []landscape.JourneyStage{{ID: "a", Name: "A", Flows: []string{"placement"}}, {ID: "b", Name: "B", Flows: []string{"release"}}}
}

// The fixture's journeys reach the flows, the index, the domain counts and the findings.
func TestJourneysInTheModel(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	if _, ok := ix.Journey("item-intake"); !ok {
		t.Fatal("journey item-intake is not indexed")
	}
	if r, ok := ix.Resolve(TypeJourney, "reverse"); !ok || r.Name != "Reverse" {
		t.Fatalf("resolve = %+v %v", r, ok)
	}
	hits := ix.Search("item-intake")
	same(t, "search", hits[0].Type+":"+hits[0].ID, "journey:item-intake")
	rows := ix.Resources(Ref{Type: TypeJourney, ID: "item-intake"})
	same(t, "rows", len(rows), 2)
	f, _ := ix.Flow("intake")
	same(t, "flow journeys", len(f.Journeys), 2)
	codes := map[string]int{}
	for _, f := range m.Findings {
		codes[f.Code]++
	}
	same(t, "codes", []int{codes[JourneyUnknownFlow], codes[JourneyBrokenHandoff]}, []int{1, 1})
}

func TestEnsureJourneyLists(t *testing.T) {
	m := Model{Flows: []Flow{{ID: "f"}}}
	m.EnsureJourneyLists()
	if m.Journeys == nil || m.Flows[0].Journeys == nil {
		t.Fatal("an old snapshot loads with empty journey lists, never nil")
	}
}
