package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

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

// systemFacts are the counts of what a system offers and uses.
type systemFacts struct {
	publishes, eventConsumers, consumes, operations, restOperations, surfaces, containers int
}

func (ix *Index) systemFactsOf(s *System) systemFacts {
	var f systemFacts
	f.publishes, f.eventConsumers, f.operations, f.restOperations = ix.offeredCounts(s.ID)
	f.consumes = ix.consumedEvents(s)
	for i := range ix.M.AgentSurfaces {
		if ix.M.AgentSurfaces[i].System.ID == s.ID {
			f.surfaces++
		}
	}
	for i := range ix.M.Containers {
		if ix.M.Containers[i].System.ID == s.ID {
			f.containers++
		}
	}
	return f
}

// offeredCounts counts the events a system publishes, the other systems consuming them, and the
// commands and queries it offers (in all, and over REST).
func (ix *Index) offeredCounts(id string) (publishes, eventConsumers, operations, rest int) {
	consumers := map[string]bool{}
	for i := range ix.M.Messages {
		x := &ix.M.Messages[i]
		if x.System.ID != id {
			continue
		}
		if x.Kind == TypeEvent {
			publishes++
			for _, c := range ix.systemsOfRefs(x.Consumers) {
				consumers[c] = c != "" && c != id
			}
			continue
		}
		operations++
		if ix.operationTechnology(x) == landscape.TechREST {
			rest++
		}
	}
	for _, other := range consumers {
		if other {
			eventConsumers++
		}
	}
	return publishes, eventConsumers, operations, rest
}

// consumedEvents counts the distinct events of other systems a system's services receive.
func (ix *Index) consumedEvents(s *System) int {
	consumed := map[string]bool{}
	for _, svc := range s.Services {
		for _, r := range ix.in[svc.Key()] {
			if r.Type == RelReceives && r.From.Type == TypeEvent && ix.messageSystem(r.From.ID) != s.ID {
				consumed[r.From.ID] = true
			}
		}
	}
	return len(consumed)
}

func (w *briefing) system() {
	s := w.sys
	f := w.ix.systemFactsOf(s)
	w.b.Description = cmp.Or(s.Description, s.Summary)
	where := fmt.Sprintf("in the %s domain", name(s.Domain))
	if s.Subdomain != nil {
		where = fmt.Sprintf("in the %s subdomain of %s", name(*s.Subdomain), name(s.Domain))
	}
	scope := cmp.Or(s.Scope, ScopeInternal)
	sentences := []string{fmt.Sprintf("%s is %s %s system %s%s.", s.Name, article(scope), scope, where, ownedBy(s.Owners))}
	var offers []string
	if f.publishes > 0 {
		offers = append(offers, fmt.Sprintf("publishes %s consumed by %s", plural(f.publishes, "event", ""),
			plural(f.eventConsumers, "system", "")))
	}
	if f.consumes > 0 {
		offers = append(offers, fmt.Sprintf("consumes %s of other systems", plural(f.consumes, "event", "")))
	}
	if f.restOperations > 0 {
		offers = append(offers, fmt.Sprintf("offers %s", plural(f.restOperations, "REST operation", "")))
	}
	if f.surfaces > 0 {
		offers = append(offers, fmt.Sprintf("exposes %s to agents", plural(f.surfaces, "MCP tool or A2A skill", "MCP tools and A2A skills")))
	}
	if len(offers) > 0 {
		sentences = append(sentences, "It "+joinWords(offers)+".")
	}
	sentences = append(sentences, dependencySentence(len(w.b.Upstream), len(w.b.Downstream)))
	w.b.Summary = strings.Join(sentences, " ")
	w.fact("scope", "Scope", scope)
	w.fact("services", "Services", len(s.Services))
	w.fact("containers", "Containers", f.containers)
	w.fact("publishes", "Events published", f.publishes)
	w.fact("eventConsumers", "Systems consuming its events", f.eventConsumers)
	w.fact("consumes", "Events consumed", f.consumes)
	w.fact("restOperations", "REST operations", f.restOperations)
	w.fact("operations", "Commands and queries", f.operations)
	w.fact("agentSurfaces", "Agent surfaces", f.surfaces)
	w.fact("dependsOn", "Depends on", len(w.b.Upstream))
	w.fact("dependedOnBy", "Depended on by", len(w.b.Downstream))
}

