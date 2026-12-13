package landscape

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestBuildDomains(t *testing.T) {
	l := fixture()
	var ids []string
	for _, d := range l.Domains {
		ids = append(ids, d.ID)
	}
	if want := []string{"operator-experience", "retail-network", "wes", "wms"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("domains = %v, want %v", ids, want)
	}
	wms, _ := l.Domain("wms")
	if wms.TypeOrg != "warehouse" || wms.Name != "WMS" || wms.Summary != "wms summary" {
		t.Fatalf("catalog domain without typeOrg defaults to warehouse and is not overridden by the registry: %+v", wms)
	}
	rn, _ := l.Domain("retail-network")
	if rn.TypeOrg != "retailnetwork" {
		t.Fatalf("explicit typeOrg kept: %+v", rn)
	}
	ox, _ := l.Domain("operator-experience")
	if ox.TypeOrg != "" || ox.Name != "Operator Experience" {
		t.Fatalf("registry domain: %+v", ox)
	}
	if _, ok := l.Domain("nope"); ok {
		t.Fatal("unknown domain found")
	}
}

func TestBuildApplications(t *testing.T) {
	l := fixture()
	var ids []string
	for _, a := range l.Applications {
		ids = append(ids, a.ID)
	}
	if want := []string{"alpha", "beta", "console", "gamma", "wes-work-planning"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("applications = %v, want %v", ids, want)
	}
	alpha, _ := l.Application("alpha")
	want := Application{ID: "alpha", Name: "Alpha", Kind: KindBoundedContext, DomainID: "wms", Classification: "Core", Tier: "WMS",
		Purpose: "Holds items.", Repository: "https://github.com/IQVO/alpha",
		Publishes: []string{"warehouse.alpha.events", "warehouse.alpha.analytics"}, Standard: Standard{Level: LevelCatalog}}
	alpha.Assets = nil
	if !reflect.DeepEqual(alpha, want) {
		t.Fatalf("alpha = %+v\nwant  %+v (the registry never overrides a catalog context)", alpha, want)
	}
	console, _ := l.Application("console")
	if console.Kind != KindExperience || console.DomainID != "operator-experience" || console.Name != "Console" ||
		console.Repository != "https://github.com/IQVO/console" || console.Purpose != "UI" || console.Standard.Level != LevelCatalog {
		t.Fatalf("console = %+v", console)
	}
	if wwp, _ := l.Application("wes-work-planning"); wwp.Name != "Wes Work Planning" {
		t.Fatalf("title case name: %q", wwp.Name)
	}
	if _, ok := l.Application("nope"); ok {
		t.Fatal("unknown application found")
	}
}

func TestRegistryRepositoryAndName(t *testing.T) {
	in := fixtureInputs()
	in.Registry.Applications = []RegisteredApplication{{ID: "ops", Name: "Ops Agent", Kind: KindAgent, DomainID: "ox",
		Repository: "https://example.com/ops", Tags: []string{"t"}}}
	l := Build(in)
	ops, ok := l.Application("ops")
	if !ok || ops.Name != "Ops Agent" || ops.Repository != "https://example.com/ops" || !reflect.DeepEqual(ops.Tags, []string{"t"}) {
		t.Fatalf("ops = %+v", ops)
	}
	if d, ok := l.Domain("ox"); !ok || d.Name != "Ox" {
		t.Fatalf("a domain only an application names gets a placeholder: %+v %v", d, ok)
	}
}

