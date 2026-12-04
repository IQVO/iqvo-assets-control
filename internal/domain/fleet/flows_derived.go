package fleet

import (
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// A derived flow is a graph of business steps, one per fact, whichever relation or trigger names
// it: "<System> publishes <Event>", "<System> handles <Event> (<UseCase>)", "<System> calls
// <operation> on <System>", "<Role> calls <operation> on <System>" and "<System> runs schedule
// <job>". The same event published on two channels, or named both by a subscription and by a
// trigger, is ONE step; fan-in and fan-out live in the steps' next.

// buildFlows derives one flow per business process of the bundles (the interactions and
// subscriptions that share a `business.process`) and adds the flows the catalog authors.
func (b *builder) buildFlows() {
	drafts := map[string]*flowDraft{}
	rels := map[string][]*landscape.Relation{}
	for i := range b.l.Relations {
		r := &b.l.Relations[i]
		if r.Provenance != landscape.ProvenanceDeclared || r.Business == nil || r.Business.Process == "" {
			continue
		}
		p := r.Business.Process
		if _, ok := drafts[p]; !ok {
			drafts[p] = newFlowDraft(Flow{ID: p, Name: titleCase(p), Source: "derived", Process: p})
		}
		if drafts[p].flow.Capability == "" { // the first relation that names one
			drafts[p].flow.Capability = r.Business.Capability
		}
		rels[p] = append(rels[p], r)
	}
	for p, d := range drafts {
		b.deriveFlow(d, rels[p])
	}
	b.catalogFlows()
}

// deriveFlow adds the steps of a process's relations, then links the steps each trigger adds to
// the outputs of its relation.
func (b *builder) deriveFlow(d *flowDraft, rels []*landscape.Relation) {
	outs := make([][]*FlowStep, len(rels))
	for i, r := range rels {
		outs[i] = b.relationSteps(d, r)
	}
	for i, r := range rels {
		for _, t := range r.Business.Triggers {
			for _, from := range b.triggerSteps(d, r, t) {
				for _, out := range outs[i] {
					link(from, out.ID, "")
				}
			}
		}
	}
	b.finishFlow(d)
}

// useCasesOf names the use case(s) of a business facet.
func useCasesOf(bz *landscape.Business) []string {
	if bz.UseCase != "" {
		return []string{bz.UseCase}
	}
	return bz.UseCases
}

// relationSteps adds the steps a relation proves and returns the ones its triggers lead to: a
// subscription is "<producer> publishes E -> <consumer> handles E" for each of its event types, a
// published event is "<system> publishes E", and a call is "<caller> calls <operation> on
// <provider>".
func (b *builder) relationSteps(d *flowDraft, r *landscape.Relation) []*FlowStep {
	b.flowSystem(d, r.From)
	b.flowSystem(d, r.To)
	uc := useCasesOf(r.Business)
	var outs []*FlowStep
	if r.Kind == landscape.RelationSubscription {
		for _, t := range r.Operation.EventTypes {
			h := b.handleStep(d, r.To, t, uc)
			link(b.publishStep(d, r.From, t, nil), h.ID, "")
			outs = append(outs, h)
		}
		return outs
	}
	if r.Technology != landscape.TechEvent {
		return []*FlowStep{b.callStep(d, r, uc)}
	}
	for _, t := range r.Operation.EventTypes {
		outs = append(outs, b.publishStep(d, r.From, t, uc))
	}
	return outs
}

// triggerSteps adds the steps that run a relation's use case for one trigger and returns them:
// an event is handled by the relation's system (after its producer publishes it), a schedule runs
// on it, a person or an agent calls the operation, and a call by another system is the call step
// of the flow that names the operation (or the system receiving it when the flow has none).
func (b *builder) triggerSteps(d *flowDraft, r *landscape.Relation, t landscape.Trigger) []*FlowStep {
	uc := useCasesOf(r.Business)
	switch t.Kind {
	case "event":
		h := b.handleStep(d, r.From, t.Ref, uc)
		if m, ok := b.messages[t.Ref]; ok {
			link(b.publishStep(d, m.System.ID, t.Ref, nil), h.ID, "")
		}
		return []*FlowStep{h}
	case "schedule":
		return []*FlowStep{b.systemStep(d, r.From, "runs", "schedule "+t.Ref, "schedule "+t.Ref, nil, uc)}
	}
	mid := b.triggerMessage(r.From, t)
	label := b.operationLabel(mid, t.Ref)
	if kind, name, _ := strings.Cut(t.Actor, ":"); kind == "human" || kind == "agent" {
		return []*FlowStep{b.actorStep(d, r.From, kind, name, mid, label, uc)}
	}
	callers := b.callersOf(mid)
	if len(callers) == 0 { // a caller no bundle or contract names: no actor rather than a made-up one
		s, _ := d.step(stableID("step-", "client", r.From, t.Ref))
		s.Title, s.Kind, s.Resource = "A client calls "+label+" on "+b.systemRef(r.From).Name, StepCall, b.messageRef(mid)
		d.facts[s.ID] = stepFact{provider: r.From, technology: b.callTechnology(mid, t.Via)}
		d.addUseCases(s.ID, uc)
		return []*FlowStep{s}
	}
	steps := make([]*FlowStep, len(callers))
	for i, c := range callers { // the same step as the caller's own call interaction, when the flow has it
		steps[i] = b.systemStep(d, c, "calls", r.From+"|"+t.Ref, label+" on "+b.systemRef(r.From).Name, b.messageRef(mid), uc)
		d.facts[steps[i].ID] = stepFact{provider: r.From, technology: b.callTechnology(mid, t.Via)}
	}
	return steps
}

// callersOf are the systems whose services send a message (a query or a command), sorted.
func (b *builder) callersOf(mid string) []string {
	var out []string
	for _, r := range b.rels {
		if svc, ok := b.services[r.From.ID]; ok && r.Type == RelSends && r.To.ID == mid {
			out = addString(out, svc.System.ID)
		}
	}
	slices.Sort(out)
	return out
}

func (b *builder) publishStep(d *flowDraft, system, event string, uc []string) *FlowStep {
	s := b.systemStep(d, system, "publishes", event, b.eventName(event), b.messageRef(event), uc)
	d.facts[s.ID] = stepFact{event: event}
	return s
}

// handleStep is titled with the use cases it runs ("... handles E (OpenOrTouchException)").
func (b *builder) handleStep(d *flowDraft, system, event string, uc []string) *FlowStep {
	name := b.eventName(event)
	s := b.systemStep(d, system, "handles", event, name, b.messageRef(event), uc)
	d.handles[s.ID], d.facts[s.ID] = name, stepFact{event: event}
	return s
}

// callStep: the caller calls the operation (a query or a command, else the provider system).
func (b *builder) callStep(d *flowDraft, r *landscape.Relation, uc []string) *FlowStep {
	mid := b.relMessages[r.ID]
	res := b.messageRef(mid)
	if res == nil {
		ref := b.systemRef(r.To)
		res = &ref
	}
	what := b.operationLabel(mid, r.Operation.OperationID) + " on " + b.systemRef(r.To).Name
	s := b.systemStep(d, r.From, "calls", r.To+"|"+r.Operation.OperationID, what, res, uc)
	d.facts[s.ID] = stepFact{provider: r.To, technology: b.callTechnology(mid, r.Technology)}
	return s
}

// stepFact is what a journey's hand-off is proven with (ADR 0012), as the builder knew it when it
// made the step: the CloudEvents type a publish or handle step is about (known even when no
// catalog page names the event), or the provider system of the operation a call step calls and
// the technology the call travels over (rest, mcp or a2a).
type stepFact struct{ event, provider, technology string }

// callTechnology is the technology of an operation: rest for an HTTP operation, else the
// interface kind of the service that offers it, else the fallback (the relation's or trigger's).
func (b *builder) callTechnology(mid, fallback string) string {
	m, ok := b.messages[mid]
	if !ok {
		return fallback
	}
	if m.HTTP != nil {
		return landscape.TechREST
	}
	if svc, ok := b.services[m.Service.ID]; ok {
		switch svc.Kind {
		case ServiceMCP:
			return landscape.TechMCP
		case ServiceA2A:
			return landscape.TechA2A
		case ServiceAPI:
			return landscape.TechREST
		}
	}
	return fallback
}

// stepKinds is the step kind of each verb of a system step.
var stepKinds = map[string]string{"publishes": StepPublish, "handles": StepHandle, "calls": StepCall, "runs": StepRun}

// systemStep is THE step where a system does verb on key (one per system, verb and key).
func (b *builder) systemStep(d *flowDraft, system, verb, key, what string, res *Ref, uc []string) *FlowStep {
	s, created := d.step(stableID("step-", system, verb, key))
	if created {
		sys := b.systemRef(system)
		s.Title, s.Kind = sys.Name+" "+verb+" "+what, stepKinds[verb]
		s.Actor, s.System, s.Resource = &FlowActor{Kind: "system", Name: sys.Name}, &sys, res
		b.flowSystem(d, system)
	}
	d.addUseCases(s.ID, uc)
	return s
}

// actorStep: a person or an agent calls an operation on a system.
func (b *builder) actorStep(d *flowDraft, system, kind, name, mid, label string, uc []string) *FlowStep {
	s, created := d.step(stableID("step-", kind+":"+name, system, mid, label))
	if created {
		who := strings.ReplaceAll(name, "-", " ")
		if kind == "agent" {
			who += " agent"
		}
		s.Title, s.Kind = strings.ToUpper(who[:1])+who[1:]+" calls "+label+" on "+b.systemRef(system).Name, StepActor
		s.Actor, s.Resource = &FlowActor{Kind: kind, Name: name}, b.messageRef(mid)
		d.facts[s.ID] = stepFact{provider: system, technology: b.callTechnology(mid, "")}
	}
	d.addUseCases(s.ID, uc)
	return s
}

// messageRef is the ref of a known message (nil otherwise).
func (b *builder) messageRef(id string) *Ref {
	if m, ok := b.messages[id]; ok {
		ref := m.Ref()
		return &ref
	}
	return nil
}

// eventName is the name of an event: the message's, else the CloudEvents type's last segment.
func (b *builder) eventName(t string) string {
	if m, ok := b.messages[t]; ok {
		return m.Name
	}
	return t[strings.LastIndex(t, ".")+1:]
}

// operationLabel reads an operation in words: the head of its summary (up to the first full
// stop, comma, semicolon, colon or parenthesis; lower-cased), else its name, else the bundle's
// operation id.
func (b *builder) operationLabel(mid, fallback string) string {
	m, ok := b.messages[mid]
	if !ok {
		return fallback
	}
	sum, _, _ := strings.Cut(m.Summary, ". ")
	if i := strings.IndexAny(sum, ",;:("); i >= 0 {
		sum = sum[:i]
	}
	sum = strings.TrimSuffix(strings.TrimSpace(sum), ".")
	if sum == "" {
		return m.Name
	}
	return clip(strings.ToLower(sum[:1])+sum[1:], maxLabel)
}

// maxLabel bounds an operation label in a step title.
const maxLabel = 60

// clip cuts s to at most n bytes at a word boundary, with an ellipsis.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	if i := strings.LastIndex(s, " "); i > 0 {
		s = s[:i]
	}
	return s + "…"
}

// flowSystem lists a system, and its domain, on the flow.
func (b *builder) flowSystem(d *flowDraft, id string) {
	d.flow.Systems = addRef(d.flow.Systems, b.systemRef(id))
	if s, ok := b.systems[id]; ok {
		d.flow.Domains = addRef(d.flow.Domains, s.Domain)
	}
}