// dependencySentence is "It depends on 2 systems and 14 systems depend on it."
func dependencySentence(up, down int) string {
	if up == 0 && down == 0 {
		return "It has no dependency on another system and no system depends on it."
	}
	if down == 0 {
		return fmt.Sprintf("It depends on %s and no system depends on it.", plural(up, "system", ""))
	}
	if up == 0 {
		return fmt.Sprintf("It depends on no other system; %s on it.", dependOn(down))
	}
	return fmt.Sprintf("It depends on %s and %s on it.", plural(up, "system", ""), dependOn(down))
}

func dependOn(n int) string {
	if n == 1 {
		return "1 system depends"
	}
	return fmt.Sprintf("%d systems depend", n)
}

func (w *briefing) service() {
	s := w.ix.services[w.b.Subject.ID]
	w.b.Description = s.Summary
	w.b.Owners = nonNilRefs(s.Owners)
	kinds := make([]string, 0, len(s.Interfaces))
	for _, i := range s.Interfaces {
		kinds = addString(kinds, i.Kind)
	}
	w.b.Summary = fmt.Sprintf("%s is the %s service of %s (%s domain)%s. It has %s (%s), sends %s and receives %s, and runs on %s.",
		s.Name, s.Kind, name(s.System), name(s.Domain), ownedBy(s.Owners), plural(len(s.Interfaces), "interface", ""),
		cmp.Or(joinWords(kinds), "none"), plural(len(s.Sends), "message", ""), plural(len(s.Receives), "message", ""),
		plural(len(s.Containers), "container", ""))
	w.fact("kind", "Kind", s.Kind)
	w.fact("interfaces", "Interfaces", len(s.Interfaces))
	w.fact("sends", "Messages sent", len(s.Sends))
	w.fact("receives", "Messages received", len(s.Receives))
	w.fact("containers", "Containers", len(s.Containers))
}

func (w *briefing) container() {
	c := w.ix.containers[w.b.Subject.ID]
	runtime := c.Runtime
	if c.Technology != "" {
		runtime += ", " + c.Technology
	}
	serves := "no interface"
	if len(c.Serves) > 0 {
		serves = "the " + joinWords(c.Serves) + " " + pluralWord(len(c.Serves), "interface")
	}
	w.b.Summary = fmt.Sprintf("%s is %s %s container (%s) of %s, serving %s. %s", c.Name, article(c.Kind), c.Kind, runtime,
		name(c.System), serves, dependencySentence(len(w.b.Upstream), len(w.b.Downstream)))
	w.b.Summary = strings.Replace(w.b.Summary, ". It ", ". Its system ", 1)
	w.fact("kind", "Kind", c.Kind)
	w.fact("runtime", "Runtime", c.Runtime)
	if c.Technology != "" {
		w.fact("technology", "Technology", c.Technology)
	}
	w.fact("ports", "Ports", len(c.Ports))
	w.fact("serves", "Interfaces served", len(c.Serves))
}

