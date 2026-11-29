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
	for _, s := range m.Services {
		r := Ref{Type: TypeService, ID: s.ID, Version: s.Version, Name: s.Name}
		ix.refs[r.Key()], ix.parents[r.Key()] = r, s.System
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
	r, ok := ix.refs[typ+":"+id]
	return r, ok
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

// ParseTarget parses `<type>:<id>` (the id may itself contain colons).
func ParseTarget(s string) (typ, id string, ok bool) {
	typ, id, ok = strings.Cut(s, ":")
	return typ, id, ok && typ != "" && id != ""
}
