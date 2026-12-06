package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

func (w *briefing) flow() {
	f := w.ix.flows[w.b.Subject.ID]
	w.b.Description = f.Summary
	w.b.Owners = nonNilRefs(f.Owners)
	w.b.Summary = fmt.Sprintf("%s is a business flow (%s) of %s across %s in %s.", f.Name, f.Source,
		plural(len(f.Steps), "step", ""), plural(len(f.Systems), "system", ""), plural(len(f.Domains), "domain", ""))
	if n := len(f.Journeys); n > 0 {
		w.b.Summary += fmt.Sprintf(" It is a stage of %s.", plural(n, "journey", ""))
	}
	w.fact("steps", "Steps", len(f.Steps))
	w.fact("systems", "Systems", len(f.Systems))
	w.fact("domains", "Domains", len(f.Domains))
	w.fact("journeys", "Journeys", len(f.Journeys))
}

func (w *briefing) journey() {
	j := w.ix.journeys[w.b.Subject.ID]
	w.b.Description = cmp.Or(j.Summary, j.Outcome)
	w.b.Owners = nonNilRefs(j.Owners)
	h := j.Health
	w.b.Summary = fmt.Sprintf("%s is a journey of %s across %s; of its %s, %d proven, %d manual and %d broken.", j.Name,
		plural(len(j.Stages), "stage", ""), plural(len(j.Systems), "system", ""), plural(len(j.Handoffs), "hand-off", ""),
		h.Proven, h.Manual, h.Broken)
	w.fact("stages", "Stages", len(j.Stages))
	w.fact("systems", "Systems", len(j.Systems))
	w.fact("handoffs", "Hand-offs", len(j.Handoffs))
	w.fact("proven", "Proven hand-offs", h.Proven)
	w.fact("manual", "Manual hand-offs", h.Manual)
	w.fact("broken", "Broken hand-offs", h.Broken)
}

func (w *briefing) entity() {
	e := w.ix.entities[w.b.Subject.ID]
	w.b.Summary = fmt.Sprintf("%s is an entity of %s (%s domain) named by %s.", e.Name, name(e.System), name(e.Domain),
		plural(len(e.Messages), "message", ""))
	w.fact("messages", "Messages", len(e.Messages))
}

func (w *briefing) owner() {
	o := w.ix.owners[w.b.Subject.ID]
	w.members = map[string]bool{}
	var names []string
	services := 0
	for i := range w.ix.M.Systems {
		s := &w.ix.M.Systems[i]
		if slices.ContainsFunc(s.Owners, func(r Ref) bool { return r.Key() == w.b.Subject.Key() }) {
			w.members[s.ID] = true
			names = append(names, s.Name)
			services += len(s.Services)
		}
	}
	w.aggregate()
	w.b.Summary = fmt.Sprintf("%s is a %s that owns %s", o.Name, o.Type, plural(len(names), "system", ""))
	if len(names) > 0 {
		w.b.Summary += " (" + joinWords(names[:min(len(names), 3)])
		if len(names) > 3 {
			w.b.Summary += fmt.Sprintf(" and %d more", len(names)-3)
		}
		w.b.Summary += ")"
	}
	w.b.Summary += ". " + w.boundarySentence("its systems")
	w.fact("systems", "Systems owned", len(names))
	w.fact("services", "Services", services)
	if o.Type == TypeTeam {
		w.fact("members", "Members", len(o.Members))
	}
}

func (w *briefing) domain() {
	d := w.ix.domains[w.b.Subject.ID]
	w.b.Description = cmp.Or(d.Description, d.Summary)
	w.b.Owners = nonNilRefs(d.Owners)
	if d.Parent != nil {
		p := *d.Parent
		w.b.Domain = &p
	}
	w.members = map[string]bool{}
	for i := range w.ix.M.Systems {
		s := &w.ix.M.Systems[i]
		if s.Domain.ID == d.ID || (s.Subdomain != nil && s.Subdomain.ID == d.ID) {
			w.members[s.ID] = true
		}
	}
	w.aggregate()
	kind := "domain"
	if d.Parent != nil {
		kind = "subdomain of " + name(*d.Parent)
	}
	c := d.Counts
	w.b.Summary = fmt.Sprintf("%s is a %s of %s, %s and %s,%s. %s", d.Name, kind,
		plural(c.Systems, "system", ""), plural(c.Services, "service", ""), plural(c.Events, "event", ""), ownedBy(d.Owners),
		w.boundarySentence("its systems"))
	w.fact("systems", "Systems", c.Systems)
	w.fact("services", "Services", c.Services)
	w.fact("events", "Events", c.Events)
	w.fact("commands", "Commands", c.Commands)
	w.fact("queries", "Queries", c.Queries)
	w.fact("subdomains", "Subdomains", len(d.Subdomains))
}

// aggregate fills upstream and downstream of a domain or an owner: the dependencies of its
// systems that cross its boundary.
func (w *briefing) aggregate() {
	var up, down []SystemRelationship
	ids := make([]string, 0, len(w.members))
	for id := range w.members {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		s := w.ix.systems[id]
		up, down = append(up, s.DependsOn...), append(down, s.DependedOnBy...)
	}
	w.b.Upstream, w.b.Downstream = summarize(up, w.members), summarize(down, w.members)
}

// boundarySentence is "Its systems depend on 3 systems outside it and 5 systems outside depend on
// them."
func (w *briefing) boundarySentence(subject string) string {
	up, down := len(w.b.Upstream), len(w.b.Downstream)
	upper := strings.ToUpper(subject[:1]) + subject[1:]
	upWords, downWords := "no system outside it", "no system outside depends on them"
	if up > 0 {
		upWords = plural(up, "system", "") + " outside it"
	}
	if down == 1 {
		downWords = "1 system outside depends on them"
	} else if down > 1 {
		downWords = fmt.Sprintf("%d systems outside depend on them", down)
	}
	return fmt.Sprintf("%s depend on %s and %s.", upper, upWords, downWords)
}

func (w *briefing) surface() {
	s := w.ix.surfaces[w.b.Subject.ID]
	w.b.Description = s.Description
	kind := "MCP tool"
	if s.Kind == SurfaceA2ASkill {
		kind = "A2A skill"
	}
	w.b.Summary = fmt.Sprintf("%s is %s %s of %s declaring authority %s (release %s).", s.Name, article(kind), kind,
		name(s.System), s.Authority, cmp.Or(s.Release, "unknown"))
	if s.Endpoint != "" {
		w.b.Summary += " Its card declares the endpoint " + s.Endpoint + "."
	}
	w.fact("kind", "Kind", s.Kind)
	w.fact("authority", "Authority", s.Authority)
	w.fact("release", "Release", s.Release)
}
