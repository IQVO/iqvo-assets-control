package fleet

import (
	"fmt"
	"slices"
)

// impact counts the dependents within briefingImpactDepth hops: of the subject itself where an
// impact analysis takes it, of its system for a container, entity or agent surface, of the
// member systems (outside the set) for a domain or an owner; none for a flow or a journey.
func (w *briefing) impact() {
	if w.members != nil {
		seen := map[string]bool{}
		for id := range w.members {
			im, _ := w.ix.ImpactOf(TypeSystem, id, briefingImpactDepth)
			for _, a := range im.Affected {
				if !w.members[a.Resource.ID] {
					seen[a.Resource.ID] = true
				}
			}
		}
		w.b.Impact.Dependents = len(seen)
		return
	}
	target, ok := w.impactTarget()
	if !ok {
		return
	}
	im, _ := w.ix.ImpactOf(target.Type, target.ID, briefingImpactDepth)
	w.b.Impact.Dependents = len(im.Affected)
}

// findings counts the findings about the subject (for a system, also those on its resources; for
// a domain or an owner, those of its systems), most severe first.
func (w *briefing) findings() {
	sub := w.b.Subject
	var mine []Finding
	for _, f := range w.ix.M.Findings {
		onSystem := f.System != nil && ((sub.Type == TypeSystem && f.System.ID == sub.ID) || w.members[f.System.ID])
		if f.Subject.Key() == sub.Key() || onSystem {
			mine = append(mine, f)
		}
	}
	mine = sortFindings(mine)
	for _, f := range mine {
		switch f.Severity {
		case SeverityError:
			w.b.Findings.Error++
		case SeverityWarning:
			w.b.Findings.Warning++
		default:
			w.b.Findings.Info++
		}
	}
	w.b.Findings.Top = append(w.b.Findings.Top, mine[:min(len(mine), maxBriefingFindings)]...)
}

// appearsIn lists the flows (the first few by id) and the journeys the subject takes part in.
func (w *briefing) appearsIn() {
	sub := w.b.Subject
	var flows, journeys []Ref
	for i := range w.ix.M.Flows {
		f := &w.ix.M.Flows[i]
		if w.inFlow(f) {
			flows = append(flows, Ref{Type: TypeFlow, ID: f.ID, Name: f.Name})
		}
	}
	for i := range w.ix.M.Journeys {
		j := &w.ix.M.Journeys[i]
		if w.inJourney(j, flows) {
			journeys = append(journeys, j.Ref())
		}
	}
	if sub.Type == TypeFlow {
		journeys = nonNilRefs(w.ix.flows[sub.ID].Journeys)
	}
	sortBy(flows, func(r Ref) string { return r.ID })
	sortBy(journeys, func(r Ref) string { return r.ID })
	w.b.AppearsIn = AppearsIn{Flows: nonNilRefs(flows[:min(len(flows), maxBriefingFlows)]), Journeys: nonNilRefs(journeys)}
	if len(flows) > 0 || sub.Type == TypeSystem {
		w.fact("flows", "Flows it appears in", len(flows))
	}
}

func hasRef(refs []Ref, key string) bool {
	return slices.ContainsFunc(refs, func(r Ref) bool { return r.Key() == key })
}

func (w *briefing) inFlow(f *Flow) bool {
	sub := w.b.Subject
	switch sub.Type {
	case TypeFlow, TypeJourney:
		return sub.Type == TypeJourney && hasRef(f.Journeys, sub.Key())
	case TypeDomain, TypeSubdomain:
		return hasRef(f.Domains, sub.Key()) || hasRef(f.Domains, TypeDomain+":"+sub.ID)
	case TypeUser, TypeTeam:
		return hasRef(f.Owners, sub.Key())
	case TypeEvent, TypeCommand, TypeQuery, TypeChannel, TypeEntity:
		return hasRef(f.Resources, sub.Key())
	}
	return w.b.System != nil && hasRef(f.Systems, w.b.System.Key())
}

