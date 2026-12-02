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
	// The owners config/applications.yaml declares per domain: a domain the catalog defines too
	// keeps the catalog's owners, so only a registry domain's owners are declared (the way a
	// bundle's or the registry's owners of a system are, relateSystems).
	declared := map[string][]string{}
	for i := range b.l.Domains {
		declared[b.l.Domains[i].ID] = b.l.Domains[i].Owners
	}
	for _, d := range b.domains {
		ref := b.domainRef(d.ID)
		for _, o := range d.Owners {
			p := ProvenanceCatalog
			if slices.Contains(declared[d.ID], o.ID) {
				p = ProvenanceDeclared
			}
			b.relate(RelOwns, o, ref, nil, "", p, nil, nil)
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
	tech := b.catalogTechnology(b.messages[id], len(p.Channels) > 0)
	channels := p.Channels
	if len(channels) == 0 {
		channels = []string{""}
	}
	for _, c := range channels {
		var ch *Ref
		if c != "" {
			ref := b.channelRef(b.ensureChannel(c).ID)
			ch = &ref
			b.relate(RelTransports, ref, msg, nil, landscape.TechEvent, ProvenanceCatalog, ev, nil)
			b.messages[id].Channels = addRef(b.messages[id].Channels, ref)
		}
		if typ == RelSends {
			b.relate(RelSends, b.caller(svc, b.messages[id]), msg, ch, tech, ProvenanceCatalog, ev, nil)
		} else {
			b.relate(RelReceives, msg, b.receiver(svc, b.messages[id]), ch, tech, ProvenanceCatalog, ev, nil)
		}
	}
}

// receiver is the service a catalog receive is about: the service of the message itself when that
// is another service of the same system (a one-service catalog context lists its REST operations
// under its one service, ADR 0009), the catalog service otherwise.
// caller is the service a catalog page's sends pointer to a call names: the system's caller
// service, the one the derivation gives the bundle's calls too, so both sides of one call meet in
// a single relationship (ADR 0009: the page of a one-service catalog context carries its REST
// sends). An event is sent by the service the page names.
func (b *builder) caller(svc Ref, m *Message) Ref {
	if m.Kind != TypeEvent {
		return b.callerService(b.services[svc.ID].System.ID)
	}
	return svc
}

func (b *builder) receiver(svc Ref, m *Message) Ref {
	owner, ok := b.services[m.Service.ID]
	if ok && m.Kind != TypeEvent && owner.ID != svc.ID && owner.System.ID == b.services[svc.ID].System.ID {
		return b.serviceRef(owner.ID)
	}
	return svc
}

// catalogTechnology is how a catalog sends/receives entry communicates, which the catalog itself
// doesn't say: an event, or any message carried by a channel, travels as an event; a command or a
// query travels over the technology of the service that owns it (its api, mcp or a2a side). Empty
// when the owner is unknown or of another kind, so no technology is invented.
func (b *builder) catalogTechnology(m *Message, onChannel bool) string {
	if m.Kind == TypeEvent || onChannel {
		return landscape.TechEvent
	}
	if m.HTTP != nil {
		return landscape.TechREST
	}
	owner, ok := b.services[m.Service.ID]
	if !ok {
		return ""
	}
	return serviceTechnology[owner.Kind]
}

// serviceTechnology is the technology a command or query of a service of each kind travels over.
var serviceTechnology = map[string]string{
	ServiceAPI: landscape.TechREST, ServiceMCP: landscape.TechMCP, ServiceA2A: landscape.TechA2A,
	ServiceEvents: landscape.TechEvent,
}
