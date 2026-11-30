package fleet

import (
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func (b *builder) domainRef(id string) Ref {
	if d, ok := b.domains[id]; ok {
		return Ref{Type: TypeDomain, ID: d.ID, Version: d.Version, Name: d.Name}
	}
	return Ref{Type: TypeDomain, ID: id, Name: titleCase(id)}
}

func (b *builder) systemRef(id string) Ref {
	if s, ok := b.systems[id]; ok {
		return Ref{Type: TypeSystem, ID: s.ID, Name: s.Name}
	}
	return Ref{Type: TypeSystem, ID: id, Name: titleCase(id)}
}

func (b *builder) buildDomains() {
	// A domain config/applications.yaml declares carries the owners it names; a catalog entry
	// (below) owns the owners of a domain it defines.
	for _, d := range b.l.Domains {
		b.domains[d.ID] = &Domain{ID: d.ID, Name: d.Name, Summary: d.Summary, Description: d.Description,
			Subdomains: []Ref{}, Owners: b.ownerRefs(d.Owners)}
	}
	entries, _ := b.catalogEntries(landscape.EntryDomain)
	for _, e := range entries {
		d := b.ensureDomain(str(e.Front["id"]))
		b.applyDomainEntry(d, e)
	}
	subs, _ := b.catalogEntries(landscape.EntrySubdomain)
	for _, e := range subs {
		d := b.ensureDomain(str(e.Front["id"]))
		b.applyDomainEntry(d, e)
		if e.DomainID != "" && e.DomainID != d.ID {
			parent := b.ensureDomain(e.DomainID)
			ref := b.domainRef(parent.ID)
			d.Parent = &ref
		}
	}
	for _, e := range entries { // a domain may list its subdomains in `domains:`
		for _, id := range strs(e.Front["domains"]) {
			if sub, ok := b.domains[id]; ok && sub.Parent == nil && id != str(e.Front["id"]) {
				ref := b.domainRef(str(e.Front["id"]))
				sub.Parent = &ref
			}
		}
	}
	for _, d := range b.domains {
		if d.Parent != nil {
			p := b.domains[d.Parent.ID]
			p.Subdomains = addRef(p.Subdomains, Ref{Type: TypeSubdomain, ID: d.ID, Version: d.Version, Name: d.Name})
		}
	}
}

func (b *builder) ensureDomain(id string) *Domain {
	if d, ok := b.domains[id]; ok {
		return d
	}
	d := &Domain{ID: id, Name: titleCase(id), Subdomains: []Ref{}, Owners: []Ref{}}
	b.domains[id] = d
	return d
}

func (b *builder) applyDomainEntry(d *Domain, e landscape.CatalogEntry) {
	f := e.Front
	if n := str(f["name"]); n != "" {
		d.Name = n
	}
	d.Version = str(f["version"])
	if s := str(f["summary"]); s != "" {
		d.Summary = s
	}
	d.Owners = b.ownerRefs(strs(f["owners"]))
}

func (b *builder) buildSystems() {
	for i := range b.l.Applications {
		a := &b.l.Applications[i]
		b.appKinds[a.ID] = a.Kind
		b.ensureDomain(a.DomainID)
		b.systems[a.ID] = &System{ID: a.ID, Name: a.Name, Summary: a.Purpose, Description: a.Description,
			Scope: ScopeInternal, Kind: a.Kind, Domain: b.domainRef(a.DomainID), Classification: a.Classification,
			Tier: a.Tier, Repository: a.Repository, Standard: a.Standard, Owners: b.ownerRefs(a.Owners),
			Actors: []Actor{}, Services: []Ref{}, Entities: []Ref{}, DependsOn: []SystemRelationship{},
			DependedOnBy: []SystemRelationship{}}
	}
}

// externalSystem records a system outside the fleet named by an interaction, in the domain of
// the system that names it.
func (b *builder) externalSystem(id, domainID string) *System {
	if s, ok := b.systems[id]; ok {
		return s
	}
	s := &System{ID: id, Name: titleCase(id), Scope: ScopeExternal, Domain: b.domainRef(domainID),
		Standard: landscape.Standard{Level: landscape.LevelCatalog}, Owners: []Ref{}, Actors: []Actor{},
		Services: []Ref{}, Entities: []Ref{}, DependsOn: []SystemRelationship{}, DependedOnBy: []SystemRelationship{}}
	b.systems[id] = s
	return s
}

// actor records the actor of a bundle trigger (`human:<role>` or `agent:<name>`) on a system;
// `system` triggers have no actor.
func (b *builder) actor(systemID, raw string) *Actor {
	kind, name, ok := strings.Cut(raw, ":")
	if !ok || name == "" || (kind != "human" && kind != "agent") {
		return nil
	}
	a, ok := b.actors[raw]
	if !ok {
		a = &Actor{ID: raw, Kind: kind, Name: name}
		b.actors[raw] = a
	}
	if s, ok := b.systems[systemID]; ok {
		found := false
		for _, x := range s.Actors {
			found = found || x.ID == a.ID
		}
		if !found {
			s.Actors = append(s.Actors, *a)
		}
	}
	return a
}
