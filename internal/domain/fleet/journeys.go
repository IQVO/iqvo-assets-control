package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// ADR 0012: a journey is an end-to-end business story told as ordered stages, each naming the
// flows it is made of. The story is authored (config/journeys, the registry's own config); every
// hand-off between two adjacent stages is PROVEN from the flows, shown as MANUAL when a person or
// an agent starts the next stage, or reported broken; it is never drawn.

// Codes of the journey findings (ADR 0012).
const (
	JourneyUnknownFlow   = "JOURNEY_UNKNOWN_FLOW"
	JourneyBrokenHandoff = "JOURNEY_BROKEN_HANDOFF"
)

// Statuses of a hand-off.
const (
	HandoffProven = "proven"
	HandoffManual = "manual"
	HandoffBroken = "broken"
)

// JourneySourceConfig is the source of every journey: the registry's own configuration.
const JourneySourceConfig = "config"

// journeyRepository is where the journeys are authored (the evidence of their findings).
const journeyRepository = "IQVO/iqvo-assets-control"

// JourneyActor is who starts a journey: a human role, an agent or a system.
type JourneyActor struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// JourneyStage is one stage of a journey: the flows it names that the snapshot has, the ids it
// names that no flow has, and the systems of its flows.
type JourneyStage struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Summary      string   `json:"summary,omitempty"`
	Flows        []Ref    `json:"flows"`
	MissingFlows []string `json:"missingFlows"`
	Systems      []Ref    `json:"systems"`
}

// JourneyEnd is one side of a proof: the system that acts and the flow the step is in.
type JourneyEnd struct {
	System Ref `json:"system"`
	Flow   Ref `json:"flow"`
}

// JourneyProof is one message that carries the work from a stage to the next: an event one
// stage publishes and the next handles, or an operation one stage calls on a provider whose work
// continues in the next.
type JourneyProof struct {
	Message    Ref        `json:"message"`
	Technology string     `json:"technology"`
	From       JourneyEnd `json:"from"`
	To         JourneyEnd `json:"to"`
}

// JourneyStarter is a person or an agent who starts work of a stage: an actor step of one of
// the stage's flows calls an operation on a system that performs a step of the same stage.
type JourneyStarter struct {
	Actor      JourneyActor `json:"actor"`
	Message    Ref          `json:"message"`
	Technology string       `json:"technology"`
	System     Ref          `json:"system"`
	Flow       Ref          `json:"flow"`
}

// JourneyHandoff is the passage from one stage to the next: proven by its proofs (a system tells
// the next stage), manual when no system does but a person or an agent starts the next stage (its
// starters), or broken when neither shows.
type JourneyHandoff struct {
	FromStage string           `json:"fromStage"`
	ToStage   string           `json:"toStage"`
	Status    string           `json:"status"`
	Proofs    []JourneyProof   `json:"proofs"`
	Starters  []JourneyStarter `json:"starters"`
}

// JourneyHealth counts what a journey is made of and how much of it the flows prove.
type JourneyHealth struct {
	Stages       int `json:"stages"`
	Flows        int `json:"flows"`
	MissingFlows int `json:"missingFlows"`
	Handoffs     int `json:"handoffs"`
	Proven       int `json:"proven"`
	Manual       int `json:"manual"`
	Broken       int `json:"broken"`
}

// Journey is an end-to-end business story over the flows.
type Journey struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Summary  string           `json:"summary,omitempty"`
	Source   string           `json:"source"`
	Path     string           `json:"path"`
	Actor    *JourneyActor    `json:"actor,omitempty"`
	Outcome  string           `json:"outcome,omitempty"`
	Owners   []Ref            `json:"owners"`
	Domains  []Ref            `json:"domains"`
	Systems  []Ref            `json:"systems"`
	Stages   []JourneyStage   `json:"stages"`
	Handoffs []JourneyHandoff `json:"handoffs"`
	Health   JourneyHealth    `json:"health"`
}

// Ref points at the journey.
func (j *Journey) Ref() Ref { return Ref{Type: TypeJourney, ID: j.ID, Name: j.Name} }

// buildJourneys derives the journeys of the registry over the model's flows (built and merged)
// and adds their findings.
func (b *builder) buildJourneys(m *Model) {
	m.Journeys = []Journey{}
	flows := indexByID(m.Flows, func(f *Flow) string { return f.ID })
	var findings []Finding
	for _, def := range b.in.Registry.Journeys {
		j, fs := b.journey(def, flows)
		m.Journeys = append(m.Journeys, j)
		findings = append(findings, fs...)
	}
	sortBy(m.Journeys, func(j Journey) string { return j.ID })
	m.Findings = sortFindings(dedupe(append(m.Findings, findings...)))
}