// The owners a registry entry declares are the application's and the domain's owners, the way a
// bundle's are; the catalog keeps the owners of what it defines, and a bundle overrides the registry.
func TestRegistryOwners(t *testing.T) {
	in := fixtureInputs()
	in.Registry.Domains = []Domain{{ID: "ox", Name: "Operator Experience", Owners: []string{"claudioed", "platform"}},
		{ID: "wms", Name: "duplicate", Owners: []string{"someone-else"}}}
	in.Registry.Applications = []RegisteredApplication{{ID: "ops", Kind: KindAgent, DomainID: "ox", Purpose: "answers",
		Owners: []string{"claudioed"}}, {ID: "site", Kind: KindExperience, DomainID: "ox", Owners: []string{}}}
	l := Build(in)
	ops, _ := l.Application("ops")
	same(t, "application owners", ops.Owners, []string{"claudioed"})
	site, _ := l.Application("site")
	if site.Owners != nil {
		t.Fatalf("an empty owner list is no owner list: %#v", site.Owners)
	}
	ox, _ := l.Domain("ox")
	same(t, "registry domain owners", ox.Owners, []string{"claudioed", "platform"})
	wms, _ := l.Domain("wms")
	if wms.Owners != nil || wms.Name != "WMS" {
		t.Fatalf("a domain the catalog defines keeps the catalog's entry, owners included: %+v", wms)
	}
	in = fixtureInputs()
	in.Registry.Applications = append(in.Registry.Applications, RegisteredApplication{ID: "ops", Kind: KindAgent,
		DomainID: "retail-network", Owners: []string{"registry-owner"}})
	l = Build(in) // ops has no bundle: the registry's owners stand
	ops, _ = l.Application("ops")
	same(t, "no bundle", ops.Owners, []string{"registry-owner"})
	bun := Bundle{Application: "ops", Version: "1.0.0", Repository: "IQVO/ops", Path: "system/1.0.0", Files: map[string]Doc{
		BundleApplicationFile: {"application": Doc{"id": "ops", "name": "Ops", "owners": []any{"claudioed"}}}}}
	in.Bundles = []Bundle{bun}
	l = Build(in) // the bundle names its owners: they override the registry's (P-4)
	ops, _ = l.Application("ops")
	same(t, "bundle overrides", ops.Owners, []string{"claudioed"})
	bun.Files[BundleApplicationFile] = Doc{"application": Doc{"id": "ops", "name": "Ops"}}
	l = Build(in) // a bundle without owners keeps the registry's
	ops, _ = l.Application("ops")
	same(t, "bundle without owners", ops.Owners, []string{"registry-owner"})
}

func TestBundleOverridesCatalog(t *testing.T) {
	l := fixture()
	beta, _ := l.Application("beta")
	same(t, "bundle facts", []any{beta.Name, beta.Description, beta.Classification, beta.Tier, beta.Purpose, beta.DomainID,
		beta.Owners, beta.Tags, beta.Publishes, beta.Standard},
		[]any{"Beta Service", "Beta does work.", "Core", "WES, core", "Runs tasks.", "wes", []string{"claudioed"},
			[]string{"task", "wave"}, []string{"warehouse.beta.events", "warehouse.beta.analytics"}, Standard{Level: LevelBundle, BundleVersion: "1.4.0"}})
	var ids []string
	for _, a := range beta.Assets {
		ids = append(ids, a.ID)
	}
	if want := []string{"beta/asyncapi", "beta/mcp", "beta/a2a", "beta/openapi"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("bundle assets replace the catalog ones: %v", ids)
	}
	async := beta.Assets[0]
	same(t, "asyncapi asset", []any{async.Version, async.SpecVersion, async.Exposure, async.Documents, len(async.Operations)},
		[]any{"0.9.0", "2.6.0", "kafka", []string{"system/1.4.0/asyncapi/asyncapi.yaml"}, 3})
	mcp := beta.Assets[1]
	if !reflect.DeepEqual(mcp.Documents, []string{"system/1.4.0/mcp/primitives.json", "system/1.4.0/mcp/server-card.json"}) {
		t.Fatalf("mcp documents = %v", mcp.Documents)
	}
	wantOps := []Operation{
		{ID: "get_task", Kind: "mcp-tool", Summary: "Get a task", Effect: "read", Authority: "L1"},
		{ID: "close_task", Kind: "mcp-tool", Summary: "Close a task.", Effect: "write"},
		{ID: "beta://tasks", Kind: "mcp-resource", Effect: "read"},
		{ID: "beta://tasks/{id}", Kind: "mcp-resource", Effect: "read"},
		{ID: "triage", Kind: "mcp-prompt"},
	}
	if !reflect.DeepEqual(mcp.Operations, wantOps) {
		t.Fatalf("mcp operations = %+v", mcp.Operations)
	}
	same(t, "a2a operations", beta.Assets[2].Operations, []Operation{{ID: "plan", Kind: "a2a-skill", Summary: "Plan work", Effect: "read", Authority: "L2"}})
	same(t, "an asset whose document is absent has no operations", beta.Assets[3].Operations, []Operation(nil))
}

