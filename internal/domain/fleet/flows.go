package fleet

import (
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// flowDraft accumulates one flow.
type flowDraft struct {
	flow     Flow
	steps    map[string]*FlowStep
	useCases map[string][]string // step id -> the use cases it runs
	handles  map[string]string   // handle step id -> the event's name (titled with its use cases)
	facts    map[string]stepFact // step id -> the event it is about, or the provider it calls
}

func newFlowDraft(f Flow) *flowDraft {
	return &flowDraft{flow: f, steps: map[string]*FlowStep{}, useCases: map[string][]string{},
		handles: map[string]string{}, facts: map[string]stepFact{}}
}

// step returns the step with that id, creating it (created true) the first time.
func (d *flowDraft) step(id string) (s *FlowStep, created bool) {
	if s, ok := d.steps[id]; ok {
		return s, false
	}
	s = &FlowStep{ID: id, Next: []FlowNext{}}
	d.steps[id] = s
	return s, true
}

func (d *flowDraft) addUseCases(id string, uc []string) {
	for _, u := range uc {
		d.useCases[id] = addString(d.useCases[id], u)
	}
}

func link(s *FlowStep, to, label string) {
	for _, n := range s.Next {
		if n.StepID == to {
			return
		}
	}
	s.Next = append(s.Next, FlowNext{StepID: to, Label: label})
}

func (b *builder) finishFlow(d *flowDraft) {
	for id, s := range d.steps {
		s.UseCase = strings.Join(d.useCases[id], ", ")
		if event, ok := d.handles[id]; ok {
			s.Title += titleUseCases(event, d.useCases[id])
		}
		if s.Resource != nil {
			d.flow.Resources = addRef(d.flow.Resources, *s.Resource)
		}
		sortBy(s.Next, func(x FlowNext) string { return x.StepID })
	}
	d.flow.Steps = orderSteps(d.steps)
	for _, sys := range d.flow.Systems {
		if s, ok := b.systems[sys.ID]; ok {
			for _, o := range s.Owners {
				d.flow.Owners = addRef(d.flow.Owners, o)
			}
		}
	}
	d.flow.Domains, d.flow.Systems = sortRefs(d.flow.Domains), sortRefs(d.flow.Systems)
	d.flow.Resources, d.flow.Owners = sortRefs(d.flow.Resources), sortRefs(d.flow.Owners)
	d.flow.Journeys = []Ref{}
	b.flows = append(b.flows, d.flow)
	if len(d.facts) > 0 {
		if b.flowFacts == nil {
			b.flowFacts = map[string]map[string]stepFact{}
		}
		b.flowFacts[d.flow.ID] = d.facts
	}
}

// titleUseCases is the use cases a handle step's title names: the ones named after the event (a
// subscription lists the use cases of all its event types), else all of them when one or two.
func titleUseCases(event string, uc []string) string {
	var named []string
	for _, u := range uc {
		if strings.Contains(u, event) {
			named = append(named, u)
		}
	}
	if len(named) == 0 && len(uc) <= 2 {
		named = uc
	}
	if len(named) == 0 {
		return ""
	}
	return " (" + strings.Join(named, ", ") + ")"
}

// orderSteps lists the steps rank by rank: the entry points, then the steps whose every
// predecessor is listed, by title within a rank; the steps of a cycle come last, by title.
func orderSteps(steps map[string]*FlowStep) []FlowStep {
	preds := map[string]int{}
	for _, s := range steps {
		for _, n := range s.Next {
			preds[n.StepID]++
		}
	}
	var rank []*FlowStep
	for _, s := range steps {
		if preds[s.ID] == 0 {
			rank = append(rank, s)
		}
	}
	out := []FlowStep{}
	listed := map[string]bool{}
	for len(rank) > 0 {
		sortBy(rank, stepTitleKey)
		var next []*FlowStep
		for _, s := range rank {
			out, listed[s.ID] = append(out, *s), true
			next = append(next, released(steps, s, preds)...)
		}
		rank = next
	}
	var rest []*FlowStep
	for _, s := range steps {
		if !listed[s.ID] {
			rest = append(rest, s)
		}
	}
	sortBy(rest, stepTitleKey)
	for _, s := range rest {
		out = append(out, *s)
	}
	return out
}

func stepTitleKey(s *FlowStep) string { return s.Title + "\x00" + s.ID }

// released counts s as listed for its next steps and returns the ones it was the last predecessor of.
func released(steps map[string]*FlowStep, s *FlowStep, preds map[string]int) []*FlowStep {
	var out []*FlowStep
	for _, n := range s.Next {
		if preds[n.StepID]--; preds[n.StepID] == 0 && steps[n.StepID] != nil {
			out = append(out, steps[n.StepID])
		}
	}
	return out
}

// catalogFlows reads the flows authored in the catalog (EventCatalog's `steps` with
// `message`, `service`, `flow`, `actor`, `next_step` and `next_steps`).
func (b *builder) catalogFlows() {
	entries, _ := b.catalogEntries(landscape.EntryFlow)
	for _, e := range entries {
		f := e.Front
		d := newFlowDraft(Flow{ID: str(f["id"]), Name: str(f["name"]), Summary: str(f["summary"]), Source: "catalog",
			Owners: b.ownerRefs(strs(f["owners"]))})
		if d.flow.Name == "" {
			d.flow.Name = titleCase(d.flow.ID)
		}
		for _, raw := range list(f["steps"]) {
			b.catalogFlowStep(d, obj(raw))
		}
		b.finishFlow(d)
	}
}

func (b *builder) catalogFlowStep(d *flowDraft, st landscape.Doc) {
	s, _ := d.step(str(st["id"]))
	s.Title = str(st["title"])
	if a := obj(st["actor"]); a != nil {
		s.Actor = &FlowActor{Kind: "human", Name: str(a["name"])}
	}
	if id, ok := b.catalogIDs[str(obj(st["message"])["id"])]; ok {
		ref := b.messages[id].Ref()
		s.Resource = &ref
	} else if svc, ok := b.services[str(obj(st["service"])["id"])]; ok {
		ref, sys := b.serviceRef(svc.ID), svc.System
		s.Resource, s.System = &ref, &sys
		d.flow.Systems = addRef(d.flow.Systems, svc.System)
		d.flow.Domains = addRef(d.flow.Domains, svc.Domain)
	}
	if n := obj(st["next_step"]); n != nil {
		link(s, str(n["id"]), str(n["label"]))
	} else if id := str(st["next_step"]); id != "" {
		link(s, id, "")
	}
	for _, raw := range list(st["next_steps"]) {
		if n := obj(raw); n != nil {
			link(s, str(n["id"]), str(n["label"]))
		} else {
			link(s, str(raw), "")
		}
	}
}
