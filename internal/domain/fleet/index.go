package fleet

import (
	"strings"
)

// Index answers lookups over one immutable model.
type Index struct {
	M        *Model
	refs     map[string]Ref
	parents  map[string]Ref
	out, in  map[string][]*Relationship
	findings map[string]int
	systems  map[string]*System
	services map[string]*Service
	messages map[string]*Message
	channels map[string]*Channel
	flows    map[string]*Flow
	entities map[string]*Entity
	owners   map[string]*Owner
	domains  map[string]*Domain
	// interfaces maps the id of an interface that is not its service's own id to the service id.
	interfaces map[string]string
	containers map[string]*Container
	surfaces   map[string]*AgentSurface
	decisions  map[string]*Decision
	journeys   map[string]*Journey
}

// NewIndex indexes a model.
func NewIndex(m *Model) *Index {
	ix := &Index{M: m, refs: map[string]Ref{}, parents: map[string]Ref{}, out: map[string][]*Relationship{},
		in: map[string][]*Relationship{}, findings: map[string]int{},
		systems: indexByID(m.Systems, func(s *System) string { return s.ID }), services: indexByID(m.Services, func(s *Service) string { return s.ID }),
		messages: indexByID(m.Messages, func(x *Message) string { return x.ID }), channels: indexByID(m.Channels, func(c *Channel) string { return c.ID }),
		flows: indexByID(m.Flows, func(f *Flow) string { return f.ID }), entities: indexByID(m.Entities, func(e *Entity) string { return e.ID }),
		owners: indexByID(m.Owners, func(o *Owner) string { return o.ID }), domains: indexByID(m.Domains, func(d *Domain) string { return d.ID })}
	for _, d := range m.Domains {
		r := Ref{Type: TypeDomain, ID: d.ID, Version: d.Version, Name: d.Name}
		if d.Parent != nil {
			r.Type = TypeSubdomain
			ix.parents[r.Key()] = *d.Parent
		}
		ix.refs[r.Key()] = r
		if r.Type == TypeSubdomain { // a subdomain is also addressable as a domain
			ix.refs[TypeDomain+":"+d.ID] = r
		}
	}
	for _, s := range m.Systems {
		r := Ref{Type: TypeSystem, ID: s.ID, Name: s.Name}
		ix.refs[r.Key()] = r
		if s.Subdomain != nil {
			ix.parents[r.Key()] = *s.Subdomain
		} else {
			ix.parents[r.Key()] = ix.domainRef(s.Domain.ID)
		}
	}
	ix.interfaces = map[string]string{}
	ix.containers = indexByID(m.Containers, func(c *Container) string { return c.ID })
	ix.surfaces = indexByID(m.AgentSurfaces, func(a *AgentSurface) string { return a.ID })
	ix.decisions = indexByID(m.Decisions, func(x *Decision) string { return x.ID })
	ix.journeys = indexByID(m.Journeys, func(j *Journey) string { return j.ID })
	for i := range m.Containers {
		c := &m.Containers[i]
		ix.refs[c.Ref().Key()], ix.parents[c.Ref().Key()] = c.Ref(), c.Service
	}
	for _, s := range m.Services {
		r := Ref{Type: TypeService, ID: s.ID, Version: s.Version, Name: s.Name}
		ix.refs[r.Key()], ix.parents[r.Key()] = r, s.System
		for _, i := range s.Interfaces {
			if i.ID != s.ID {
				ix.interfaces[i.ID] = s.ID
			}
		}
	}
	for i := range m.Messages {
		x := &m.Messages[i]
		ix.refs[x.Ref().Key()] = x.Ref()
		if x.Service.ID != "" {
			ix.parents[x.Ref().Key()] = x.Service
		} else if x.System.ID != "" {
			ix.parents[x.Ref().Key()] = x.System
		}
	}
	ix.indexRest(m)
	return ix
}

