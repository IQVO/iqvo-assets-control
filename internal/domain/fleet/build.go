package fleet

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// catalogBase is the path of the ecosystem's EventCatalog site (eventcatalog.config.js `base`);
// a catalogUrl is relative to the ecosystem's origin.
const catalogBase = "/catalog/docs/"

// builder accumulates one Model.
type builder struct {
	l        *landscape.Landscape
	in       landscape.Inputs
	domains  map[string]*Domain
	systems  map[string]*System
	services map[string]*Service
	messages map[string]*Message
	// events lists each system's events (by producer system id), ordered by type.
	events map[string][]*Message
	// catalogIDs maps an EventCatalog message id to the id of its message.
	catalogIDs map[string]string
	channels   map[string]*Channel
	// channelIDs maps a channel's id or address to the channel id.
	channelIDs map[string]string
	entities   map[string]*Entity
	owners     map[string]*Owner
	actors     map[string]*Actor
	rels       map[string]*Relationship
	flows      []Flow
	// flowFacts are, per flow id, what the builder knew of each step a journey proves with.
	flowFacts map[string]map[string]stepFact
	appKinds  map[string]string
	// relMessages maps a landscape relation id to the message it is about ("" when none).
	relMessages map[string]string
	// specs are the specification documents of the systems (ADR 0008).
	specs *specs
}

// Build projects a landscape (its Findings already evaluated) and the inputs it was built from
// into the fleet model.
func Build(l *landscape.Landscape, in landscape.Inputs) Model {
	b := &builder{l: l, in: in, domains: map[string]*Domain{}, systems: map[string]*System{},
		services: map[string]*Service{}, messages: map[string]*Message{}, events: map[string][]*Message{}, catalogIDs: map[string]string{},
		channels: map[string]*Channel{}, channelIDs: map[string]string{}, entities: map[string]*Entity{},
		owners: map[string]*Owner{}, actors: map[string]*Actor{}, rels: map[string]*Relationship{},
		appKinds: map[string]string{}, relMessages: map[string]string{}, flowFacts: map[string]map[string]stepFact{}}
	b.buildOwners()
	b.buildDomains()
	b.buildSystems()
	b.buildServices()
	b.buildMessages()
	b.buildChannels()
	b.buildEntities()
	b.relateStructure()
	b.relateCatalog()
	b.relateLandscape()
	b.buildFlows()
	b.buildSpecifications()
	b.linkMessageSpecs()
	m := b.model()
	m.Specifications, m.Documents = b.specs.refs, b.specs.documents()
	var decisionDocs []SpecificationDocument
	m.Decisions, decisionDocs = b.buildDecisions()
	m.Documents = mergeDocuments(m.Documents, decisionDocs)
	m.Findings = b.findings(&m)
	m.mergeServices()
	b.buildContainers(&m)
	b.buildAgentSurfaces(&m)
	b.buildJourneys(&m)
	m.backfill()
	return m
}

// model flattens the builder into a Model sorted by id.
func (b *builder) model() Model {
	m := Model{Domains: values(b.domains), Systems: values(b.systems), Services: values(b.services),
		Messages: values(b.messages), Channels: values(b.channels), Entities: values(b.entities),
		Owners: values(b.owners), Actors: values(b.actors), Relationships: values(b.rels), Flows: b.flows}
	sortBy(m.Domains, func(x Domain) string { return x.ID })
	sortBy(m.Systems, func(x System) string { return x.ID })
	sortBy(m.Services, func(x Service) string { return x.ID })
	sortBy(m.Messages, func(x Message) string { return x.ID })
	sortBy(m.Channels, func(x Channel) string { return x.ID })
	sortBy(m.Entities, func(x Entity) string { return x.ID })
	sortBy(m.Owners, func(x Owner) string { return x.ID })
	sortBy(m.Actors, func(x Actor) string { return x.ID })
	sortBy(m.Relationships, func(x Relationship) string { return x.ID })
	sortBy(m.Flows, func(x Flow) string { return x.ID })
	if m.Flows == nil {
		m.Flows = []Flow{}
	}
	return m
}

func values[T any](m map[string]*T) []T {
	out := make([]T, 0, len(m))
	for _, v := range m {
		out = append(out, *v)
	}
	return out
}

// stableID hashes parts into a short, stable id.
func stableID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return prefix + hex.EncodeToString(sum[:8])
}

// sortBy orders items by a string key.
func sortBy[T any](items []T, key func(T) string) {
	slices.SortFunc(items, func(a, b T) int { return strings.Compare(key(a), key(b)) })
}

// sortProvenance orders provenances catalog, declared, derived, pinned.
func sortProvenance(p []string) {
	slices.SortFunc(p, func(a, b string) int { return cmp.Compare(provenanceOrder[a], provenanceOrder[b]) })
}

// addRef appends r to refs unless a ref with the same type and id is there.
func addRef(refs []Ref, r Ref) []Ref {
	for _, x := range refs {
		if x.Type == r.Type && x.ID == r.ID {
			return refs
		}
	}
	return append(refs, r)
}

// sortRefs orders refs by type then id.
func sortRefs(refs []Ref) []Ref {
	if refs == nil {
		return []Ref{}
	}
	slices.SortFunc(refs, func(a, b Ref) int { return cmp.Or(strings.Compare(a.Type, b.Type), strings.Compare(a.ID, b.ID)) })
	return refs
}

// addString appends v to set unless present or empty.
func addString(set []string, v string) []string {
	if v == "" || slices.Contains(set, v) {
		return set
	}
	return append(set, v)
}

// titleCase turns a kebab-case id into words.
func titleCase(id string) string {
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func catalogURL(collection, id, version string) string {
	if version == "" {
		return catalogBase + collection + "/" + id
	}
	return catalogBase + collection + "/" + id + "/" + version
}

// mergeDocuments adds the documents of extra the list lacks (by digest), ordered by digest.
func mergeDocuments(docs, extra []SpecificationDocument) []SpecificationDocument {
	have := make(map[string]bool, len(docs))
	for _, d := range docs {
		have[d.SHA256] = true
	}
	for _, d := range extra {
		if !have[d.SHA256] {
			have[d.SHA256] = true
			docs = append(docs, d)
		}
	}
	slices.SortFunc(docs, func(a, c SpecificationDocument) int { return strings.Compare(a.SHA256, c.SHA256) })
	return docs
}