// A bundle's `subdomain` block is bootstrapped from the catalog, so a bundle naming another domain is
// stale, not deciding: the domain stays the catalog's (a context) or the registry's (any other
// application). Only an application neither source knows takes the domain its bundle names.
func TestABundleNeverMovesAnApplicationToAnotherDomain(t *testing.T) {
	staleApplication := Doc{"application": Doc{"kind": "bounded-context"},
		"subdomain": Doc{"id": "wms", "name": "WMS"}, "boundedContext": Doc{"tier": "WMS, core"}}
	in := fixtureInputs()
	in.Bundles[0].Files[BundleApplicationFile] = staleApplication // the fixture's beta bundle, gone stale
	l := Build(in)
	beta, _ := l.Application("beta") // a catalog context of `wes`
	same(t, "the catalog's domain stands; the tier is still the bundle's (P-4)", []any{beta.DomainID, beta.Tier}, []any{"wes", "WMS, core"})

	stale := betaBundle()
	stale.Files[BundleApplicationFile] = staleApplication
	in = fixtureInputs()
	in.Registry.Applications = append(in.Registry.Applications, RegisteredApplication{ID: "ops", Kind: KindAgent, DomainID: "operator-experience"})
	stale.Application = "ops"
	in.Bundles = append(in.Bundles, stale)
	l = Build(in)
	ops, _ := l.Application("ops")
	same(t, "the registry's domain stands", ops.DomainID, "operator-experience")

	in = fixtureInputs()
	stale.Application = "delta" // neither the catalog nor the registry knows it
	in.Bundles = append(in.Bundles, stale)
	l = Build(in)
	delta, _ := l.Application("delta")
	same(t, "a bundle-only application takes the domain its bundle names", delta.DomainID, "wms")
}

func TestBundleOnlyApplication(t *testing.T) {
	in := fixtureInputs()
	b := betaBundle()
	b.Application = "delta"
	b.Files = map[string]Doc{BundleApplicationFile: {"application": Doc{"kind": "agent"}}}
	in.Bundles = append(in.Bundles, b)
	l := Build(in)
	d, ok := l.Application("delta")
	if !ok || d.Kind != KindAgent || d.Name != "Delta" || d.Repository != "https://github.com/IQVO/delta" || d.Standard.Level != LevelBundle {
		t.Fatalf("a repository with only a bundle becomes an application: %+v", d)
	}
}

