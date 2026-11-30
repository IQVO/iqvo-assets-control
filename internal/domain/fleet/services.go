package fleet

import (
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// exposures of a service kind.
var exposures = map[string]string{ServiceAPI: "kong", ServiceEvents: "kafka", ServiceMCP: "agent-router",
	ServiceA2A: "agent-router", ServiceWeb: "web-gateway", ServiceWorker: "internal"}

// assetServiceKind is the kind of service that serves an asset kind.
var assetServiceKind = map[string]string{landscape.AssetOpenAPI: ServiceAPI, landscape.AssetAsyncAPI: ServiceEvents,
	landscape.AssetMCP: ServiceMCP, landscape.AssetA2A: ServiceA2A}

// serviceID is the id of a system's service of a kind: the catalog's `<ctx>` (events) and
// `<ctx>-api` (api) pair, and `<ctx>-mcp`, `<ctx>-a2a`, `<ctx>-web`, `<ctx>-worker`.
func serviceID(system, kind string) string {
	if kind == ServiceEvents {
		return system
	}
	return system + "-" + kind
}

func (b *builder) serviceRef(id string) Ref {
	s := b.services[id]
	return Ref{Type: TypeService, ID: s.ID, Version: s.Version, Name: s.Name}
}

// ensureService returns a system's service of a kind, creating it when the catalog has none.
func (b *builder) ensureService(systemID, kind string) *Service {
	id := serviceID(systemID, kind)
	if s, ok := b.services[id]; ok {
		return s
	}
	sys := b.systems[systemID]
	name := sys.Name + " " + strings.ToUpper(kind)
	if kind == ServiceEvents {
		name = sys.Name + " (events)"
	}
	s := &Service{ID: id, Name: name, Kind: kind, System: b.systemRef(systemID), Domain: sys.Domain,
		Exposure: exposures[kind], Specifications: []Specification{}, Owners: append([]Ref{}, sys.Owners...),
		Sends: []MessagePointer{}, Receives: []MessagePointer{}, Badges: []string{}}
	b.services[id] = s
	return s
}

// catalogSystem is the system a catalog service belongs to: `<ctx>-api` and `<ctx>` both
// belong to system `<ctx>`.
func (b *builder) catalogSystem(e landscape.CatalogEntry, id string) string {
	if sys := strings.TrimSuffix(id, "-api"); sys != id {
		if _, ok := b.systems[sys]; ok {
			return sys
		}
	}
	if _, ok := b.systems[id]; !ok {
		s := b.externalSystem(id, e.DomainID)
		s.Scope = ScopeInternal // catalogued by the fleet's own catalog
	}
	return id
}

func (b *builder) catalogServiceKind(id, systemID string, f landscape.Doc) string {
	if strings.HasSuffix(id, "-api") {
		return ServiceAPI
	}
	if b.appKinds[systemID] == landscape.KindExperience {
		return ServiceWeb
	}
	if b.appKinds[systemID] == landscape.KindAgent && len(list(f["receives"])) > 0 {
		return ServiceAPI
	}
	if b.appKinds[systemID] == landscape.KindAgent {
		return ServiceWorker
	}
	return ServiceEvents
}

func (b *builder) buildServices() {
	entries, versions := b.catalogEntries(landscape.EntryService)
	for _, e := range entries {
		b.catalogService(e, versions[str(e.Front["id"])])
	}
	for i := range b.l.Applications {
		a := &b.l.Applications[i]
		for _, as := range a.Assets {
			kind, ok := assetServiceKind[as.Kind]
			if !ok {
				continue
			}
			s := b.ensureService(a.ID, kind)
			for _, doc := range as.Documents {
				s.Specifications = append(s.Specifications, Specification{Type: as.Kind, Path: doc, Version: as.Version})
			}
			if s.Version == "" {
				s.Version = as.Version
			}
		}
	}
	b.inheritOwners()
}

// inheritOwners gives every service still without an owner its system's owners: a service created
// before its system's owners were known (a spec's REST interface, a page without an owners list) is
// owned by who owns the system, as a service created from a system with owners already is.
func (b *builder) inheritOwners() {
	for _, s := range b.services {
		if len(s.Owners) == 0 {
			s.Owners = append([]Ref{}, b.systems[s.System.ID].Owners...)
		}
	}
}

// catalogService records one service of the catalog in its system; its owners own the system too.
func (b *builder) catalogService(e landscape.CatalogEntry, versions []string) {
	f := e.Front
	id := str(f["id"])
	sys := b.catalogSystem(e, id)
	kind := b.catalogServiceKind(id, sys, f)
	s := &Service{ID: id, Name: str(f["name"]), Version: str(f["version"]), Kind: kind, System: b.systemRef(sys),
		Domain: b.systems[sys].Domain, Summary: str(f["summary"]), Exposure: exposures[kind],
		Specifications: []Specification{}, Owners: b.ownerRefs(strs(f["owners"])), Sends: []MessagePointer{},
		Receives: []MessagePointer{}, Badges: []string{}, CatalogURL: catalogURL("services", id, str(f["version"]))}
	if s.Name == "" {
		s.Name = titleCase(id)
	}
	if len(versions) > 0 {
		s.Versions = addString(versions, s.Version)
	}
	dir := e.Path[:strings.LastIndex(e.Path, "/")+1]
	b.services[id] = s
	for _, spec := range list(f["specifications"]) {
		sp := obj(spec)
		owner := s
		if typ := str(sp["type"]); typ == landscape.AssetOpenAPI && kind != ServiceAPI && kind != ServiceWeb {
			owner = b.ensureService(sys, ServiceAPI) // one catalog service carrying both contracts (ADR 0009)
		}
		owner.Specifications = append(owner.Specifications, Specification{Type: str(sp["type"]), Path: dir + str(sp["path"])})
	}
	for _, badge := range list(f["badges"]) {
		s.Badges = addString(s.Badges, str(obj(badge)["content"]))
	}
	owners := b.systems[sys].Owners
	for _, o := range s.Owners {
		owners = addRef(owners, o)
	}
	b.systems[sys].Owners = owners
}