// journey derives one journey: its stages over the known flows, its proven or broken hand-offs,
// its health and its findings.
func (b *builder) journey(def landscape.Journey, flows map[string]*Flow) (Journey, []Finding) {
	j := Journey{ID: def.ID, Name: def.Name, Summary: def.Summary, Source: JourneySourceConfig, Path: def.Path,
		Outcome: def.Outcome, Owners: sortRefs(b.ownerRefs(def.Owners)), Stages: []JourneyStage{}, Handoffs: []JourneyHandoff{}}
	if def.Actor != "" {
		kind, name, _ := strings.Cut(def.Actor, ":")
		j.Actor = &JourneyActor{Kind: kind, Name: name}
	}
	ev := []landscape.Evidence{{Repository: journeyRepository, Path: def.Path}}
	var out []Finding
	var domains, systems []Ref
	staged := make([][]*Flow, len(def.Stages))
	seen := map[string]bool{}
	for i, st := range def.Stages {
		s := JourneyStage{ID: st.ID, Name: st.Name, Summary: st.Summary, Flows: []Ref{}, MissingFlows: []string{}, Systems: []Ref{}}
		for _, id := range st.Flows {
			f, ok := flows[id]
			if !ok {
				s.MissingFlows = append(s.MissingFlows, id)
				out = append(out, newFinding(JourneyUnknownFlow, SeverityWarning, j.Ref(), nil, fmt.Sprintf(
					"journey %s: stage %s names the flow %s, which no flow of the snapshot has", j.ID, st.ID, id), ev))
				continue
			}
			staged[i] = append(staged[i], f)
			s.Flows = append(s.Flows, Ref{Type: TypeFlow, ID: f.ID, Name: f.Name})
			s.Systems = mergeRefs(s.Systems, f.Systems)
			domains, systems = mergeRefs(domains, f.Domains), mergeRefs(systems, f.Systems)
			if !seen[f.ID] {
				seen[f.ID] = true
				j.Health.Flows++
			}
		}
		s.Systems = sortRefs(s.Systems)
		j.Health.MissingFlows += len(s.MissingFlows)
		j.Stages = append(j.Stages, s)
	}
	j.Domains, j.Systems = sortRefs(domains), sortRefs(systems)
	for i := 0; i+1 < len(j.Stages); i++ {
		from, to := &j.Stages[i], &j.Stages[i+1]
		h := JourneyHandoff{FromStage: from.ID, ToStage: to.ID, Proofs: b.proofs(staged[i], staged[i+1]),
			Starters: b.starters(staged[i+1])}
		h.Status = handoffStatus(&h)
		switch h.Status {
		case HandoffProven:
			j.Health.Proven++
		case HandoffManual:
			j.Health.Manual++
		default:
			j.Health.Broken++
			out = append(out, newFinding(JourneyBrokenHandoff, SeverityWarning, j.Ref(), nil, fmt.Sprintf(
				"journey %s: no flow proves the hand-off from stage %s (%s) to stage %s (%s): no event the first publishes "+
					"is handled by the second, no operation it calls is served by a system working in the second, and no "+
					"person or agent starts the second", j.ID, from.ID, systemIDs(from.Systems), to.ID, systemIDs(to.Systems)), ev))
		}
		j.Handoffs = append(j.Handoffs, h)
	}
	j.Health.Stages, j.Health.Handoffs = len(j.Stages), len(j.Handoffs)
	return j, out
}

// handoffStatus is proven when a flow proves the hand-off, manual when a person or agent starts the
// next stage, else broken.
func handoffStatus(h *JourneyHandoff) string {
	if len(h.Proofs) > 0 {
		return HandoffProven
	}
	if len(h.Starters) > 0 {
		return HandoffManual
	}
	return HandoffBroken
}

// systemIDs lists the ids of systems for a finding's message ("no system" when none).
func systemIDs(refs []Ref) string {
	if len(refs) == 0 {
		return "no system"
	}
	ids := make([]string, len(refs))
	for i, r := range refs {
		ids[i] = r.ID
	}
	return strings.Join(ids, ", ")
}

// stepEnd is a step of a stage's flow, with the flow it is in.
type stepEnd struct {
	step *FlowStep
	flow *Flow
}

func (e stepEnd) end() JourneyEnd {
	return JourneyEnd{System: *e.step.System, Flow: Ref{Type: TypeFlow, ID: e.flow.ID, Name: e.flow.Name}}
}

// nextStage indexes the steps of a stage's flows a proof can land on: by the event type a handle
// step handles, and by the system that performs a step.
type nextStage struct {
	handles  map[string][]stepEnd
	performs map[string][]stepEnd
}

func (b *builder) indexStage(flows []*Flow) nextStage {
	n := nextStage{handles: map[string][]stepEnd{}, performs: map[string][]stepEnd{}}
	for _, f := range flows {
		for i := range f.Steps {
			s := &f.Steps[i]
			if s.System == nil {
				continue
			}
			n.performs[s.System.ID] = append(n.performs[s.System.ID], stepEnd{s, f})
			if ev := b.flowFacts[f.ID][s.ID].event; s.Kind == StepHandle && ev != "" {
				n.handles[ev] = append(n.handles[ev], stepEnd{s, f})
			}
		}
	}
	return n
}