func TestPickBundles(t *testing.T) {
	gh := Bundle{Application: "a", Version: "1.2.0", Commit: "gh"}
	pushedSame := Bundle{Application: "a", Version: "1.2.0", Pushed: true, Commit: "p"}
	pushedHigher := Bundle{Application: "a", Version: "1.10.0", Pushed: true, Commit: "p2"}
	older := Bundle{Application: "a", Version: "1.1.9", Commit: "old"}
	cases := []struct {
		name string
		in   []Bundle
		want string
	}{
		{"github wins a tie (pushed first)", []Bundle{pushedSame, gh}, "gh"},
		{"github wins a tie (github first)", []Bundle{gh, pushedSame}, "gh"},
		{"a higher pushed version wins", []Bundle{gh, pushedHigher}, "p2"},
		{"an older version loses", []Bundle{gh, older}, "gh"},
		{"an older version first loses", []Bundle{older, gh}, "gh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickBundles(tc.in)["a"].Commit; got != tc.want {
				t.Fatalf("picked %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSpecAssets(t *testing.T) {
	l := fixture()
	alpha, _ := l.Application("alpha")
	if len(alpha.Assets) != 2 {
		t.Fatalf("alpha assets = %+v", alpha.Assets)
	}
	async, open := alpha.Assets[0], alpha.Assets[1]
	same(t, "asyncapi asset", []any{async.ID, async.Kind, async.Version, async.SpecVersion, async.Exposure, async.Documents},
		[]any{"alpha/asyncapi", AssetAsyncAPI, "1.2.0", "2.6.0", "kafka", []string{"specs/alpha/asyncapi.yaml"}})
	wantAsync := []Operation{
		{ID: "subscribe warehouse.alpha.analytics", Kind: "event-send", Channel: "warehouse.alpha.analytics", Effect: "write",
			EventTypes: []string{tCounted, tCreated}},
		{ID: "publishAlphaEvents", Kind: "event-send", Summary: "alpha facts", Channel: "warehouse.alpha.events", Effect: "write",
			EventTypes: []string{tDone, tArchived, tCreated, tDeleted, tLost}},
	}
	if !reflect.DeepEqual(async.Operations, wantAsync) {
		t.Fatalf("asyncapi operations = %+v\nwant %+v", async.Operations, wantAsync)
	}
	wantOpen := []Operation{
		{ID: "listItems", Kind: "http", Summary: "List items", Method: "GET", Path: "/v1/items", Effect: "read"},
		{ID: "createItem", Kind: "http", Method: "POST", Path: "/v1/items", Effect: "write"},
		{ID: "DELETE /v1/items/{id}", Kind: "http", Method: "DELETE", Path: "/v1/items/{id}", Effect: "write"},
	}
	same(t, "openapi asset", []any{open.ID, open.Kind, open.Version, open.SpecVersion, open.Exposure, open.Operations},
		[]any{"alpha/openapi", AssetOpenAPI, "0.3.0", "3.0.3", "kong", wantOpen})
	gamma, _ := l.Application("gamma")
	wantGamma := []Operation{
		{ID: "receiveItem", Kind: "event-receive", Channel: "warehouse.alpha.events", EventTypes: []string{tCreated}},
		{ID: "sendOffer", Kind: "event-send", Summary: "offers", Channel: "retailnetwork.gamma.events", Effect: "write", EventTypes: []string{tOffer}},
	}
	same(t, "asyncapi 3 operations", []any{gamma.Assets[0].Operations, gamma.Assets[0].SpecVersion}, []any{wantGamma, "3.0.0"})
	if console, _ := l.Application("console"); console.Assets != nil {
		t.Fatalf("an application without specs has no assets: %+v", console.Assets)
	}
}

func TestOpenAPIHeadAndOptionsAreReads(t *testing.T) {
	ops := openAPIOperations(Doc{"paths": Doc{"/x": Doc{"head": Doc{"operationId": "h"}, "options": Doc{"operationId": "o"},
		"put": Doc{"operationId": "p"}, "patch": Doc{"operationId": "pa"}}}})
	got := map[string]string{}
	for _, op := range ops {
		got[op.ID] = op.Effect + " " + op.Method
	}
	want := map[string]string{"h": "read HEAD", "o": "read OPTIONS", "p": "write PUT", "pa": "write PATCH"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("effects = %v", got)
	}
	if ops[0].ID != "p" || ops[1].ID != "pa" || ops[2].ID != "h" || ops[3].ID != "o" {
		t.Fatalf("method order put, patch, head, options: %+v", ops)
	}
}

func TestOpenAPINoEventReason(t *testing.T) {
	ops := openAPIOperations(Doc{"paths": Doc{
		"/a": Doc{"post": Doc{"operationId": "declared", "x-no-event-reason": "  local state only "}},
		"/b": Doc{"post": Doc{"operationId": "retired", "x-retired": true}},
		"/c": Doc{"post": Doc{"operationId": "frozen", "deprecated": true}},
		"/d": Doc{"post": Doc{"operationId": "plain"}},
	}})
	got := map[string]string{}
	for _, op := range ops {
		got[op.ID] = op.NoEventReason
	}
	if got["declared"] != "local state only" || got["plain"] != "" ||
		!strings.HasPrefix(got["retired"], "Retired") || !strings.HasPrefix(got["frozen"], "Deprecated") {
		t.Fatalf("reasons = %v", got)
	}
}

func TestAsyncAPI3OperationWithoutMessagesReadsTheChannel(t *testing.T) {
	doc := Doc{"asyncapi": "3.0.0", "channels": Doc{"c": Doc{"messages": Doc{"m": typeConst(tOffer)}}},
		"operations": Doc{"op": Doc{"action": "receive", "channel": Doc{"$ref": "#/channels/c"}}}}
	ops := asyncAPIOperations(doc, nil)
	if len(ops) != 1 || ops[0].Channel != "c" || !reflect.DeepEqual(ops[0].EventTypes, []string{tOffer}) || ops[0].Kind != "event-receive" {
		t.Fatalf("ops = %+v", ops)
	}
}

func TestFirstSentence(t *testing.T) {
	long := strings.Repeat("x", 250)
	cases := map[string]Doc{
		"Title":         {"title": "Title", "description": "ignored. yes"},
		"One. ":         nil,
		"Only sentence": {"description": "  Only sentence  "},
		"A b.":          {"description": "A b. C d."},
		long[:200]:      {"description": long},
	}
	delete(cases, "One. ")
	for want, d := range cases {
		if got := firstSentence(d); got != want {
			t.Fatalf("firstSentence(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestEventTypes(t *testing.T) {
	l := fixture()
	var types []string
	for _, e := range l.EventTypes {
		types = append(types, e.Type)
	}
	want := []string{tOffer, tDone, tWave, tArchived, tCounted, tCreated, tDeleted, tLost}
	if !reflect.DeepEqual(types, want) {
		t.Fatalf("event types = %v\nwant %v (a foreign type on an owned channel and a dangling one are not produced)", types, want)
	}
	created, _ := l.EventType(tCreated)
	wantCreated := EventType{Type: tCreated, Name: "ItemCreated", Entity: "item", DomainID: "wms", ProducerID: "alpha",
		Channel: "warehouse.alpha.events", Channels: []string{"warehouse.alpha.analytics", "warehouse.alpha.events"},
		Stream: StreamEvents, ConsumerIDs: []string{"beta", "gamma"}, NoConsumerReason: "analytics channel", Summary: "An item was created.",
		Version: "1.2.0", Description: "Raised on create.",
		Schema:   Doc{"type": "object", "properties": Doc{"type": Doc{"type": "string", "const": tCreated}}},
		SpecPath: "specs/alpha/asyncapi.yaml"}
	if !reflect.DeepEqual(created, wantCreated) {
		t.Fatalf("ItemCreated = %+v\nwant       %+v", created, wantCreated)
	}
	reasons := map[string]string{}
	streams := map[string]string{}
	for _, e := range l.EventTypes {
		reasons[e.Type], streams[e.Type] = e.NoConsumerReason, e.Stream
	}
	if reasons[tDeleted] != "audit only" || reasons[tArchived] != "allowlisted" || reasons[tLost] != "" || reasons[tCounted] != "analytics channel" {
		t.Fatalf("reason priority message > channel > allowlist: %v", reasons)
	}
	if streams[tCounted] != StreamAnalytics || streams[tLost] != StreamEvents {
		t.Fatalf("streams = %v", streams)
	}
	wave, _ := l.EventType(tWave)
	if wave.ProducerID != "wes-work-planning" || !reflect.DeepEqual(wave.ConsumerIDs, []string{"beta"}) || wave.DomainID != "wes" {
		t.Fatalf("the work-planning segment maps to wes-work-planning: %+v", wave)
	}
	if _, ok := l.EventType(tMissing); ok {
		t.Fatal("a type nobody produces is no event type")
	}
}

func TestMessageTitleIsTheFallbackSummary(t *testing.T) {
	in := fixtureInputs()
	in.Ecosystem.AsyncAPI = map[string]SpecFile{"alpha": {Path: "a", Doc: Doc{"channels": Doc{"warehouse.alpha.events": Doc{
		"publish": Doc{"message": Doc{"title": "Created title", "payload": Doc{"type": Doc{"const": tCreated}}}}}}}}}
	l := Build(in)
	if e, _ := l.EventType(tCreated); e.Summary != "Created title" {
		t.Fatalf("summary = %q", e.Summary)
	}
}

// A breaking version is a new type (`...ItemShipped.v2`, the fleet CloudEvents standard): it is
// derived as its own event, keyed by its full type, and a consumer's declaration of it resolves
// to a subscription of that type. The unsuffixed v1 type is not published and is no event.
func TestVersionedTypeIsItsOwnEvent(t *testing.T) {
	in := fixtureInputs()
	in.Ecosystem.AsyncAPI["alpha"] = SpecFile{Path: "specs/alpha/asyncapi.yaml", Doc: Doc{
		"asyncapi": "2.6.0", "info": Doc{"version": "2.0.0"},
		"channels":   Doc{"warehouse.alpha.events": Doc{"publish": Doc{"message": Doc{"$ref": "#/components/messages/Shipped"}}}},
		"components": Doc{"messages": Doc{"Shipped": Doc{"name": "ItemShipped", "summary": "An item shipped.", "payload": Doc{"type": Doc{"const": tShippedV2}}}}},
	}}
	in.Ecosystem.AsyncAPI["beta"] = SpecFile{Path: "specs/beta/asyncapi.yaml", Doc: Doc{
		"channels": Doc{"warehouse.alpha.events": Doc{"subscribe": Doc{"message": typeConst(tShippedV2)}}},
	}}
	l := Build(in)
	e, ok := l.EventType(tShippedV2)
	if !ok {
		t.Fatalf("%s is derived as an event; event types = %v", tShippedV2, eventTypesOf(&l))
	}
	if want := (EventType{Type: tShippedV2, Name: "ItemShipped", Entity: "item", DomainID: "wms", ProducerID: "alpha",
		Channel: "warehouse.alpha.events", Channels: []string{"warehouse.alpha.events"}, Stream: StreamEvents,
		ConsumerIDs: []string{"beta"}, Summary: "An item shipped.", Version: "2.0.0",
		Schema: Doc{"type": Doc{"const": tShippedV2}}, SpecPath: "specs/alpha/asyncapi.yaml"}); !reflect.DeepEqual(e, want) {
		t.Fatalf("event = %+v\nwant   %+v", e, want)
	}
	if _, ok := l.EventType("com.warehouse.wms.alpha.item.ItemShipped"); ok {
		t.Fatal("the unsuffixed v1 type is not published, so it is no event")
	}
	r, ok := relationBy(&l, ProvenanceDerived, TechEvent, "alpha", "beta")
	if !ok || !reflect.DeepEqual(r.Operation.EventTypes, []string{tShippedV2}) {
		t.Fatalf("beta's declaration of the versioned type is a subscription of that type: %+v", r)
	}
	for _, d := range l.Declarations {
		for _, typ := range d.EventTypes {
			if typ == "com.warehouse.wms.alpha.item.ItemShipped" {
				t.Fatalf("the declaration names the full versioned type, not the unsuffixed one: %+v", d)
			}
		}
	}
}

func eventTypesOf(l *Landscape) []string {
	var out []string
	for _, e := range l.EventTypes {
		out = append(out, e.Type)
	}
	return out
}

func TestDeclarations(t *testing.T) {
	l := fixture()
	got := map[string][]string{}
	for _, d := range l.Declarations {
		got[d.ApplicationID+" "+d.Channel+" "+d.Owner] = d.EventTypes
		if d.Evidence.Repository != "IQVO/ecosystem" || d.Evidence.Commit != "ec0" || d.Evidence.Path != "specs/"+d.ApplicationID+"/asyncapi.yaml" ||
			d.Evidence.Note != d.ApplicationID+" declares channel "+d.Channel {
			t.Fatalf("evidence = %+v", d.Evidence)
		}
	}
	want := map[string][]string{
		"beta warehouse.alpha.events alpha":                     {tCreated, tMissing},
		"beta warehouse.work-planning.events wes-work-planning": {tWave},
		"gamma warehouse.alpha.events alpha":                    {tCreated},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("declarations = %v", got)
	}
}

func TestDerivedRelations(t *testing.T) {
	l := fixture()
	r, ok := relationBy(&l, ProvenanceDerived, TechEvent, "alpha", "beta")
	if !ok {
		t.Fatal("no derived alpha -> beta subscription")
	}
	want := Relation{ID: r.ID, Kind: RelationSubscription, Technology: TechEvent, From: "alpha", To: "beta",
		Operation:  OperationRef{AssetID: "alpha/asyncapi", Channel: "warehouse.alpha.events", EventTypes: []string{tCreated}},
		Provenance: ProvenanceDerived,
		Evidence: []Evidence{{Repository: "IQVO/ecosystem", Commit: "ec0", Path: "specs/beta/asyncapi.yaml", Note: "beta declares channel warehouse.alpha.events"},
			{Repository: "IQVO/ecosystem", Commit: "ec0", Path: "specs/alpha/asyncapi.yaml", Note: "alpha produces the types"}}}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("derived = %+v\nwant    %+v", r, want)
	}
	if r.ID != stableID("rel-", ProvenanceDerived, RelationSubscription, "alpha", "beta", "warehouse.alpha.events") {
		t.Fatalf("derived id is not stable: %s", r.ID)
	}
	if _, ok := relationBy(&l, ProvenanceDerived, TechEvent, "wes-work-planning", "beta"); !ok {
		t.Fatal("no derived work-planning -> beta subscription")
	}
	if _, ok := relationBy(&l, ProvenanceDerived, TechEvent, "alpha", "gamma"); !ok {
		t.Fatal("no derived alpha -> gamma subscription")
	}
	n := 0
	for _, r := range l.Relations {
		if r.Provenance == ProvenanceDerived {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("derived relations = %d, want 3", n)
	}
}

func TestSelfConsumptionIsNoRelation(t *testing.T) {
	in := fixtureInputs()
	// alpha re-declares its own type on a channel it does not own
	in.Ecosystem.AsyncAPI["alpha"].Doc["channels"].(Doc)["warehouse.beta.events"] = Doc{"subscribe": Doc{"message": typeConst(tCreated)}}
	l := Build(in)
	if _, ok := relationBy(&l, ProvenanceDerived, TechEvent, "alpha", "alpha"); ok {
		t.Fatal("a context consuming its own type is no relation")
	}
	if e, _ := l.EventType(tCreated); contains(e.ConsumerIDs, "alpha") {
		t.Fatalf("the producer is never its own consumer: %v", e.ConsumerIDs)
	}
}

func TestPinnedRelations(t *testing.T) {
	l := fixture()
	rest, _ := relationBy(&l, ProvenancePinned, TechREST, "beta", "alpha")
	same(t, "pinned rest (two pins of one asset merge their evidence)", []any{rest.Kind, rest.Operation, rest.Evidence},
		[]any{RelationInteraction, OperationRef{AssetID: "alpha/openapi"}, []Evidence{
			{Repository: "IQVO/beta", Commit: "b1", Path: PinnedFile, Note: "pins IQVO/alpha:apis/openapi.yaml as testdata/alpha.openapi.yaml"},
			{Repository: "IQVO/beta", Commit: "b1", Path: PinnedFile, Note: "pins IQVO/alpha:apis/openapi.yaml as testdata/alpha2.openapi.yaml"}}})
	ev, ok := relationBy(&l, ProvenancePinned, TechEvent, "alpha", "gamma")
	same(t, "pinned asyncapi", []any{ok, ev.Kind, ev.Operation.AssetID}, []any{true, RelationSubscription, "alpha/asyncapi"})
	var pinned []string
	for _, r := range l.Relations {
		if r.Provenance == ProvenancePinned {
			pinned = append(pinned, r.From+">"+r.To)
		}
	}
	sort.Strings(pinned)
	same(t, "self, non-application and README pins are ignored", pinned, []string{"alpha>gamma", "beta>alpha"})
}

func TestDeclaredRelations(t *testing.T) {
	l := fixture()
	rest, _ := relationBy(&l, ProvenanceDeclared, TechREST, "beta", "alpha")
	wantBusiness := &Business{Capability: "work.items", Process: "intake", UseCase: "CreateItem", Purpose: "Make an item.",
		Criticality: "blocking", OnFailure: "reject", Triggers: []Trigger{{Kind: "api", Via: "rest", Ref: "createTask", Actor: "human:planner"}}}
	same(t, "declared rest", []any{rest.Kind, rest.Business, rest.Operation, rest.Evidence},
		[]any{RelationInteraction, wantBusiness, OperationRef{AssetID: "alpha/openapi", OperationID: "createItem", Method: "POST", Path: "/v1/items"},
			[]Evidence{{Repository: "IQVO/beta", Commit: "beef", Path: "system/1.4.0/interactions.yaml", Note: "interaction create-item"}}})
	pub, ok := relationBy(&l, ProvenanceDeclared, TechEvent, "beta", "beta")
	same(t, "event.publish is an interaction on the own asset", []any{ok, pub.Kind, pub.Business, pub.Operation.EventTypes, pub.Operation.Channel},
		[]any{true, RelationInteraction, (*Business)(nil), []string{tDone}, "warehouse.beta.events"})
	sub, ok := relationBy(&l, ProvenanceDeclared, TechEvent, "alpha", "beta")
	same(t, "declared subscription", []any{ok, sub.Kind, sub.Operation.OperationID, sub.Business, sub.Evidence[0].Note},
		[]any{true, RelationSubscription, "publishAlphaEvents", &Business{UseCases: []string{"RefreshItems"}, Projection: "ItemView"}, "subscription consume-alpha"})
	mcp, ok := relationBy(&l, ProvenanceDeclared, TechMCP, "beta", "alpha")
	same(t, "declared mcp", []any{ok, mcp.Operation.AssetID}, []any{true, "alpha/mcp"})
}

func TestRelationsAreSortedAndUnique(t *testing.T) {
	l := fixture()
	seen := map[string]bool{}
	for i, r := range l.Relations {
		if seen[r.ID] {
			t.Fatalf("duplicate relation id %s", r.ID)
		}
		seen[r.ID] = true
		if i > 0 && l.Relations[i-1].ID >= r.ID {
			t.Fatalf("relations not sorted at %d", i)
		}
		if !strings.HasPrefix(r.ID, "rel-") || len(r.ID) != 20 {
			t.Fatalf("relation id shape %q", r.ID)
		}
	}
	if len(l.Relations) != 3+2+5 {
		t.Fatalf("relations = %d, want 10", len(l.Relations))
	}
}

func TestMergeRelationsUnionsTypes(t *testing.T) {
	ev := Evidence{Repository: "r", Path: "p"}
	out := mergeRelations([]Relation{
		{ID: "b", Operation: OperationRef{EventTypes: []string{"y"}}, Evidence: []Evidence{ev}},
		{ID: "a"},
		{ID: "b", Operation: OperationRef{EventTypes: []string{"x", "y"}}, Evidence: []Evidence{ev, {Repository: "r2", Path: "p"}}},
		{ID: "b"},
	})
	if len(out) != 2 || out[0].ID != "a" || out[1].ID != "b" {
		t.Fatalf("merged = %+v", out)
	}
	if !reflect.DeepEqual(out[1].Operation.EventTypes, []string{"x", "y"}) || len(out[1].Evidence) != 2 {
		t.Fatalf("merged b = %+v", out[1])
	}
}

func TestAssetLookups(t *testing.T) {
	l := fixture()
	if a, ok := l.Asset("beta/mcp"); !ok || a.Kind != AssetMCP {
		t.Fatalf("asset lookup = %+v %v", a, ok)
	}
	if _, ok := l.Asset("zeta/openapi"); ok {
		t.Fatal("unknown asset found")
	}
	for in, want := range map[string]string{"inventory-storage/openapi": "inventory-storage", "plain": "plain", "a/b/c": "a"} {
		if got := AssetOwner(in); got != want {
			t.Fatalf("AssetOwner(%q) = %q", in, got)
		}
	}
}

func TestClassification(t *testing.T) {
	for raw, want := range map[string]string{"Core": "Core", "supporting": "Supporting", "Generic/Supporting": "Generic",
		"Odd / core": "Core", "": "", "Strategic": ""} {
		same(t, raw, Classification(raw), want)
	}
}

func TestNonEmpty(t *testing.T) {
	same(t, "empty", nonEmpty([]string{}), []string(nil))
	same(t, "kept", nonEmpty([]string{"a"}), []string{"a"})
}
