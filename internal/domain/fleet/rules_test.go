package fleet

import (
	"reflect"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Small hand-made landscapes, one rule each: the shared fixture never meets these cases.

const (
	tMade  = "com.warehouse.wms.p.thing.ThingMade"
	tQuiet = "com.warehouse.wms.p.thing.ThingQuiet"
	tStray = "com.warehouse.wms.q.thing.ThingStray"
)

// producerLandscape: system p publishes no catalogue topic, produces ThingMade on topic.p and
// ThingQuiet on no channel, and serves a REST asset with no document; ThingStray (no producer)
// rides topic.q.
func producerLandscape() landscape.Landscape {
	return landscape.Landscape{
		Domains: []landscape.Domain{{ID: "wms", Name: "WMS"}},
		Applications: []landscape.Application{{ID: "p", Name: "P", Kind: landscape.KindBoundedContext, DomainID: "wms",
			Assets: []landscape.Asset{{ID: "p/openapi", Kind: landscape.AssetOpenAPI,
				Operations: []landscape.Operation{{ID: "listThings", Kind: "http", Method: "GET", Path: "/v1/things"}}}}}},
		EventTypes: []landscape.EventType{
			{Type: tMade, Name: "ThingMade", ProducerID: "p", Channels: []string{"topic.p"}},
			{Type: tQuiet, Name: "ThingQuiet", ProducerID: "p"},
			{Type: tStray, Name: "ThingStray", Channels: []string{"topic.q"}},
		},
	}
}

func channelOwner(m *Model, id string) string {
	for _, c := range m.Channels {
		if c.ID == id && c.Owner != nil {
			return c.Owner.ID
		}
	}
	return ""
}

func TestTheProducerOfAnEventTypeOwnsAChannelNoApplicationPublishes(t *testing.T) {
	l := producerLandscape()
	m := Build(&l, landscape.Inputs{})
	same(t, "owners", []string{channelOwner(&m, "topic.p"), channelOwner(&m, "topic.q")}, []string{"p", ""})
}

func TestAnEventOnNoChannelIsSentWithoutOne(t *testing.T) {
	l := producerLandscape()
	m := Build(&l, landscape.Inputs{})
	sends := map[string][]string{}
	for _, r := range m.Relationships {
		if r.Type != RelSends {
			continue
		}
		ch := "-"
		if r.Channel != nil {
			ch = r.Channel.ID
		}
		sends[r.To.ID] = append(sends[r.To.ID], r.From.ID+" on "+ch)
	}
	same(t, "on its channel only", sends[tMade], []string{"p on topic.p"})
	same(t, "without a channel", sends[tQuiet], []string{"p on -"})
}

func TestAnAssetWithoutADocumentProvesNoReceive(t *testing.T) {
	l := producerLandscape()
	m := Build(&l, landscape.Inputs{})
	ix := NewIndex(&m)
	if _, ok := ix.Message("p-api-listThings"); !ok {
		t.Fatal("the operation is a message of the api service")
	}
	for _, r := range m.Relationships {
		if r.Type == RelReceives && r.From.ID == "p-api-listThings" {
			t.Fatalf("no document proves the receive: %+v", r)
		}
	}
}

func catalogOnlyInputs(entries ...landscape.CatalogEntry) landscape.Inputs {
	return landscape.Inputs{Ecosystem: landscape.Ecosystem{Repository: "IQVO/ecosystem", Entries: entries}}
}

func TestTeamMembersAreSortedAndUsersHaveNone(t *testing.T) {
	l := landscape.Landscape{}
	m := Build(&l, catalogOnlyInputs(
		entry(landscape.EntryUser, "users/zed.mdx", "", "", "", landscape.Doc{"id": "zed"}),
		entry(landscape.EntryUser, "users/amy.mdx", "", "", "", landscape.Doc{"id": "amy"}),
		entry(landscape.EntryTeam, "teams/crew.mdx", "", "", "", landscape.Doc{"id": "crew", "members": []any{"zed", "amy"}}),
	))
	ix := NewIndex(&m)
	crew, _ := ix.Owner("crew")
	same(t, "members", []string{crew.Members[0].ID, crew.Members[1].ID}, []string{"amy", "zed"})
	amy, _ := ix.Owner("amy")
	if amy.Members != nil {
		t.Fatalf("a user has no members: %+v", amy.Members)
	}
}

func parentOf(m *Model, id string) string {
	for _, d := range m.Domains {
		if d.ID == id && d.Parent != nil {
			return d.Parent.ID
		}
	}
	return ""
}

// The owners config/applications.yaml declares own its domain and systems as `declared` (a known
// id is the catalog's user or team, an unknown one a user named by its id), which clears their
// UNOWNED_RESOURCE findings; an entry without owners is still reported, and the catalog keeps the
// owners of a domain it defines.
func TestRegistryOwnersOwnTheDomainAndTheSystem(t *testing.T) {
	in := landscape.Inputs{
		Ecosystem: landscape.Ecosystem{Repository: "IQVO/ecosystem", Commit: "ec0", Entries: []landscape.CatalogEntry{
			entry(landscape.EntryUser, "users/claudioed.mdx", "", "", "", landscape.Doc{"id": "claudioed", "name": "Claudio"}),
			entry(landscape.EntryDomain, "domains/wms/index.mdx", "", "", "", landscape.Doc{"id": "wms", "owners": []any{"claudioed"}}),
		}},
		Registry: landscape.Registry{
			Domains: []landscape.Domain{{ID: "platform", Name: "Platform", Owners: []string{"claudioed", "ghost-team"}},
				{ID: "wms", Name: "duplicate", Owners: []string{"registry-only"}}},
			Applications: []landscape.RegisteredApplication{
				{ID: "ecosystem", Kind: landscape.KindPlatform, DomainID: "platform", Purpose: "catalog", Owners: []string{"claudioed"}},
				{ID: "landing-page", Kind: landscape.KindExperience, DomainID: "platform", Purpose: "site"},
			},
		},
	}
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	m := Build(&l, in)
	ix := NewIndex(&m)
	platform, _ := ix.Domain("platform")
	same(t, "registry domain owners", platform.Owners, []Ref{
		{Type: TypeUser, ID: "claudioed", Name: "Claudio"}, {Type: TypeUser, ID: "ghost-team", Name: "ghost-team"}})
	ecosystem, _ := ix.System("ecosystem")
	same(t, "registry system owners", ecosystem.Owners, []Ref{{Type: TypeUser, ID: "claudioed", Name: "Claudio"}})
	landing, _ := ix.System("landing-page")
	same(t, "no owners declared", landing.Owners, []Ref{})
	wms, _ := ix.Domain("wms")
	same(t, "a catalog domain keeps the catalog's owners", wms.Owners, []Ref{{Type: TypeUser, ID: "claudioed", Name: "Claudio"}})
	var unowned []string
	for _, f := range m.Findings {
		if f.Code == UnownedResource {
			unowned = append(unowned, f.Subject.Key())
		}
	}
	same(t, "unowned", unowned, []string{"system:landing-page"})
	owns := map[string]*Relationship{}
	for i := range m.Relationships {
		if r := &m.Relationships[i]; r.Type == RelOwns {
			owns[r.From.Key()+" > "+r.To.Key()] = r
		}
	}
	for _, key := range []string{"user:claudioed > domain:platform", "user:claudioed > system:ecosystem", "user:ghost-team > domain:platform"} {
		r, ok := owns[key]
		if !ok {
			t.Fatalf("%s is not related: %v", key, owns)
		}
		same(t, key, r.Provenance, []string{ProvenanceDeclared})
	}
	catalog := owns["user:claudioed > domain:wms"]
	same(t, "the catalog's ownership stays the catalog's", catalog.Provenance, []string{ProvenanceCatalog})
}

func TestSubdomainParents(t *testing.T) {
	l := landscape.Landscape{}
	m := Build(&l, catalogOnlyInputs(
		// wms lists itself, a subdomain filed under wes and an unfiled one
		entry(landscape.EntryDomain, "domains/wms/index.mdx", "", "", "", landscape.Doc{"id": "wms", "domains": []any{"wms", "storage", "picking"}}),
		entry(landscape.EntryDomain, "domains/wes/index.mdx", "", "", "", landscape.Doc{"id": "wes"}),
		entry(landscape.EntrySubdomain, "domains/wes/subdomains/storage/index.mdx", "wes", "", "", landscape.Doc{"id": "storage"}),
		entry(landscape.EntrySubdomain, "subdomains/picking/index.mdx", "", "", "", landscape.Doc{"id": "picking"}),
		entry(landscape.EntrySubdomain, "domains/self/subdomains/self/index.mdx", "self", "", "", landscape.Doc{"id": "self"}),
	))
	same(t, "parents", []string{parentOf(&m, "storage"), parentOf(&m, "picking"), parentOf(&m, "self"), parentOf(&m, "wms"),
		parentOf(&m, "wes")}, []string{"wes", "wms", "", "", ""})
	ix := NewIndex(&m)
	wms, _ := ix.Domain("wms")
	wes, _ := ix.Domain("wes")
	same(t, "subdomains", [][]Ref{wms.Subdomains, wes.Subdomains}, [][]Ref{
		{{Type: TypeSubdomain, ID: "picking", Name: "Picking"}}, {{Type: TypeSubdomain, ID: "storage", Name: "Storage"}}})
	if _, ok := ix.Domain(""); ok {
		t.Fatal("an unfiled subdomain names no parent domain")
	}
}

func TestApplyCatalogKeepsTheFirstOfEquallyShortIDs(t *testing.T) {
	b := &builder{systems: map[string]*System{}, owners: map[string]*Owner{}, messages: map[string]*Message{},
		events: map[string][]*Message{}}
	m := b.newMessage(tMade, TypeEvent, "ThingMade", "", "", nil)
	b.applyCatalog(m, TypeEvent, "p-ThingMadeAA", landscape.Doc{}, nil)
	b.applyCatalog(m, TypeEvent, "p-ThingMadeBB", landscape.Doc{}, nil)
	same(t, "equal length", m.CatalogID, "p-ThingMadeAA")
	b.applyCatalog(m, TypeEvent, "p-ThingMade", landscape.Doc{}, nil)
	same(t, "shorter", []string{m.CatalogID, m.CatalogURL}, []string{"p-ThingMade", "/catalog/docs/events/p-ThingMade"})
	b.applyCatalog(m, TypeEvent, "p-ThingMadeAnalytics", landscape.Doc{}, nil)
	same(t, "longer", m.CatalogID, "p-ThingMade")
}

func TestCatalogProducerIsTheLongestSystemPrefix(t *testing.T) {
	b := &builder{systems: map[string]*System{"alpha": {ID: "alpha"}, "alpha-beta": {ID: "alpha-beta"}}}
	got := []string{}
	for _, cid := range []string{"alpha-beta-Made", "alpha-Made", "alpha-beta", "gamma-Made", "alphaMade", "Made", "-alpha-x"} {
		got = append(got, b.catalogProducer(cid))
	}
	same(t, "producers", got, []string{"alpha-beta", "alpha", "alpha", "", "", "", ""})
}

// A versioned type (`...ItemShipped.v2`, the fleet CloudEvents standard's way to publish a
// breaking change) is a message keyed by its full type that matches the catalog's unsuffixed
// page (and its Analytics twin): the catalog's sends and transports merge into the derived
// ones instead of becoming catalog-only drift, and no catalog-only copy of the page remains.
func TestAVersionedTypeIsTheEventOfTheUnsuffixedCatalogPage(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	msg, ok := ix.Message(tShippedV2)
	if !ok {
		t.Fatalf("%s is a message; the fixture's event types = %v", tShippedV2, eventIDs(&m))
	}
	same(t, "keyed by the full type, named after the event", []string{msg.ID, msg.Kind, msg.Name, msg.Entity.ID}, []string{tShippedV2, TypeEvent, "ItemShipped", "alpha.item"})
	same(t, "the unsuffixed page is its catalog page", []string{msg.CatalogID, msg.CatalogURL}, []string{"alpha-ItemShipped", "/catalog/docs/events/alpha-ItemShipped/2.0.0"})
	same(t, "versions: the spec's and the catalog page's", msg.Versions, []string{"1.2.0", "2.0.0"})
	same(t, "the spec's summary wins", msg.Summary, "An item shipped.")
	for _, id := range []string{"alpha-ItemShipped", "alpha-ItemShippedAnalytics", "com.warehouse.wms.alpha.item.ItemShipped"} {
		if _, ok := ix.Message(id); ok {
			t.Fatalf("%q is no message of its own (no catalog-only copy, no unpublished v1 type)", id)
		}
	}
	rel := map[string]*Relationship{}
	for i := range m.Relationships {
		r := &m.Relationships[i]
		if r.To.ID == tShippedV2 && (r.Type == RelSends || r.Type == RelTransports) {
			rel[r.Type+" "+r.From.ID] = r
		}
	}
	for _, key := range []string{"sends alpha", "transports alphaEvents", "transports warehouse.alpha.analytics"} {
		r, ok := rel[key]
		if !ok || !reflect.DeepEqual(r.Provenance, []string{ProvenanceCatalog, ProvenanceDerived}) {
			t.Fatalf("%s: the catalog and the spec must prove ONE fact, got %+v", key, r)
		}
	}
	for _, f := range m.Findings {
		if f.Code == CatalogDrift && strings.Contains(f.Message, "ItemShipped") {
			t.Fatalf("a matched versioned type is no drift: %s", f.Message)
		}
	}
}

func eventIDs(m *Model) []string {
	out := make([]string, 0, len(m.Messages))
	for _, x := range m.Messages {
		out = append(out, x.ID)
	}
	return out
}

// searchModel: q "pick" matches a service by its exact name, a channel by its exact id, a system
// by prefix and an event by containment; another event has no system.
func searchModel() Model {
	return Model{
		Domains: []Domain{{ID: "d", Name: "D"}},
		Systems: []System{{ID: "pick-face", Name: "Pick Face", Domain: Ref{Type: TypeDomain, ID: "d"}},
			{ID: "s", Name: "S", Domain: Ref{Type: TypeDomain, ID: "d"}}},
		Services: []Service{{ID: "svc-1", Name: "Pick", System: Ref{Type: TypeSystem, ID: "s"}}},
		Channels: []Channel{{ID: "pick", Name: "Picks topic"}},
		Messages: []Message{
			{ID: "repick", Kind: TypeEvent, Name: "Repicked", System: Ref{Type: TypeSystem, ID: "s"}},
			{ID: "orphan-repick", Kind: TypeEvent, Name: "Orphan"},
		},
	}
}

func TestSearchRanksExactThenPrefixThenContains(t *testing.T) {
	m := searchModel()
	ix := NewIndex(&m)
	got := []string{}
	for _, h := range ix.Search("Pick") {
		got = append(got, h.Type+":"+h.ID+"@"+h.DomainID+"/"+h.SystemID)
	}
	same(t, "ranked", got, []string{"service:svc-1@d/s", "channel:pick@/", "system:pick-face@d/pick-face",
		"event:orphan-repick@/", "event:repick@d/s"})
}

// catalogued: the catalog pages events and REST operations wherever a contract declares them; a
// bundle's MCP tool and A2A call have no page, so they are out of CATALOG_DRIFT's scope.
func TestCatalogued(t *testing.T) {
	for _, c := range []struct {
		name string
		m    *Message
		want bool
	}{
		{"a spec event with its channel", &Message{Kind: TypeEvent, Channels: []Ref{{ID: "alphaEvents"}}}, true},
		{"a bundle event, no channel", &Message{Kind: TypeEvent}, true},
		{"a REST operation", &Message{Kind: TypeCommand, HTTP: &HTTPOperation{Method: "POST", Path: "/v1/items"}}, true},
		{"an MCP tool", &Message{Kind: TypeQuery, Interface: "alpha-mcp"}, false},
		{"an A2A call", &Message{Kind: TypeCommand, Interface: "alpha-a2a"}, false},
	} {
		if got := catalogued(c.m); got != c.want {
			t.Errorf("%s: catalogued = %t, want %t", c.name, got, c.want)
		}
	}
}

// oneServiceModel builds the fixture plus delta, a one-service catalog context (ADR 0009) whose bundle
// calls alpha's REST API exactly as its page says; mutate edits the inputs first.
func oneServiceModel(mutate func(in *landscape.Inputs)) Model {
	in := oneServiceInputs()
	if mutate != nil {
		mutate(&in)
	}
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	return Build(&l, in)
}

// driftOf are delta's CATALOG_DRIFT messages.
func driftOf(m Model) []string {
	out := []string{}
	for _, f := range m.Findings {
		if f.Code == CatalogDrift && f.Subject.ID == "delta" {
			out = append(out, f.Message)
		}
	}
	return out
}

// The page carries the REST sends of its bundle's calls and both sides of one call meet in a single
// relationship, so nothing is drift.
func TestOneServiceCatalogContext(t *testing.T) {
	m := oneServiceModel(nil)
	var call *Relationship
	received := 0
	for i := range m.Relationships {
		r := &m.Relationships[i]
		switch {
		case r.Type == RelSends && r.From.ID == "delta" && r.To.ID == "alpha-api-createItem":
			call = r
		case r.Type == RelReceives && r.From.ID == "delta-api-listThings":
			received++
		}
	}
	if call == nil {
		t.Fatal("delta's call is sent by its API interface, on both sides")
	}
	same(t, "the page and the bundle prove ONE call", call.Provenance, []string{ProvenanceCatalog, ProvenanceDeclared})
	if call.Business == nil || call.Business.UseCase != "CreateItem" {
		t.Fatalf("the catalog pointer keeps the call's business facets: %+v", call.Business)
	}
	if received != 1 {
		t.Fatalf("delta's own operation is received by one service, got %d relationships", received)
	}
	same(t, "a matching page is no drift", driftOf(m), []string{})
}

// A pointer the bundle no longer backs is catalog-only drift.
func TestOneServiceCatalogPointerWithoutCall(t *testing.T) {
	m := oneServiceModel(func(in *landscape.Inputs) {
		in.Bundles[1].Files[landscape.BundleInteractionsFile] = landscape.Doc{"interactions": []any{}}
	})
	same(t, "catalog-only drift", driftOf(m), []string{
		"the catalog and the contracts of delta disagree: 1 sends/receives only in the catalog (e.g. sends alpha-api-createItem), 0 only in the specs or bundle"})
}

// A call the page does not carry is bundle-only drift.
func TestOneServiceCatalogCallWithoutPointer(t *testing.T) {
	m := oneServiceModel(func(in *landscape.Inputs) {
		for i := range in.Ecosystem.Entries {
			e := &in.Ecosystem.Entries[i]
			if e.Kind == landscape.EntryService && str(e.Front["id"]) == "delta" {
				e.Front["sends"] = nil
			}
		}
	})
	same(t, "bundle-only drift", driftOf(m), []string{
		"the catalog and the contracts of delta disagree: 0 sends/receives only in the catalog, 1 only in the specs or bundle (e.g. sends alpha-api-createItem)"})
}
