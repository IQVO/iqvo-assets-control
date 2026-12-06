package fleet

// The briefing (ADR 0015): "what is this and how does it fit?" — a context-aware explanation of
// one element: what it is in business words, its domain, system and owners, keyed facts, what it
// depends on and what depends on it, its blast radius, its findings, where it appears in flows
// and journeys, and the follow-up questions worth asking next (as A2A skill calls).

// Bounds of a briefing.
const (
	briefingImpactDepth = 2
	maxBriefingFindings = 5
	maxBriefingFlows    = 10
)

// The A2A skills a briefing suggests (ADR 0010, 0015).
const (
	SkillAssessChangeImpact = "assess_change_impact"
	SkillPlanIntegration    = "plan_integration"
	SkillTraceConnection    = "trace_connection"
	SkillFindCapability     = "find_capability"
	SkillSearchCatalog      = "search_catalog"
)

// Fact is one keyed figure of a briefing; Value is a number or a string.
type Fact struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value any    `json:"value"`
}

// BriefingImpact counts the systems that depend on the subject within Depth hops.
type BriefingImpact struct {
	Dependents int `json:"dependents"`
	Depth      int `json:"depth"`
}

// BriefingFindings counts the subject's findings per severity, with the most severe few.
type BriefingFindings struct {
	Error   int       `json:"error"`
	Warning int       `json:"warning"`
	Info    int       `json:"info"`
	Top     []Finding `json:"top"`
}

// AppearsIn are the flows (the first few) and journeys the subject takes part in.
type AppearsIn struct {
	Flows    []Ref `json:"flows"`
	Journeys []Ref `json:"journeys"`
}

// Suggestion is a follow-up question: an A2A skill of this registry and its arguments.
type Suggestion struct {
	Skill     string         `json:"skill"`
	Label     string         `json:"label"`
	Arguments map[string]any `json:"arguments"`
}

// Briefing explains one element.
type Briefing struct {
	Subject     Ref                 `json:"subject"`
	Summary     string              `json:"summary"`
	Description string              `json:"description,omitempty"`
	Domain      *Ref                `json:"domain,omitempty"`
	System      *Ref                `json:"system,omitempty"`
	Owners      []Ref               `json:"owners"`
	Facts       []Fact              `json:"facts"`
	Upstream    []DependencySummary `json:"upstream"`
	Downstream  []DependencySummary `json:"downstream"`
	Impact      BriefingImpact      `json:"impact"`
	Findings    BriefingFindings    `json:"findings"`
	AppearsIn   AppearsIn           `json:"appearsIn"`
	// Specifications are the kinds of specification document the subject's system has (openapi,
	// asyncapi, mcp, a2a); set by the caller, which reads them through their own port.
	Specifications []string     `json:"specifications"`
	Suggestions    []Suggestion `json:"suggestions"`
}

// briefing is one briefing in progress.
type briefing struct {
	ix  *Index
	b   Briefing
	sys *System
	// members are the systems a domain or an owner aggregates.
	members map[string]bool
}

// BriefingOf explains the resource a `<type>:<id>` target names (see ResolveTarget for the
// errors).
func (ix *Index) BriefingOf(typ, id string) (Briefing, error) {
	subject, err := ix.ResolveTarget(typ, id)
	if err != nil {
		return Briefing{}, err
	}
	w := &briefing{ix: ix, b: Briefing{Subject: subject, Owners: []Ref{}, Facts: []Fact{}, Upstream: []DependencySummary{},
		Downstream: []DependencySummary{}, Impact: BriefingImpact{Depth: briefingImpactDepth},
		Findings: BriefingFindings{Top: []Finding{}}, AppearsIn: AppearsIn{Flows: []Ref{}, Journeys: []Ref{}},
		Specifications: []string{}, Suggestions: []Suggestion{}}}
	if sys, ok := ix.systemRefOf(subject); ok {
		w.sys = ix.systems[sys.ID]
		w.b.System = &sys
		d := w.sys.Domain
		w.b.Domain = &d
		w.b.Owners = nonNilRefs(w.sys.Owners)
		w.b.Upstream = summarize(w.sys.DependsOn, map[string]bool{w.sys.ID: true})
		w.b.Downstream = summarize(w.sys.DependedOnBy, map[string]bool{w.sys.ID: true})
	}
	w.describe()
	w.impact()
	w.findings()
	w.appearsIn()
	w.suggest()
	return w.b, nil
}

// describe fills the type-specific parts: summary, description, facts and the lists that differ.
func (w *briefing) describe() {
	switch w.b.Subject.Type {
	case TypeSystem:
		w.system()
	case TypeService:
		w.service()
	case TypeContainer:
		w.container()
	case TypeEvent, TypeCommand, TypeQuery:
		w.message()
	case TypeChannel:
		w.channel()
	case TypeFlow:
		w.flow()
	case TypeJourney:
		w.journey()
	case TypeEntity:
		w.entity()
	case TypeUser, TypeTeam:
		w.owner()
	case TypeDomain, TypeSubdomain:
		w.domain()
	case TypeAgentSurface:
		w.surface()
	}
}

// fact adds a keyed fact; a key already present is replaced in place (keys are unique: a message's "flows" is
// both one of its own facts and the appears-in count).
func (w *briefing) fact(key, label string, value any) {
	for i := range w.b.Facts {
		if w.b.Facts[i].Key == key {
			w.b.Facts[i] = Fact{Key: key, Label: label, Value: value}
			return
		}
	}
	w.b.Facts = append(w.b.Facts, Fact{Key: key, Label: label, Value: value})
}

// ownedBy is " owned by a and b" or " with no declared owner".
func ownedBy(owners []Ref) string {
	if len(owners) == 0 {
		return " with no declared owner"
	}
	names := make([]string, 0, len(owners))
	for _, o := range owners {
		names = append(names, name(o))
	}
	return " owned by " + joinWords(names)
}