func (w *briefing) inJourney(j *Journey, flows []Ref) bool {
	sub := w.b.Subject
	switch sub.Type {
	case TypeFlow:
		return false
	case TypeJourney:
		return false
	case TypeDomain, TypeSubdomain:
		return hasRef(j.Domains, sub.Key()) || hasRef(j.Domains, TypeDomain+":"+sub.ID)
	case TypeUser, TypeTeam:
		return hasRef(j.Owners, sub.Key())
	case TypeEvent, TypeCommand, TypeQuery, TypeChannel, TypeEntity:
		for _, st := range j.Stages {
			for _, f := range st.Flows {
				if hasRef(flows, f.Key()) {
					return true
				}
			}
		}
		return false
	}
	return w.b.System != nil && hasRef(j.Systems, w.b.System.Key())
}

// suggest lists the follow-up questions: the blast radius, how to integrate with its system, how
// it is connected to its busiest neighbour, the agent surfaces about it and similar elements.
func (w *briefing) suggest() {
	sub := w.b.Subject
	n := name(sub)
	add := func(skill, label string, args map[string]any) {
		w.b.Suggestions = append(w.b.Suggestions, Suggestion{Skill: skill, Label: label, Arguments: args})
	}
	if target, ok := w.impactTarget(); ok {
		add(SkillAssessChangeImpact, fmt.Sprintf("What breaks if %s changes?", name(target)),
			map[string]any{"target": target.Key(), "depth": 3})
	}
	if w.b.System != nil {
		add(SkillPlanIntegration, fmt.Sprintf("How do I integrate with %s?", name(*w.b.System)),
			map[string]any{"provider": w.b.System.ID})
	}
	if from, to, ok := w.traceTarget(); ok {
		add(SkillTraceConnection, fmt.Sprintf("How is %s connected to %s?", name(from), name(to)),
			map[string]any{"from": from.Key(), "to": to.Key()})
	}
	add(SkillFindCapability, fmt.Sprintf("Which agent tools touch %s?", n), map[string]any{"q": n})
	add(SkillSearchCatalog, fmt.Sprintf("Find elements like %s", n), map[string]any{"q": n})
}

// impactTarget is what a change analysis of the subject reads.
func (w *briefing) impactTarget() (Ref, bool) {
	sub := w.b.Subject
	switch sub.Type {
	case TypeSystem, TypeService, TypeEvent, TypeCommand, TypeQuery, TypeChannel:
		return sub, true
	case TypeContainer, TypeEntity, TypeAgentSurface:
		if w.b.System != nil {
			return *w.b.System, true
		}
	}
	return Ref{}, false
}

// traceTarget pairs the subject (or its system) with its busiest neighbour: for a message from a
// producer to a consumer; else the first downstream system, else the first upstream one.
func (w *briefing) traceTarget() (from, to Ref, ok bool) {
	sub := w.b.Subject
	if !slices.Contains(traceable, sub.Type) {
		if w.b.System == nil {
			return Ref{}, Ref{}, false
		}
		sub = *w.b.System
	}
	own := ""
	if w.b.System != nil {
		own = w.b.System.ID
	}
	if slices.Contains([]string{TypeEvent, TypeCommand, TypeQuery, TypeChannel}, sub.Type) && len(w.b.Upstream) > 0 {
		for _, d := range w.b.Downstream {
			if d.System.ID != w.b.Upstream[0].System.ID {
				return w.b.Upstream[0].System, d.System, true
			}
		}
	}
	for _, list := range [][]DependencySummary{w.b.Downstream, w.b.Upstream} {
		for _, d := range list {
			if d.System.ID != own {
				return sub, d.System, true
			}
		}
	}
	return Ref{}, Ref{}, false
}

// SpecificationKindsOf are the kinds of specification a system's documents offer, in the
// order openapi, asyncapi, mcp, a2a (the MCP server card and primitives are both mcp).
func SpecificationKindsOf(refs []SpecificationRef) []string {
	have := map[string]bool{}
	for _, r := range refs {
		switch r.Kind {
		case SpecMCPServerCard, SpecMCPPrimitives:
			have["mcp"] = true
		case SpecA2AAgentCard:
			have["a2a"] = true
		default:
			have[r.Kind] = true
		}
	}
	out := []string{}
	for _, k := range []string{SpecOpenAPI, SpecAsyncAPI, "mcp", "a2a"} {
		if have[k] {
			out = append(out, k)
		}
	}
	return out
}
