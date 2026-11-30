package fleet

import (
	"cmp"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// interfaceOrder orders the interfaces of a service: events (the context's catalog id) first.
var interfaceOrder = map[string]int{InterfaceEvents: 0, InterfaceREST: 1, InterfaceMCP: 2, InterfaceA2A: 3, InterfaceWeb: 4,
	InterfaceWorker: 5}

// merger folds the per-interface services the builder made into one service per system (ADR 0009).
type merger struct {
	m *Model
	// alias maps the id of every service the builder made to the ref of its merged service.
	alias map[string]Ref
}

// mergeServices replaces the services of every system by one service whose id is the system id
// and whose interfaces are the services it replaces, then points every reference at it.
func (m *Model) mergeServices() {
	mg := merger{m: m, alias: map[string]Ref{}}
	provenance := map[string][]string{}
	for _, r := range m.Relationships {
		if r.Type == RelContains && r.From.Type == TypeSystem && r.To.Type == TypeService {
			provenance[r.To.ID] = r.Provenance
		}
	}
	groups := map[string][]*Service{}
	for i := range m.Services {
		s := &m.Services[i]
		groups[s.System.ID] = append(groups[s.System.ID], s)
	}
	merged := make([]Service, 0, len(groups))
	for i := range m.Systems {
		if g := groups[m.Systems[i].ID]; len(g) > 0 {
			merged = append(merged, mg.merge(&m.Systems[i], g, provenance))
		}
	}
	sortBy(merged, func(x Service) string { return x.ID })
	m.Services = merged
	mg.relationships()
	mg.references()
}

// merge builds the service of one system from its per-interface services.
func (mg *merger) merge(sys *System, group []*Service, provenance map[string][]string) Service {
	slices.SortFunc(group, func(a, b *Service) int {
		return cmp.Or(cmp.Compare(interfaceOrder[interfaceKinds[a.Kind]], interfaceOrder[interfaceKinds[b.Kind]]),
			strings.Compare(a.ID, b.ID))
	})
	primary := group[0]
	s := Service{ID: sys.ID, Name: sys.Name, Version: primary.Version, Versions: primary.Versions, Kind: primary.Kind,
		System: primary.System, Domain: primary.Domain, Summary: primary.Summary, Specifications: []Specification{},
		Owners: []Ref{}, Sends: []MessagePointer{}, Receives: []MessagePointer{}, Badges: []string{},
		CatalogURL: primary.CatalogURL, Interfaces: []Interface{}, Containers: []Container{}}
	if sys.Kind == landscape.KindBoundedContext {
		s.Kind = ServiceContext
	}
	for _, x := range group {
		s.Specifications = append(s.Specifications, x.Specifications...)
		s.Owners = mergeRefs(s.Owners, x.Owners)
		for _, b := range x.Badges {
			s.Badges = addString(s.Badges, b)
		}
		s.Version, s.Summary, s.CatalogURL = cmp.Or(s.Version, x.Version), cmp.Or(s.Summary, x.Summary), cmp.Or(s.CatalogURL, x.CatalogURL)
		p := provenance[x.ID]
		if p == nil {
			p = []string{}
		}
		s.Interfaces = append(s.Interfaces, Interface{ID: x.ID, Kind: interfaceKinds[x.Kind], Name: x.Name, Version: x.Version,
			Exposure: x.Exposure, Specifications: x.Specifications, CatalogURL: x.CatalogURL, ServedBy: []string{}, Provenance: p})
	}
	s.Summary = cmp.Or(s.Summary, sys.Summary)
	ref := Ref{Type: TypeService, ID: s.ID, Version: s.Version, Name: s.Name}
	for _, x := range group {
		mg.alias[x.ID] = ref
	}
	return s
}

// via is the interface a relationship passes at its service end: the interface that sends an
// event or receives a message; a caller's outbound call passes none.
func via(r *Relationship, old string) string {
	if r.Type == RelReceives || r.Type == RelSends && r.To.Type == TypeEvent {
		return old
	}
	return ""
}

// relationships points every relationship at the merged services; the relationships that become
// the same fact (a system containing, an owner owning, two of its services) become one.
func (mg *merger) relationships() {
	byKey := map[string]int{}
	out := make([]Relationship, 0, len(mg.m.Relationships))
	for _, r := range mg.m.Relationships {
		old := ""
		if r.From.Type == TypeService {
			old, r.From = r.From.ID, mg.service(r.From)
		}
		if r.To.Type == TypeService {
			old, r.To = r.To.ID, mg.service(r.To)
		}
		r.Via = via(&r, old)
		key := r.Type + "|" + r.From.Key() + "|" + r.To.Key()
		if r.Type == RelDependsOn {
			key += "|" + r.Technology
		}
		if svc, ok := mg.alias[old]; ok && r.Via != "" && r.Via != svc.ID {
			key += "|" + r.Via
		}
		if at, ok := byKey[key]; ok {
			mergeInto(&out[at], &r)
			continue
		}
		r.ID = stableID("rsh-", key)
		byKey[key] = len(out)
		out = append(out, r)
	}
	sortBy(out, func(x Relationship) string { return x.ID })
	mg.m.Relationships = out
}

// mergeInto adds the provenance and evidence of r to the relationship of the same fact.
func mergeInto(dst, r *Relationship) {
	for _, p := range r.Provenance {
		if !slices.Contains(dst.Provenance, p) {
			dst.Provenance = append(dst.Provenance, p)
		}
	}
	sortProvenance(dst.Provenance)
	for _, e := range r.Evidence {
		if !slices.Contains(dst.Evidence, e) {
			dst.Evidence = append(dst.Evidence, e)
		}
	}
}

// service is the merged service of a per-interface service ref (the ref itself when none).
func (mg *merger) service(r Ref) Ref {
	if s, ok := mg.alias[r.ID]; ok {
		return s
	}
	return r
}

// references points the messages, flows, findings and specification documents at the merged
// services; a message remembers the interface that carries it.
func (mg *merger) references() {
	m := mg.m
	for i := range m.Messages {
		x := &m.Messages[i]
		if x.Service.ID != "" {
			x.Interface, x.Service = x.Service.ID, mg.service(x.Service)
		}
	}
	for i := range m.Flows {
		mg.flow(&m.Flows[i])
	}
	for i := range m.Findings {
		f := &m.Findings[i]
		if f.Subject.Type == TypeService {
			*f = newFinding(f.Code, f.Severity, mg.service(f.Subject), f.System, f.Message, f.Evidence)
		}
	}
	m.Findings = sortFindings(dedupe(m.Findings))
	for i := range m.Specifications {
		sp := &m.Specifications[i]
		if s, ok := mg.alias[sp.Service]; ok {
			sp.Interface, sp.Service = sp.Service, s.ID
		}
	}
}

// flow points the steps and resources of a flow at the merged services.
func (mg *merger) flow(f *Flow) {
	for j := range f.Steps {
		if r := f.Steps[j].Resource; r != nil && r.Type == TypeService {
			ref := mg.service(*r)
			f.Steps[j].Resource = &ref
		}
	}
	for j, r := range f.Resources {
		if r.Type == TypeService {
			f.Resources[j] = mg.service(r)
		}
	}
	f.Resources = dedupeRefs(f.Resources)
}

// EnsureServiceLists gives the services of a model stored before ADR 0009 their empty interface and
// container lists, so every read answers lists, never null.
func (m *Model) EnsureServiceLists() {
	for i := range m.Services {
		s := &m.Services[i]
		if s.Interfaces == nil {
			s.Interfaces = []Interface{}
		}
		if s.Containers == nil {
			s.Containers = []Container{}
		}
	}
}

// dedupeRefs drops the repeated refs of a list, keeping the first.
func dedupeRefs(refs []Ref) []Ref {
	out := make([]Ref, 0, len(refs))
	for _, r := range refs {
		out = addRef(out, r)
	}
	return out
}
