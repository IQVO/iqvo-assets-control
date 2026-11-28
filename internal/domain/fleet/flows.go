package fleet

import (
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// flowDraft accumulates one derived flow.
type flowDraft struct {
	flow    Flow
	steps   map[string]*FlowStep
	byEvent map[string][]string // CE type -> the trigger steps it starts
}

func (d *flowDraft) step(id string) *FlowStep {
	if s, ok := d.steps[id]; ok {
		return s
	}
	s := &FlowStep{ID: id, Next: []FlowNext{}}
	d.steps[id] = s
	return s
}

func link(s *FlowStep, to, label string) {
	for _, n := range s.Next {
		if n.StepID == to {
			return
		}
	}
	s.Next = append(s.Next, FlowNext{StepID: to, Label: label})
}

// buildFlows derives one flow per business process of the bundles (interactions and
// subscriptions grouped by `business.process`, chained by their triggers) and adds the flows
// the catalog authors.
func (b *builder) buildFlows() {
	drafts := map[string]*flowDraft{}
	for i := range b.l.Relations {
		r := &b.l.Relations[i]
		if r.Provenance != landscape.ProvenanceDeclared || r.Business == nil || r.Business.Process == "" {
			continue
		}
		d, ok := drafts[r.Business.Process]
		if !ok {
			p := r.Business.Process
			d = &flowDraft{flow: Flow{ID: p, Name: titleCase(p), Source: "derived", Process: p, Capability: r.Business.Capability,
				Domains: []Ref{}, Systems: []Ref{}, Resources: []Ref{}, Owners: []Ref{}}, steps: map[string]*FlowStep{},
				byEvent: map[string][]string{}}
			drafts[p] = d
		}
		b.addFlowStep(d, r)
	}
	for _, d := range drafts {
		for _, s := range d.steps {
			if s.Resource != nil && s.Resource.Type == TypeEvent && s.Actor == nil { // a use case step, not a trigger
				for _, t := range d.byEvent[s.Resource.ID] {
					link(s, t, "triggers")
				}
			}
		}
		b.finishFlow(d)
	}
	b.catalogFlows()
}

func (b *builder) addFlowStep(d *flowDraft, r *landscape.Relation) {
	step := d.step(r.ID)
	op := r.Operation.OperationID
	if mid, ok := b.relMessages[r.ID]; ok {
		ref := b.messages[mid].Ref()
		step.Resource, op = &ref, b.messages[mid].Name
	} else {
		ref := b.systemRef(r.To)
		step.Resource = &ref
	}
	step.Title = op
	useCase := r.Business.UseCase
	if useCase == "" && len(r.Business.UseCases) > 0 {
		useCase = strings.Join(r.Business.UseCases, ", ")
	}
	if useCase != "" {
		step.Title = useCase + ": " + op
	}
	for _, sys := range []string{r.From, r.To} {
		d.flow.Systems = addRef(d.flow.Systems, b.systemRef(sys))
		if s, ok := b.systems[sys]; ok {
			d.flow.Domains = addRef(d.flow.Domains, s.Domain)
		}
	}
	for _, t := range r.Business.Triggers {
		id := stableID("trg-", d.flow.ID, t.Kind, t.Via, t.Ref, t.Actor)
		ts := d.step(id)
		kind, name, _ := strings.Cut(t.Actor, ":")
		if name == "" {
			kind, name = "system", t.Actor
		}
		ts.Actor = &FlowActor{Kind: kind, Name: name}
		ts.Title = strings.TrimSpace(name + " " + strings.TrimSpace(t.Via+" "+t.Ref))
		if mid := b.triggerMessage(r.From, t); mid != "" {
			ref := b.messages[mid].Ref()
			ts.Resource = &ref
		}
		if t.Kind == "event" {
			d.byEvent[t.Ref] = addString(d.byEvent[t.Ref], id)
		}
		link(ts, r.ID, "")
	}
}

func (b *builder) finishFlow(d *flowDraft) {
	for _, s := range d.steps {
		if s.Resource != nil {
			d.flow.Resources = addRef(d.flow.Resources, *s.Resource)
		}
		sortBy(s.Next, func(x FlowNext) string { return x.StepID })
		d.flow.Steps = append(d.flow.Steps, *s)
	}
	sortBy(d.flow.Steps, func(x FlowStep) string { return x.ID })
	for _, sys := range d.flow.Systems {
		if s, ok := b.systems[sys.ID]; ok {
			for _, o := range s.Owners {
				d.flow.Owners = addRef(d.flow.Owners, o)
			}
		}
	}
	d.flow.Domains, d.flow.Systems = sortRefs(d.flow.Domains), sortRefs(d.flow.Systems)
	d.flow.Resources, d.flow.Owners = sortRefs(d.flow.Resources), sortRefs(d.flow.Owners)
	b.flows = append(b.flows, d.flow)
}

// catalogFlows reads the flows authored in the catalog (EventCatalog's `steps` with
// `message`, `service`, `flow`, `actor`, `next_step` and `next_steps`).
func (b *builder) catalogFlows() {
	entries, _ := b.catalogEntries(landscape.EntryFlow)
	for _, e := range entries {
		f := e.Front
		d := &flowDraft{flow: Flow{ID: str(f["id"]), Name: str(f["name"]), Summary: str(f["summary"]), Source: "catalog",
			Domains: []Ref{}, Systems: []Ref{}, Resources: []Ref{}, Owners: b.ownerRefs(strs(f["owners"]))},
			steps: map[string]*FlowStep{}}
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
	s := d.step(str(st["id"]))
	s.Title = str(st["title"])
	if a := obj(st["actor"]); a != nil {
		s.Actor = &FlowActor{Kind: "human", Name: str(a["name"])}
	}
	if id, ok := b.catalogIDs[str(obj(st["message"])["id"])]; ok {
		ref := b.messages[id].Ref()
		s.Resource = &ref
	} else if svc, ok := b.services[str(obj(st["service"])["id"])]; ok {
		ref := b.serviceRef(svc.ID)
		s.Resource = &ref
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