func (ix *Index) indexRest(m *Model) {
	for _, c := range m.Channels {
		r := Ref{Type: TypeChannel, ID: c.ID, Name: c.Name}
		ix.refs[r.Key()] = r
		if c.Owner != nil {
			ix.parents[r.Key()] = *c.Owner
		}
	}
	for _, e := range m.Entities {
		r := Ref{Type: TypeEntity, ID: e.ID, Name: e.Name}
		ix.refs[r.Key()], ix.parents[r.Key()] = r, e.System
	}
	for _, f := range m.Flows {
		r := Ref{Type: TypeFlow, ID: f.ID, Name: f.Name}
		ix.refs[r.Key()] = r
	}
	for i := range m.Journeys {
		ix.refs[m.Journeys[i].Ref().Key()] = m.Journeys[i].Ref()
	}
	for _, o := range m.Owners {
		r := Ref{Type: o.Type, ID: o.ID, Name: o.Name}
		ix.refs[r.Key()] = r
	}
	for _, a := range m.Actors {
		ix.refs[TypeActor+":"+a.ID] = Ref{Type: TypeActor, ID: a.ID, Name: a.Name}
	}
	for i := range m.Relationships {
		r := &m.Relationships[i]
		ix.out[r.From.Key()] = append(ix.out[r.From.Key()], r)
		ix.in[r.To.Key()] = append(ix.in[r.To.Key()], r)
	}
	for _, f := range m.Findings {
		ix.findings[f.Subject.Key()]++
		if f.System != nil && f.Subject.Key() != f.System.Key() {
			ix.findings[f.System.Key()]++
		}
	}
}

func (ix *Index) domainRef(id string) Ref {
	if r, ok := ix.refs[TypeDomain+":"+id]; ok {
		return r
	}
	return Ref{Type: TypeDomain, ID: id, Name: id}
}

// Resolve finds a resource by type and id; `message` matches an event, command or query.
func (ix *Index) Resolve(typ, id string) (Ref, bool) {
	if typ == "message" {
		if x, ok := ix.messages[id]; ok {
			return x.Ref(), true
		}
		return Ref{}, false
	}
	if alias, ok := ix.ServiceOfInterface(id); ok && typ == TypeService {
		id = alias
	}
	r, ok := ix.refs[typ+":"+id]
	return r, ok
}

// ServiceOfInterface is the id of the service an interface id belongs to, when the id is not a
// service's own (the per-interface service ids before ADR 0009, e.g. `facility-layout-api`).
func (ix *Index) ServiceOfInterface(id string) (string, bool) {
	s, ok := ix.interfaces[id]
	return s, ok
}

// Parent is the resource a resource sits in: message -> service -> system -> (sub)domain;
// subdomain -> domain; channel -> owning system; entity -> system.
func (ix *Index) Parent(r Ref) (Ref, bool) {
	p, ok := ix.parents[r.Key()]
	return p, ok
}

// Findings counts the findings about a resource (for a system, also those on its resources).
func (ix *Index) Findings(r Ref) int { return ix.findings[r.Key()] }

// System, Service, Message, Channel, Flow, Entity, Owner and Domain look a resource up by id.
func (ix *Index) System(id string) (*System, bool)   { s, ok := ix.systems[id]; return s, ok }
func (ix *Index) Service(id string) (*Service, bool) { s, ok := ix.services[id]; return s, ok }
func (ix *Index) Message(id string) (*Message, bool) { x, ok := ix.messages[id]; return x, ok }
func (ix *Index) Channel(id string) (*Channel, bool) { c, ok := ix.channels[id]; return c, ok }
func (ix *Index) Flow(id string) (*Flow, bool)       { f, ok := ix.flows[id]; return f, ok }
func (ix *Index) Entity(id string) (*Entity, bool)   { e, ok := ix.entities[id]; return e, ok }
func (ix *Index) Owner(id string) (*Owner, bool)     { o, ok := ix.owners[id]; return o, ok }
func (ix *Index) Domain(id string) (*Domain, bool)   { d, ok := ix.domains[id]; return d, ok }

// AgentSurface looks an agent surface up by id.
func (ix *Index) AgentSurface(id string) (*AgentSurface, bool) {
	a, ok := ix.surfaces[id]
	return a, ok
}

// Decision looks a decision record up by id.
func (ix *Index) Decision(id string) (*Decision, bool) { x, ok := ix.decisions[id]; return x, ok }

// Journey looks a journey up by id.
func (ix *Index) Journey(id string) (*Journey, bool) { j, ok := ix.journeys[id]; return j, ok }

// Container looks a container up by id.
func (ix *Index) Container(id string) (*Container, bool) { c, ok := ix.containers[id]; return c, ok }

// ParseTarget parses `<type>:<id>` (the id may itself contain colons).
func ParseTarget(s string) (typ, id string, ok bool) {
	typ, id, ok = strings.Cut(s, ":")
	return typ, id, ok && typ != "" && id != ""
}