// proofs are the messages that carry the work from the flows of one stage to those of the next
// (ADR 0012): an event a step of the first publishes and a step of the second handles, or an
// operation a system of the first calls on a provider that performs a step of the second. A step
// counts only with the kind and the facts the flow builder gave it, never by its title.
func (b *builder) proofs(from, to []*Flow) []JourneyProof {
	next := b.indexStage(to)
	out := []JourneyProof{}
	for _, f := range from {
		for i := range f.Steps {
			for _, p := range b.stepProofs(f, &f.Steps[i], next) {
				if !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
		}
	}
	slices.SortFunc(out, func(a, c JourneyProof) int {
		return cmp.Or(strings.Compare(a.Technology, c.Technology), strings.Compare(a.Message.ID, c.Message.ID),
			strings.Compare(a.From.Flow.ID, c.From.Flow.ID), strings.Compare(a.From.System.ID, c.From.System.ID),
			strings.Compare(a.To.Flow.ID, c.To.Flow.ID), strings.Compare(a.To.System.ID, c.To.System.ID))
	})
	return out
}

// stepProofs are the proofs one step of a stage's flow gives towards the next stage: a publish
// step reaches the steps that handle its event, a call step the steps its provider performs. A
// call to an operation no contract names (its resource is the provider itself) proves nothing.
func (b *builder) stepProofs(f *Flow, s *FlowStep, next nextStage) []JourneyProof {
	if s.System == nil {
		return nil
	}
	fact, src := b.flowFacts[f.ID][s.ID], stepEnd{s, f}
	var out []JourneyProof
	if s.Kind == StepPublish && fact.event != "" {
		msg := Ref{Type: TypeEvent, ID: fact.event, Name: fact.event[strings.LastIndex(fact.event, ".")+1:]}
		if s.Resource != nil {
			msg = *s.Resource
		}
		for _, h := range next.handles[fact.event] {
			out = append(out, JourneyProof{Message: msg, Technology: landscape.TechEvent, From: src.end(), To: h.end()})
		}
	}
	if s.Kind == StepCall && fact.provider != "" && s.Resource != nil && s.Resource.Type != TypeSystem {
		for _, p := range next.performs[fact.provider] {
			out = append(out, JourneyProof{Message: *s.Resource, Technology: fact.technology, From: src.end(), To: p.end()})
		}
	}
	return out
}

// starters are the people and agents who start work of a stage: an actor step of one of its flows
// sends a command (a query only reads, it starts nothing) to a provider that performs a step of
// the same stage. They make a
// hand-off no system proves manual rather than broken (ADR 0012).
func (b *builder) starters(flows []*Flow) []JourneyStarter {
	performs := b.indexStage(flows).performs
	out := []JourneyStarter{}
	for _, f := range flows {
		for i := range f.Steps {
			s := &f.Steps[i]
			fact := b.flowFacts[f.ID][s.ID]
			if s.Kind != StepActor || s.Actor == nil || s.Resource == nil || s.Resource.Type != TypeCommand || len(performs[fact.provider]) == 0 {
				continue
			}
			st := JourneyStarter{Actor: JourneyActor{Kind: s.Actor.Kind, Name: s.Actor.Name}, Message: *s.Resource,
				Technology: fact.technology, System: *performs[fact.provider][0].step.System, Flow: Ref{Type: TypeFlow, ID: f.ID, Name: f.Name}}
			if !slices.Contains(out, st) {
				out = append(out, st)
			}
		}
	}
	slices.SortFunc(out, func(a, c JourneyStarter) int {
		return cmp.Or(strings.Compare(a.Actor.Kind, c.Actor.Kind), strings.Compare(a.Actor.Name, c.Actor.Name),
			strings.Compare(a.Message.ID, c.Message.ID), strings.Compare(a.Flow.ID, c.Flow.ID))
	})
	return out
}

// linkJourneys lists, on every flow, the journeys whose stages name it.
func (m *Model) linkJourneys() {
	flows := indexByID(m.Flows, func(f *Flow) string { return f.ID })
	for i := range m.Journeys {
		j := &m.Journeys[i]
		for _, st := range j.Stages {
			for _, r := range st.Flows {
				if f, ok := flows[r.ID]; ok {
					f.Journeys = addRef(f.Journeys, j.Ref())
				}
			}
		}
	}
}

// EnsureJourneyLists gives a model loaded from a snapshot stored before journeys existed (ADR
// 0012) empty lists, as the import builds them: no journey, and no flow in one.
func (m *Model) EnsureJourneyLists() {
	if m.Journeys == nil {
		m.Journeys = []Journey{}
	}
	for i := range m.Flows {
		if m.Flows[i].Journeys == nil {
			m.Flows[i].Journeys = []Ref{}
		}
	}
}
