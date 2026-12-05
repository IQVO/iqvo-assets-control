package fleet

import (
	"slices"
	"strings"
	"unicode"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// kindOfMethod classifies a REST operation by its HTTP method: GET/HEAD/OPTIONS = query,
// anything else = command.
func kindOfMethod(method string) string {
	switch strings.ToUpper(method) {
	case "GET", "HEAD", "OPTIONS":
		return TypeQuery
	}
	return TypeCommand
}

// kindOfEffect classifies an MCP tool or A2A skill: read = query, anything else = command.
func kindOfEffect(effect string) string {
	if effect == "read" {
		return TypeQuery
	}
	return TypeCommand
}

func (b *builder) newMessage(id, kind, name, version, systemID string, svc *Service) *Message {
	m := &Message{ID: id, Kind: kind, Name: name, Version: version, Versions: []string{}, Channels: []Ref{},
		Producers: []Ref{}, Consumers: []Ref{}, Triggers: []Ref{}, TriggeredBy: []Ref{}, Flows: []Ref{}, Owners: []Ref{}}
	if version != "" {
		m.Versions = []string{version}
	}
	if sys, ok := b.systems[systemID]; ok {
		m.System, m.Domain = b.systemRef(systemID), sys.Domain
	}
	if svc != nil {
		m.Service = b.serviceRef(svc.ID)
		m.Owners = append(m.Owners, svc.Owners...)
	}
	b.messages[id] = m
	if kind == TypeEvent {
		evs := b.events[m.System.ID]
		i, _ := slices.BinarySearchFunc(evs, id, func(x *Message, id string) int { return strings.Compare(x.ID, id) })
		b.events[m.System.ID] = slices.Insert(evs, i, m)
	}
	return m
}

func (b *builder) buildMessages() {
	for i := range b.l.EventTypes {
		e := &b.l.EventTypes[i]
		var svc *Service
		if _, ok := b.systems[e.ProducerID]; ok {
			svc = b.ensureService(e.ProducerID, ServiceEvents)
		}
		m := b.newMessage(e.Type, TypeEvent, e.Name, e.Version, e.ProducerID, svc)
		m.Summary, m.Description, m.Stream, m.NoConsumerReason = e.Summary, e.Description, e.Stream, e.NoConsumerReason
		m.Schema = e.Schema
		m.Spec = &MessageSpec{Kind: SpecAsyncAPI, Source: SourceEcosystem, Path: e.SpecPath, Repository: b.in.Ecosystem.Repository}
	}
	for i := range b.l.Applications {
		a := &b.l.Applications[i]
		for _, as := range a.Assets {
			b.assetMessages(a, as)
		}
	}
	b.catalogMessages()
}

// assetSpecKind is the kind of specification document an asset's operations are defined in.
var assetSpecKind = map[string]string{landscape.AssetOpenAPI: SpecOpenAPI, landscape.AssetMCP: SpecMCPPrimitives,
	landscape.AssetA2A: SpecA2AAgentCard}

// assetMessages turns the operations of an asset into queries and commands: REST operations by
// HTTP method, MCP tools and A2A skills by their declared effect.
func (b *builder) assetMessages(a *landscape.Application, as landscape.Asset) {
	kind, ok := assetServiceKind[as.Kind]
	if !ok || kind == ServiceEvents {
		return
	}
	svc := b.ensureService(a.ID, kind)
	// The document the operations were read from: the bundle's declared document when the
	// application is onboarded, else the ecosystem's spec copy.
	source, repository := SourceEcosystem, b.in.Ecosystem.Repository
	if a.Standard.Level == landscape.LevelBundle {
		source, repository = SourceBundle, a.Repository
	}
	var spec *MessageSpec
	if sk, ok := assetSpecKind[as.Kind]; ok {
		spec = &MessageSpec{Kind: sk, Source: source, Repository: repository}
		if len(as.Documents) > 0 {
			spec.Path = as.Documents[0]
		}
	}
	for _, op := range as.Operations {
		var msgKind string
		switch op.Kind {
		case "http":
			msgKind = kindOfMethod(op.Method)
		case "mcp-tool", "a2a-skill":
			msgKind = kindOfEffect(op.Effect)
		default:
			continue
		}
		id := svc.ID + "-" + op.ID
		if _, dup := b.messages[id]; dup {
			continue
		}
		m := b.newMessage(id, msgKind, op.ID, as.Version, a.ID, svc)
		m.Summary, m.NoEventReason = op.Summary, op.NoEventReason
		m.Spec = spec
		if op.Kind == "http" {
			m.HTTP = &HTTPOperation{Method: op.Method, Path: op.Path, OperationID: op.ID}
		}
	}
}

// catalogCollections names the catalog folder of a message kind.
var catalogCollections = map[string]string{TypeEvent: "events", TypeQuery: "queries", TypeCommand: "commands"}

// catalogMessages matches every catalog message to the message derived from the specs (events by
// their CloudEvents name, REST operations by id) and records what only the catalog knows.
func (b *builder) catalogMessages() {
	for _, kind := range []string{landscape.EntryEvent, landscape.EntryQuery, landscape.EntryCommand} {
		entries, versions := b.catalogEntries(kind)
		for _, e := range entries {
			if pathItemArtifact(e.Front) {
				continue
			}
			cid := str(e.Front["id"])
			m := b.matchCatalog(e, cid)
			if m == nil {
				m = b.catalogOnly(e, cid)
			}
			b.catalogIDs[cid] = m.ID
			b.applyCatalog(m, kind, cid, e.Front, versions[cid])
		}
	}
}

// applyCatalog records on a message what its catalog file says: its id and page (the twin's
// shorter id is the primary), its kind when the catalog files it under another, its summary,
// versions and owners.
func (b *builder) applyCatalog(m *Message, kind, cid string, f landscape.Doc, versions []string) {
	if m.CatalogID == "" || len(cid) < len(m.CatalogID) {
		m.CatalogID = cid
		m.CatalogURL = catalogURL(catalogCollections[kind], cid, str(f["version"]))
	}
	if kind != m.Kind {
		m.CatalogKind = kind
	}
	if m.Summary == "" {
		m.Summary = str(f["summary"])
	}
	if m.Version == "" {
		m.Version = str(f["version"])
	}
	m.Versions = addString(m.Versions, str(f["version"]))
	for _, v := range versions {
		m.Versions = addString(m.Versions, v)
	}
	for _, o := range b.ownerRefs(strs(f["owners"])) {
		m.Owners = addRef(m.Owners, o)
	}
}

// matchCatalog finds the spec-derived message of a catalog message: a REST/MCP/A2A message has
// the catalog's id; an event is the CloudEvents type of the service's system whose name ends
// the catalog id (the longest such name wins). A versioned type (`...ItemShipped.v2`) is the
// event `ItemShipped`, so the catalog's unsuffixed page matches it like any other event.
func (b *builder) matchCatalog(e landscape.CatalogEntry, cid string) *Message {
	if m, ok := b.messages[cid]; ok {
		return m
	}
	if e.Kind != landscape.EntryEvent {
		return nil
	}
	producer := b.catalogProducer(cid)
	if producer == "" {
		return nil
	}
	for _, t := range nameCandidates(e, strings.TrimPrefix(cid, producer+"-")) {
		if m := b.eventEndingIn(producer, t); m != nil {
			return m
		}
	}
	return nil
}

// nameCandidates are the names a catalog event copy may end in: the catalog files the analytics
// copy of a type as its `<Name>Analytics` twin, a consumer's copy of a foreign type as
// `<Name>Inbound` and an integration-stream copy as `<Name>Integration`; a consumer's copy may
// rename it, but then names the type in its front matter `name`
// (`dock-scheduling DockAppointmentBooked (consumed)`).
func nameCandidates(e landscape.CatalogEntry, tail string) []string {
	out := []string{tail, strings.TrimSuffix(tail, "Analytics"), strings.TrimSuffix(tail, "Inbound"),
		strings.TrimSuffix(tail, "Integration")}
	for _, w := range strings.Fields(str(e.Front["name"])) {
		if unicode.IsUpper(rune(w[0])) {
			out = append(out, w)
		}
	}
	return out
}

// eventEndingIn is the producer's event whose name ends t, the longest name first (then the
// smallest type).
func (b *builder) eventEndingIn(producer, t string) *Message {
	var best *Message
	for _, m := range b.events[producer] { // ordered by type: the first of equally long names wins
		if strings.HasSuffix(t, m.Name) && (best == nil || len(m.Name) > len(best.Name)) {
			best = m
		}
	}
	return best
}

// catalogProducer is the system a catalog event id names as its producer: the longest system id
// the id starts with (a consumer's service folder may hold a copy of a foreign event).
func (b *builder) catalogProducer(cid string) string {
	for i := strings.LastIndexByte(cid, '-'); i != -1; i = strings.LastIndexByte(cid[:i], '-') {
		if _, ok := b.systems[cid[:i]]; ok {
			return cid[:i]
		}
	}
	return ""
}

// catalogOnly records a catalog message no spec describes.
func (b *builder) catalogOnly(e landscape.CatalogEntry, cid string) *Message {
	f := e.Front
	svc := b.services[e.ServiceID]
	systemID := ""
	if svc != nil {
		systemID = svc.System.ID
	}
	if p := b.catalogProducer(cid); e.Kind == landscape.EntryEvent && p != "" && p != systemID {
		systemID, svc = p, b.services[serviceID(p, ServiceEvents)] // a consumer's copy of a foreign event
	}
	kind := e.Kind
	op := obj(f["operation"])
	if method := str(op["method"]); method != "" {
		kind = kindOfMethod(method)
		if svc != nil && svc.Kind != ServiceAPI { // a REST operation of a one-service catalog context (ADR 0009)
			svc = b.ensureService(systemID, ServiceAPI)
		}
	}
	name := str(f["name"])
	if name == "" {
		name = cid
	}
	m := b.newMessage(cid, kind, name, str(f["version"]), systemID, svc)
	if op != nil {
		m.HTTP = &HTTPOperation{Method: strings.ToUpper(str(op["method"])), Path: str(op["path"]), OperationID: name}
		// The catalog page was generated from the ecosystem's OpenAPI copy of the service.
		m.Spec = &MessageSpec{Kind: SpecOpenAPI, Source: SourceEcosystem, Repository: b.in.Ecosystem.Repository}
	}
	return m
}

// pathItemKeys are the keys of an OpenAPI path item that are not operations; the catalog's
// OpenAPI generator files one of them (badged `SERVERS`, `PARAMETERS`, ...) as a query.
var pathItemKeys = map[string]bool{"SERVERS": true, "PARAMETERS": true, "SUMMARY": true, "DESCRIPTION": true}

// pathItemArtifact tells a catalog message generated from a path item key that is not an
// operation: it has no `operation` and its sidebar badge names the key.
func pathItemArtifact(f landscape.Doc) bool {
	return obj(f["operation"]) == nil && pathItemKeys[strings.ToUpper(str(obj(f["sidebar"])["badge"]))]
}
