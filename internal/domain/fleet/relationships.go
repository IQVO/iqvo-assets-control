package fleet

import (
	"slices"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// provenanceOrder sorts a relationship's provenances.
var provenanceOrder = map[string]int{ProvenanceCatalog: 0, ProvenanceDeclared: 1, ProvenanceDerived: 2, ProvenancePinned: 3}

// dependsOnLabels names a dependency by its technology.
var dependsOnLabels = map[string]string{landscape.TechREST: "calls via REST", landscape.TechEvent: "consumes events from",
	landscape.TechMCP: "uses MCP tools of", landscape.TechA2A: "delegates via A2A to"}

// relate records one fact; the same fact from another source adds its provenance and evidence to
// the one relationship.
func (b *builder) relate(typ string, from, to Ref, channel *Ref, tech, provenance string, ev []landscape.Evidence,
	business *landscape.Business) *Relationship {
	key := typ + "|" + from.Key() + "|" + to.Key() // one service sends one message once, whatever the channel
	if typ == RelDependsOn {
		key += "|" + tech // one dependency per technology
	}
	r, ok := b.rels[key]
	if !ok {
		r = &Relationship{ID: stableID("rsh-", key), Type: typ, From: from, To: to, Provenance: []string{},
			Evidence: []landscape.Evidence{}}
		if typ == RelDependsOn {
			r.Label = dependsOnLabels[tech]
		}
		b.rels[key] = r
	}
	if r.Channel == nil {
		r.Channel = channel
	}
	if r.Technology == "" {
		r.Technology = tech
	}
	if !slices.Contains(r.Provenance, provenance) {
		r.Provenance = append(r.Provenance, provenance)
		sortProvenance(r.Provenance)
	}
	for _, e := range ev {
		if !slices.Contains(r.Evidence, e) {
			r.Evidence = append(r.Evidence, e)
		}
	}
	if r.Business == nil {
		r.Business = business
	}
	return r
}

// bundleOf is the bundle an application's assets were taken from (nil when catalog level).
func (b *builder) bundleOf(app string) *landscape.Bundle {
	sys, ok := b.systems[app]
	if !ok || sys.Standard.Level != landscape.LevelBundle {
		return nil
	}
	for i := range b.in.Bundles {
		if x := &b.in.Bundles[i]; x.Application == app && x.Version == sys.Standard.BundleVersion {
			return x
		}
	}
	return nil
}

// specEvidence is the evidence of a fact read from a contract document of an application: a
// bundle file (declared) or an ecosystem spec copy (derived).
func (b *builder) specEvidence(app, doc string) (string, []landscape.Evidence) {
	if bun := b.bundleOf(app); bun != nil {
		return ProvenanceDeclared, []landscape.Evidence{{Repository: bun.Repository, Commit: bun.Commit, Path: doc}}
	}
	return ProvenanceDerived, []landscape.Evidence{b.catalogEvidence(doc)}
}

func (b *builder) relateStructure() {
	for _, d := range b.domains {
		ref := b.domainRef(d.ID)
		for _, o := range d.Owners {
			b.relate(RelOwns, o, ref, nil, "", ProvenanceCatalog, nil, nil)
		}
		if d.Parent != nil {
			b.relate(RelContains, *d.Parent, Ref{Type: TypeSubdomain, ID: d.ID, Version: d.Version, Name: d.Name}, nil, "",
				ProvenanceCatalog, nil, nil)
		}
	}
	b.relateSystems()
	for _, svc := range b.services {
		prov := ProvenanceCatalog
		if svc.CatalogURL == "" {
			prov, _ = b.specEvidence(svc.System.ID, "")
		}
		b.relate(RelContains, svc.System, b.serviceRef(svc.ID), nil, "", prov, nil, nil)
		if svc.CatalogURL != "" {
			b.relateOwners(svc.Owners, b.serviceRef(svc.ID))
		}
	}
	for _, m := range b.messages {
		if m.CatalogID != "" {
			b.relateOwners(m.Owners, m.Ref())
		}
	}
}

// relateOwners records that each owner (from the catalog) owns a resource.
func (b *builder) relateOwners(owners []Ref, r Ref) {
	for _, o := range owners {
		b.relate(RelOwns, o, r, nil, "", ProvenanceCatalog, nil, nil)
	}
}

// relateSystems: a domain contains each system (the catalogue says so for a bounded context,
// config/applications.yaml for the others), and its owners own it (declared when its bundle or
// registry entry names them, catalog otherwise).
func (b *builder) relateSystems() {
	appOwners := map[string][]string{}
	for i := range b.l.Applications {
		appOwners[b.l.Applications[i].ID] = b.l.Applications[i].Owners
	}
	for _, s := range b.systems {
		ref := b.systemRef(s.ID)
		prov, ev := ProvenanceCatalog, b.catalogEvidence("catalog.contexts.mjs")
		if s.Kind != landscape.KindBoundedContext {
			prov, ev = ProvenanceDeclared, landscape.Evidence{Repository: "IQVO/iqvo-assets-control", Path: "config/applications.yaml"}
		}
		b.relate(RelContains, s.Domain, ref, nil, "", prov, []landscape.Evidence{ev}, nil)
		for _, o := range s.Owners {
			p := ProvenanceCatalog
			if slices.Contains(appOwners[s.ID], o.ID) {
				p = ProvenanceDeclared
			}
			b.relate(RelOwns, o, ref, nil, "", p, nil, nil)
		}
	}
}

// relateCatalog records the sends and receives the catalog's services declare.
func (b *builder) relateCatalog() {
	entries, _ := b.catalogEntries(landscape.EntryService)
	for _, e := range entries {
		svc := b.serviceRef(str(e.Front["id"]))
		ev := []landscape.Evidence{b.catalogEvidence(e.Path)}
		for _, p := range pointers(e.Front["sends"], "to") {
			b.relatePointer(RelSends, svc, p, ev)
		}
		for _, p := range pointers(e.Front["receives"], "from") {
			b.relatePointer(RelReceives, svc, p, ev)
		}
	}
}

// relatePointer records one catalog sends/receives entry of a service, once per channel it
// names (the channel transports the message); an unknown message is skipped.
func (b *builder) relatePointer(typ string, svc Ref, p pointer, ev []landscape.Evidence) {
	id, ok := b.catalogIDs[p.ID]
	if !ok {
		return
	}
	msg := b.messages[id].Ref()
	channels := p.Channels
	if len(channels) == 0 {
		channels = []string{""}
	}
	for _, c := range channels {
		var ch *Ref
		if c != "" {
			ref := b.channelRef(b.ensureChannel(c).ID)
			ch = &ref
			b.relate(RelTransports, ref, msg, nil, "", ProvenanceCatalog, ev, nil)
			b.messages[id].Channels = addRef(b.messages[id].Channels, ref)
		}
		if typ == RelSends {
			b.relate(RelSends, svc, msg, ch, "", ProvenanceCatalog, ev, nil)
		} else {
			b.relate(RelReceives, msg, svc, ch, "", ProvenanceCatalog, ev, nil)
		}
	}
}