func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func (w *briefing) message() {
	x := w.ix.messages[w.b.Subject.ID]
	w.b.Description = cmp.Or(x.Summary, x.Description)
	if len(x.Owners) > 0 {
		w.b.Owners = x.Owners
	}
	producers, consumers := w.ix.systemsOfRefs(x.Producers), w.ix.systemsOfRefs(x.Consumers)
	w.b.Upstream = w.ix.parties(x, producers, RelSends)
	w.b.Downstream = w.ix.parties(x, consumers, RelReceives)
	owner := name(x.System)
	var s string
	if x.Kind == TypeEvent {
		s = fmt.Sprintf("%s is an event of %s (%s domain), published by %s and consumed by %s", x.Name, owner, name(x.Domain),
			plural(len(producers), "system", ""), plural(len(consumers), "system", ""))
		if len(x.Channels) > 0 {
			s += " on " + channelNames(x.Channels)
		}
		s += "."
	} else {
		tech := w.ix.operationTechnology(x)
		over := cmp.Or(tech, "an unnamed technology")
		if x.HTTP != nil {
			over += fmt.Sprintf(" (%s %s)", x.HTTP.Method, x.HTTP.Path)
		}
		callers := slices.DeleteFunc(slices.Clone(producers), func(id string) bool { return id == x.System.ID })
		s = fmt.Sprintf("%s is %s %s %s offers over %s, called by %s.", x.Name, article(x.Kind), x.Kind, owner, over,
			plural(len(callers), "other system", ""))
	}
	if n := len(x.Flows); n > 0 {
		s += fmt.Sprintf(" It appears in %s.", plural(n, "flow", ""))
	}
	w.b.Summary = s
	w.fact("kind", "Kind", x.Kind)
	if x.Version != "" {
		w.fact("version", "Version", x.Version)
	}
	w.fact("producers", "Producing systems", len(producers))
	w.fact("consumers", "Consuming systems", len(consumers))
	w.fact("channels", "Channels", len(x.Channels))
	w.fact("triggers", "Messages it triggers", len(x.Triggers))
	w.fact("flows", "Flows", len(x.Flows))
}

func channelNames(cs []Ref) string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, name(c))
	}
	return pluralWord(len(cs), "channel") + " " + joinWords(names)
}

// parties summarise the producing (or consuming) systems of a message, each carrying the message
// over the technologies of its relationships.
func (ix *Index) parties(x *Message, systems []string, relType string) []DependencySummary {
	out := []DependencySummary{}
	for _, id := range systems {
		s, ok := ix.systems[id]
		if !ok {
			continue
		}
		d := DependencySummary{System: s.ref(), Technologies: []string{}, Messages: []DependencyMessage{}}
		for _, r := range ix.relationsOf(x.Ref(), relType) {
			if ix.systemOf(r.service) == id && r.technology != "" {
				d.Technologies = addString(d.Technologies, r.technology)
			}
		}
		for _, t := range d.Technologies {
			d.Messages = append(d.Messages, DependencyMessage{Ref: x.Ref(), Technology: t})
		}
		out = append(out, capMessages(d))
	}
	sortSummaries(out)
	return out
}

// serviceEnd is the service end of a sends or receives relationship of a message.
type serviceEnd struct {
	service    Ref
	technology string
}

func (ix *Index) relationsOf(msg Ref, relType string) []serviceEnd {
	var out []serviceEnd
	if relType == RelSends {
		for _, r := range ix.in[msg.Key()] {
			if r.Type == RelSends {
				out = append(out, serviceEnd{r.From, r.Technology})
			}
		}
		return out
	}
	for _, r := range ix.out[msg.Key()] {
		if r.Type == RelReceives {
			out = append(out, serviceEnd{r.To, r.Technology})
		}
	}
	return out
}

func (w *briefing) channel() {
	c := w.ix.channels[w.b.Subject.ID]
	producers, consumers := w.ix.systemsOfRefs(c.Producers), w.ix.systemsOfRefs(c.Consumers)
	w.b.Upstream, w.b.Downstream = w.ix.systemList(producers), w.ix.systemList(consumers)
	owner := "no declared owner"
	if c.Owner != nil {
		owner = name(*c.Owner)
	}
	w.b.Summary = fmt.Sprintf("%s is %s %s channel (%s) owned by %s that carries %s from %s to %s.", c.Name,
		article(cmp.Or(c.Protocol, "message")), cmp.Or(c.Protocol, "message"), c.Address, owner,
		plural(len(c.Messages), "message", ""), plural(len(producers), "producing system", ""),
		plural(len(consumers), "consuming system", ""))
	w.fact("address", "Address", c.Address)
	w.fact("messages", "Messages", len(c.Messages))
	w.fact("producers", "Producing systems", len(producers))
	w.fact("consumers", "Consuming systems", len(consumers))
}

// systemList summarises systems with nothing carried (a channel's producers and consumers).
func (ix *Index) systemList(ids []string) []DependencySummary {
	out := []DependencySummary{}
	for _, id := range ids {
		if s, ok := ix.systems[id]; ok {
			out = append(out, DependencySummary{System: s.ref(), Technologies: []string{}, Messages: []DependencyMessage{}})
		}
	}
	return out
}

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
