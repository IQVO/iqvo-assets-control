package fleet

import (
	"reflect"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/finding"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The landscape fixture of package landscape (alpha, beta, gamma, wes-work-planning, console),
// with beta's bundle chaining an `intake` process and calling an external carrier, plus the
// EventCatalog front matter the ecosystem would carry for it:
//
//   domains wms (owned, with subdomain storage) and wes (unowned); services alpha (events,
//   with a versioned copy), alpha-api (REST) and console (web); events ItemCreated (a
//   versioned copy and its Analytics twin), ItemShipped.v2 (a breaking version: the unsuffixed
//   catalog page and its Analytics twin name it) and ItemGhost (catalog only: drift); queries
//   listItems (GET), createItem (POST: kind mismatch) and purgeItems (DELETE, catalog only);
//   channel alphaEvents on warehouse.alpha.events; user claudioed; team platform (with an
//   unknown member); flow intake-flow with branches.
//
// The registry (config/applications.yaml) declares domain operator-experience and application
// console, each owned by claudioed the way the catalog's OWNERS do.

const (
	tCreated   = "com.warehouse.wms.alpha.item.ItemCreated"
	tDeleted   = "com.warehouse.wms.alpha.item.ItemDeleted"
	tArchived  = "com.warehouse.wms.alpha.item.ItemArchived"
	tCounted   = "com.warehouse.wms.alpha.item.ItemCounted"
	tMissing   = "com.warehouse.wms.alpha.item.ItemMissing"
	tLost      = "com.warehouse.wms.alpha.item.ItemLost"
	tDone      = "com.warehouse.wes.beta.task.TaskDone"
	tWave      = "com.warehouse.wes.work-planning.wave.WaveReleased"
	tOffer     = "com.retailnetwork.commerce.gamma.offer.OfferPublished"
	tShippedV2 = "com.warehouse.wms.alpha.item.ItemShipped.v2"
)

func typeConst(t string) landscape.Doc {
	return landscape.Doc{"payload": landscape.Doc{"type": "object", "properties": landscape.Doc{"type": landscape.Doc{"type": "string", "const": t}}}}
}

func alphaSpec() landscape.Doc {
	return landscape.Doc{
		"asyncapi": "2.6.0",
		"info":     landscape.Doc{"version": "1.2.0"},
		"channels": landscape.Doc{
			"warehouse.alpha.events": landscape.Doc{
				"publish": landscape.Doc{"operationId": "publishAlphaEvents", "summary": "alpha facts", "message": landscape.Doc{"oneOf": []any{
					landscape.Doc{"$ref": "#/components/messages/Created"},
					// the breaking version of ItemShipped: the v1 type is no longer published
					landscape.Doc{"$ref": "#/components/messages/Shipped"},
					landscape.Doc{"name": "ItemDeleted", "x-no-consumer-reason": "audit only", "payload": landscape.Doc{"properties": landscape.Doc{"type": landscape.Doc{"enum": []any{tDeleted}}}}},
					typeConst(tArchived),
					typeConst(tLost),
					// a foreign type quoted on an owned channel is not production
					typeConst(tDone),
				}}},
			},
			"warehouse.alpha.analytics": landscape.Doc{
				"x-no-consumer-reason": "analytics channel",
				"subscribe":            landscape.Doc{"message": landscape.Doc{"oneOf": []any{typeConst(tCreated), typeConst(tCounted), typeConst(tShippedV2)}}},
			},
		},
		"components": landscape.Doc{"messages": landscape.Doc{
			"Created": landscape.Doc{"name": "ItemCreated", "summary": "An item was created.",
				"description": "Raised on create.", "payload": landscape.Doc{"$ref": "#/components/schemas/Created"}},
			"Shipped": landscape.Doc{"name": "ItemShipped", "summary": "An item shipped.", "payload": landscape.Doc{"$ref": "#/components/schemas/Shipped"}},
		}, "schemas": landscape.Doc{
			"Created": landscape.Doc{"type": "object", "properties": landscape.Doc{"type": landscape.Doc{"type": "string", "const": tCreated}}},
			"Shipped": landscape.Doc{"type": "object", "properties": landscape.Doc{"type": landscape.Doc{"type": "string", "const": tShippedV2}}},
		}},
	}
}

func alphaOpenAPI() landscape.Doc {
	return landscape.Doc{"openapi": "3.0.3", "info": landscape.Doc{"version": "0.3.0"}, "paths": landscape.Doc{
		"/v1/items": landscape.Doc{
			"get":  landscape.Doc{"operationId": "listItems", "summary": "List items"},
			"post": landscape.Doc{"operationId": "createItem"},
		},
		"/v1/items/{id}": landscape.Doc{"delete": landscape.Doc{}},
	}}
}

func betaSpec() landscape.Doc {
	return landscape.Doc{
		"asyncapi": "2.6.0",
		"channels": landscape.Doc{
			"warehouse.beta.events": landscape.Doc{"subscribe": landscape.Doc{"message": typeConst(tDone)}},
			"warehouse.alpha.events": landscape.Doc{"subscribe": landscape.Doc{"operationId": "onAlpha", "message": landscape.Doc{"oneOf": []any{
				typeConst(tCreated), typeConst(tMissing)}}}},
			"warehouse.work-planning.events": landscape.Doc{"subscribe": landscape.Doc{"message": typeConst(tWave)}},
		},
	}
}

func gammaSpec() landscape.Doc {
	return landscape.Doc{
		"asyncapi": "3.0.0",
		"channels": landscape.Doc{
			"offers":  landscape.Doc{"address": "retailnetwork.gamma.events", "messages": landscape.Doc{"Offer": typeConst(tOffer)}},
			"alphaIn": landscape.Doc{"address": "warehouse.alpha.events", "messages": landscape.Doc{"Created": typeConst(tCreated)}},
		},
		"operations": landscape.Doc{
			"sendOffer":   landscape.Doc{"action": "send", "channel": landscape.Doc{"$ref": "#/channels/offers"}, "summary": "offers"},
			"receiveItem": landscape.Doc{"action": "receive", "channel": landscape.Doc{"$ref": "#/channels/alphaIn"}, "messages": []any{landscape.Doc{"$ref": "#/channels/alphaIn/messages/Created"}}},
		},
	}
}

func deltaAsyncAPI() landscape.Doc {
	return landscape.Doc{"asyncapi": "2.6.0", "channels": landscape.Doc{}}
}

func deltaOpenAPI() landscape.Doc {
	return landscape.Doc{"openapi": "3.0.3", "info": landscape.Doc{"version": "1.0.0"}, "paths": landscape.Doc{
		"/v1/things": landscape.Doc{"get": landscape.Doc{"operationId": "listThings", "summary": "List things"}},
	}}
}

// deltaBundle calls alpha's REST API; delta's catalog page (one service, both contracts, ADR 0009)
// carries the call as a sends pointer.
func deltaBundle() landscape.Bundle {
	return landscape.Bundle{Application: "delta", Version: "1.0.0", Repository: "IQVO/delta", Ref: "develop", Commit: "cafe", Path: "system/1.0.0",
		Files: map[string]landscape.Doc{
			landscape.BundleApplicationFile: {
				"application": landscape.Doc{"id": "delta", "name": "Delta", "kind": "bounded-context", "description": " Lists things. ",
					"repository": "https://github.com/IQVO/delta", "owners": []any{"claudioed"}},
				"subdomain":      landscape.Doc{"id": "wes"},
				"boundedContext": landscape.Doc{"classification": "Supporting", "tier": "WES, supporting", "purpose": "Lists things.", "publishes": []any{"warehouse.delta.events"}},
			},
			landscape.BundleAssetsFile: {"assets": []any{
				landscape.Doc{"id": "delta/openapi", "kind": "openapi", "path": "apis/openapi.yaml", "spec": landscape.Doc{"version": "3.1.0"}, "version": "1.0.0", "exposure": "rest"},
			}},
			"apis/openapi.yaml": deltaOpenAPI(),
			landscape.BundleInteractionsFile: {"interactions": []any{
				landscape.Doc{"id": "create-item", "technology": "rest", "operation": landscape.Doc{"asset": "alpha/openapi", "id": "createItem",
					"rest": landscape.Doc{"method": "POST", "path": "/v1/items"}},
					"business": landscape.Doc{"process": "intake", "useCase": "CreateItem"}},
			}},
		}}
}

func workPlanningSpec() landscape.Doc {
	return landscape.Doc{"asyncapi": "2.6.0", "channels": landscape.Doc{
		"warehouse.work-planning.events": landscape.Doc{"publish": landscape.Doc{"message": typeConst(tWave)}},
	}}
}

func betaBundle() landscape.Bundle {
	return landscape.Bundle{Application: "beta", Version: "1.4.0", Repository: "IQVO/beta", Ref: "develop", Commit: "beef", Path: "system/1.4.0",
		Files: map[string]landscape.Doc{
			landscape.BundleApplicationFile: {
				"application": landscape.Doc{"id": "beta", "name": "Beta Service", "kind": "bounded-context", "description": " Beta does work. ",
					"repository": "https://github.com/IQVO/beta", "owners": []any{"claudioed"}},
				"subdomain":      landscape.Doc{"id": "wes"},
				"boundedContext": landscape.Doc{"classification": "Core", "tier": "WES, core", "purpose": "Runs tasks.", "publishes": []any{"warehouse.beta.events", "warehouse.beta.analytics"}},
				"tags":           []any{"task", "wave"},
			},
			landscape.BundleAssetsFile: {"assets": []any{
				landscape.Doc{"id": "beta/asyncapi", "kind": "asyncapi", "path": "asyncapi/asyncapi.yaml", "spec": landscape.Doc{"version": "2.6.0"}, "version": "0.9.0", "exposure": "kafka"},
				landscape.Doc{"id": "beta/mcp", "kind": "mcp", "documents": landscape.Doc{"serverCard": "mcp/server-card.json", "primitives": "mcp/primitives.json"}},
				landscape.Doc{"id": "beta/a2a", "kind": "a2a", "path": "a2a/agent-card.json"},
				landscape.Doc{"id": "beta/openapi", "kind": "openapi", "path": "openapi/missing.yaml"},
			}},
			"asyncapi/asyncapi.yaml": betaSpec(),
			"mcp/primitives.json": {"tools": []any{
				landscape.Doc{"name": "get_task", "title": "Get a task", "description": "Fetch one task by id.", "annotations": landscape.Doc{"readOnlyHint": true}, "_meta": landscape.Doc{"com.warehouse/authority": "L1"}},
				landscape.Doc{"name": "close_task", "description": "Close a task. Then more."},
			}, "resources": []any{landscape.Doc{"uri": "beta://tasks", "name": "tasks"}}, "resourceTemplates": []any{landscape.Doc{"uriTemplate": "beta://tasks/{id}"}},
				"prompts": []any{landscape.Doc{"name": "triage"}}},
			"mcp/server-card.json": {"name": "beta", "remotes": []any{landscape.Doc{"type": "streamable-http", "url": "http://localhost:8010/api/mcp/beta"}}},
			"a2a/agent-card.json": {"supportedInterfaces": []any{landscape.Doc{"url": "http://beta-a2a.warehouse-systems.svc.cluster.local:8093/", "protocolBinding": "JSONRPC"}},
				"skills": []any{landscape.Doc{"id": "plan", "name": "Plan work", "description": "Plan the work of a wave.", "tags": []any{"read", "authority:L2"}}}},
			landscape.BundleInteractionsFile: {
				"interactions": []any{
					landscape.Doc{"id": "create-item", "technology": "rest", "operation": landscape.Doc{"asset": "alpha/openapi", "id": "createItem",
						"rest": landscape.Doc{"method": "POST", "path": "/v1/items"}},
						"business": landscape.Doc{"capability": "work.items", "process": "intake", "useCase": "CreateItem", "purpose": " Make an item. ",
							"criticality": "blocking", "onFailure": "reject", "triggers": []any{landscape.Doc{"kind": "api", "via": "rest", "ref": "createTask", "actor": "human:planner"}}}},
					landscape.Doc{"id": "publish-done", "technology": "event.publish", "operation": landscape.Doc{"asset": "beta/asyncapi", "id": "publishDone",
						"event": landscape.Doc{"channel": "warehouse.beta.events", "type": tDone}},
						"business": landscape.Doc{"process": "intake", "useCase": "CompleteTask",
							"triggers": []any{landscape.Doc{"kind": "event", "ref": tCreated, "actor": "system"}, landscape.Doc{"kind": "agent", "ref": "get_task", "actor": "agent:helper"}}}},
					landscape.Doc{"id": "ship", "technology": "rest", "operation": landscape.Doc{"asset": "carrier-x/openapi", "id": "createShipment"},
						"business": landscape.Doc{"process": "intake", "useCase": "Ship"}},
					landscape.Doc{"id": "ghost", "technology": "mcp", "operation": landscape.Doc{"asset": "alpha/mcp", "id": "nothing"}},
					landscape.Doc{"id": "wrong-op", "technology": "rest", "operation": landscape.Doc{"asset": "alpha/openapi", "id": "noSuchOperation"}},
				},
				"subscriptions": []any{
					landscape.Doc{"id": "consume-alpha", "operation": landscape.Doc{"asset": "alpha/asyncapi", "id": "publishAlphaEvents",
						"event": landscape.Doc{"channel": "warehouse.alpha.events", "types": []any{tCreated}}},
						"business": landscape.Doc{"process": "intake", "useCases": []any{"RefreshItems"}, "projection": "ItemView"}},
				},
			},
		}}
}

func landscapeInputs() landscape.Inputs {
	return landscape.Inputs{
		Ecosystem: landscape.Ecosystem{
			Repository: "IQVO/ecosystem", Ref: "develop", Commit: "ec0",
			Catalog: landscape.Catalog{
				Domains: []landscape.CatalogDomain{
					{ID: "wms", Name: "WMS", Summary: "wms summary"},
					{ID: "wes", Name: "WES", Summary: "wes summary"},
					{ID: "retail-network", Name: "Retail Network", TypeOrg: "retailnetwork"},
				},
				Contexts: []landscape.CatalogContext{
					{ID: "alpha", Subdomain: "wms", Classification: "Core", Tier: "WMS", Purpose: "Holds items.",
						Topics: []string{"warehouse.alpha.events", "warehouse.alpha.analytics"}},
					{ID: "beta", Subdomain: "wes", Classification: "Supporting", Topics: []string{"warehouse.beta.events"}},
					{ID: "gamma", Subdomain: "retail-network", CESegment: "commerce", Topics: []string{"retailnetwork.gamma.events"}},
					{ID: "wes-work-planning", Subdomain: "wes", Topics: []string{"warehouse.work-planning.events"}},
				},
			},
			AsyncAPI: map[string]landscape.SpecFile{
				"alpha":             {Path: "specs/alpha/asyncapi.yaml", Doc: alphaSpec()},
				"beta":              {Path: "specs/beta/asyncapi.yaml", Doc: betaSpec()},
				"gamma":             {Path: "specs/gamma/asyncapi.yaml", Doc: gammaSpec()},
				"wes-work-planning": {Path: "specs/wes-work-planning/asyncapi.yaml", Doc: workPlanningSpec()},
			},
			OpenAPI:           map[string][]landscape.SpecFile{"alpha": {{Path: "specs/alpha/openapi.yaml", Doc: alphaOpenAPI()}}},
			NoConsumerReasons: map[string]string{tArchived: "  allowlisted  "},
		},
		Registry: landscape.Registry{
			Domains: []landscape.Domain{{ID: "operator-experience", Name: "Operator Experience", Owners: []string{"claudioed"}},
				{ID: "wms", Name: "duplicate"}},
			Applications: []landscape.RegisteredApplication{{ID: "console", Kind: landscape.KindExperience, DomainID: "operator-experience", Purpose: "UI",
				Owners: []string{"claudioed"}}, {ID: "alpha", Kind: landscape.KindPlatform}},
		},
		Bundles: []landscape.Bundle{betaBundle()},
		Pins: []landscape.PinSet{
			{Application: "beta", Repository: "IQVO/beta", Commit: "b1", Pins: []landscape.Pin{
				{Local: "testdata/alpha.openapi.yaml", Repo: "IQVO/alpha", Path: "apis/openapi.yaml"},
				{Local: "testdata/alpha2.openapi.yaml", Repo: "IQVO/alpha", Path: "apis/openapi.yaml"},
				{Local: "testdata/self.yaml", Repo: "IQVO/beta", Path: "apis/asyncapi.yaml"},
				{Local: "testdata/x.yaml", Repo: "IQVO/not-an-app", Path: "apis/openapi.yaml"},
				{Local: "testdata/readme", Repo: "IQVO/alpha", Path: "README.md"},
			}},
			{Application: "gamma", Repository: "IQVO/gamma", Commit: "g1", Pins: []landscape.Pin{{Local: "a.yaml", Repo: "IQVO/alpha", Path: "apis/asyncapi.yaml"}}},
			{Application: "e2e-tests", Repository: "IQVO/e2e-tests", Pins: []landscape.Pin{{Repo: "IQVO/alpha", Path: "apis/openapi.yaml"}}},
		},
	}
}

func entry(kind, path, domain, service, versioned string, front landscape.Doc) landscape.CatalogEntry {
	return landscape.CatalogEntry{Kind: kind, Path: path, DomainID: domain, ServiceID: service, Versioned: versioned, Front: front}
}

func catalogEntries() []landscape.CatalogEntry {
	ap := "domains/wms/services/alpha/"
	api := "domains/wms/services/alpha-api/"
	return []landscape.CatalogEntry{
		entry(landscape.EntryUser, "users/claudioed.mdx", "", "", "", landscape.Doc{"id": "claudioed", "name": "Claudio", "role": "Architect",
			"email": "c@example.com", "slackDirectMessageUrl": "https://slack/c"}),
		entry(landscape.EntryTeam, "teams/platform.mdx", "", "", "", landscape.Doc{"id": "platform", "slack": "#platform",
			"members": []any{"claudioed", landscape.Doc{"id": "ghost-user"}}}),
		entry(landscape.EntryDomain, "domains/wms/index.mdx", "", "", "", landscape.Doc{"id": "wms", "name": "Warehouse Management",
			"version": "1.0.0", "summary": "Stock and storage.", "owners": []any{"claudioed"}, "domains": []any{"storage"}}),
		entry(landscape.EntryDomain, "domains/wes/index.mdx", "", "", "", landscape.Doc{"id": "wes", "version": "0.1.0"}),
		entry(landscape.EntrySubdomain, "domains/wms/subdomains/storage/index.mdx", "wms", "", "", landscape.Doc{"id": "storage",
			"name": "Storage", "version": "0.2.0", "owners": []any{landscape.Doc{"id": "platform"}}}),
		entry(landscape.EntryService, ap+"index.mdx", "wms", "", "", landscape.Doc{"id": "alpha", "name": "Alpha", "version": "1.2.0",
			"summary": "Alpha events.", "owners": []any{"claudioed", "platform"},
			"badges":         []any{landscape.Doc{"content": "Items"}, landscape.Doc{"content": "Items"}},
			"specifications": []any{landscape.Doc{"type": "asyncapi", "path": "asyncapi.yaml"}},
			"sends": []any{
				landscape.Doc{"id": "alpha-ItemCreated", "version": "1.2.0", "to": []any{landscape.Doc{"id": "alphaEvents"}}},
				landscape.Doc{"id": "alpha-ItemCreatedAnalytics", "to": []any{landscape.Doc{"id": "warehouse.alpha.analytics"}}},
				// the catalog files the breaking version under the unsuffixed page
				landscape.Doc{"id": "alpha-ItemShipped", "version": "2.0.0", "to": []any{landscape.Doc{"id": "alphaEvents"}}},
				landscape.Doc{"id": "alpha-ItemShippedAnalytics", "to": []any{landscape.Doc{"id": "warehouse.alpha.analytics"}}},
				landscape.Doc{"id": "alpha-ItemGhost"},
				landscape.Doc{"id": "not-in-the-catalog"},
			},
			"receives": []any{landscape.Doc{"id": "alpha-ItemCreated"}}}),
		entry(landscape.EntryService, ap+"versioned/1.1.0/index.mdx", "wms", "", "1.1.0", landscape.Doc{"id": "alpha", "version": "1.1.0"}),
		entry(landscape.EntryService, api+"index.mdx", "wms", "", "", landscape.Doc{"id": "alpha-api", "name": "Alpha API", "version": "0.3.0",
			"owners": []any{"claudioed"}, "specifications": []any{landscape.Doc{"type": "openapi", "path": "openapi.yaml"}},
			"receives": []any{"alpha-api-listItems", landscape.Doc{"id": "alpha-api-createItem"}, landscape.Doc{"id": "alpha-api-purgeItems"}}}),
		entry(landscape.EntryService, "domains/operator-experience/services/console/index.mdx", "operator-experience", "", "",
			landscape.Doc{"id": "console", "version": "0.1.0", "receives": []any{landscape.Doc{"id": "beta-TaskDone", "from": []any{landscape.Doc{"id": "warehouse.beta.events"}}}}}),
		entry(landscape.EntryEvent, ap+"events/alpha-ItemCreated/index.mdx", "wms", "alpha", "", landscape.Doc{"id": "alpha-ItemCreated",
			"name": "ItemCreated", "version": "1.2.0", "summary": "catalog summary", "owners": []any{"platform"}}),
		entry(landscape.EntryEvent, ap+"events/alpha-ItemCreated/versioned/1.0.0/index.mdx", "wms", "alpha", "1.0.0",
			landscape.Doc{"id": "alpha-ItemCreated", "version": "1.0.0"}),
		entry(landscape.EntryEvent, ap+"events/alpha-ItemCreatedAnalytics/index.mdx", "wms", "alpha", "", landscape.Doc{"id": "alpha-ItemCreatedAnalytics",
			"version": "1.2.0"}),
		entry(landscape.EntryEvent, ap+"events/alpha-ItemShipped/index.mdx", "wms", "alpha", "", landscape.Doc{"id": "alpha-ItemShipped",
			"name": "ItemShipped (v2)", "version": "2.0.0", "summary": "Shipped, settled.", "owners": []any{"claudioed"}}),
		entry(landscape.EntryEvent, ap+"events/alpha-ItemShippedAnalytics/index.mdx", "wms", "alpha", "", landscape.Doc{"id": "alpha-ItemShippedAnalytics",
			"version": "2.0.0"}),
		entry(landscape.EntryEvent, ap+"events/alpha-ItemGhost/index.mdx", "wms", "alpha", "", landscape.Doc{"id": "alpha-ItemGhost",
			"name": "ItemGhost", "version": "0.0.1", "summary": "Only the catalog knows it."}),
		entry(landscape.EntryEvent, "domains/operator-experience/services/console/events/beta-TaskDone/index.mdx", "operator-experience", "console", "",
			landscape.Doc{"id": "beta-TaskDone", "version": "1.0.0"}),
		entry(landscape.EntryEvent, "domains/wes/services/beta/events/alpha-AlphaRecordCreated/index.mdx", "wes", "beta", "",
			landscape.Doc{"id": "alpha-AlphaRecordCreated", "name": "alpha ItemCreated (consumed)", "version": "1.2.0"}),
		entry(landscape.EntryQuery, api+"queries/alpha-api-listItems/index.mdx", "wms", "alpha-api", "", landscape.Doc{"id": "alpha-api-listItems",
			"version": "0.3.0", "operation": landscape.Doc{"method": "GET", "path": "/v1/items"}}),
		entry(landscape.EntryQuery, api+"queries/alpha-api-createItem/index.mdx", "wms", "alpha-api", "", landscape.Doc{"id": "alpha-api-createItem",
			"version": "0.3.0", "operation": landscape.Doc{"method": "POST", "path": "/v1/items"}}),
		entry(landscape.EntryQuery, api+"queries/alpha-api-purgeItems/index.mdx", "wms", "alpha-api", "", landscape.Doc{"id": "alpha-api-purgeItems",
			"name": "purgeItems", "version": "0.3.0", "operation": landscape.Doc{"method": "delete", "path": "/v1/items"}}),
		entry(landscape.EntryQuery, api+"queries/no-id/index.mdx", "wms", "alpha-api", "", landscape.Doc{"version": "1"}),
		entry(landscape.EntryQuery, api+"queries/alpha-api_SERVERS_items/index.mdx", "wms", "alpha-api", "", landscape.Doc{
			"id": "alpha-api-alpha-api_SERVERS_items", "version": "0.3.0", "sidebar": landscape.Doc{"badge": "SERVERS"}}),
		entry(landscape.EntryQuery, api+"queries/alpha-api-odd/index.mdx", "wms", "alpha-api", "", landscape.Doc{
			"id": "alpha-api-odd", "version": "0.3.0", "sidebar": landscape.Doc{"badge": "GET"}}),
		entry(landscape.EntryChannel, "channels/alphaEvents/index.mdx", "", "", "", landscape.Doc{"id": "alphaEvents", "name": "Alpha events",
			"address": "warehouse.alpha.events"}),
		entry(landscape.EntryChannel, "channels/alphaEvents/versioned/0.9.0/index.mdx", "", "", "0.9.0", landscape.Doc{"id": "alphaEvents"}),
		entry(landscape.EntryChannel, "channels/legacy/index.mdx", "", "", "", landscape.Doc{"id": "legacy"}),
		entry(landscape.EntryFlow, "flows/intake-flow/index.mdx", "", "", "", landscape.Doc{"id": "intake-flow", "summary": "Items come in.",
			"owners": []any{"claudioed"}, "steps": []any{
				landscape.Doc{"id": "start", "title": "Planner asks", "actor": landscape.Doc{"name": "Planner"},
					"next_step": landscape.Doc{"id": "create", "label": "go"}},
				landscape.Doc{"id": "create", "title": "Create the item", "message": landscape.Doc{"id": "alpha-api-createItem"},
					"next_steps": []any{"publish", landscape.Doc{"id": "end", "label": "nothing to publish"}}},
				landscape.Doc{"id": "publish", "title": "Alpha publishes", "service": landscape.Doc{"id": "alpha"}, "next_step": "end"},
				landscape.Doc{"id": "end", "title": "Done"},
			}}),
	}
}

// deltaEntries are delta's catalog pages: ONE service carrying both contracts (ADR 0009), its
// REST call to alpha as a sends pointer on that page, its REST operation under the same service.
func deltaEntries() []landscape.CatalogEntry {
	return []landscape.CatalogEntry{
		entry(landscape.EntryService, "domains/wes/services/delta/index.mdx", "wes", "", "", landscape.Doc{"id": "delta", "name": "Delta", "version": "1.0.0",
			"summary": "Lists things.", "owners": []any{"claudioed"},
			"specifications": []any{landscape.Doc{"type": "asyncapi", "path": "asyncapi.yaml"}, landscape.Doc{"type": "openapi", "path": "openapi.yaml"}},
			"sends":          []any{landscape.Doc{"id": "alpha-api-createItem", "version": "0.3.0"}},
			"receives":       []any{landscape.Doc{"id": "delta-api-listThings"}}}),
		entry(landscape.EntryQuery, "domains/wes/services/delta/queries/delta-api-listThings/index.mdx", "wes", "delta", "", landscape.Doc{"id": "delta-api-listThings",
			"version": "1.0.0", "operation": landscape.Doc{"method": "GET", "path": "/v1/things"}}),
	}
}

// oneServiceInputs are the fixture inputs plus delta, a one-service catalog context whose bundle
// calls alpha's REST API exactly as its page says.
func oneServiceInputs() landscape.Inputs {
	in := fixtureInputs()
	in.Ecosystem.Catalog.Contexts = append(in.Ecosystem.Catalog.Contexts,
		landscape.CatalogContext{ID: "delta", Subdomain: "wes", Classification: "Supporting", Topics: []string{"warehouse.delta.events"}})
	in.Ecosystem.AsyncAPI["delta"] = landscape.SpecFile{Path: "specs/delta/asyncapi.yaml", Doc: deltaAsyncAPI()}
	in.Ecosystem.OpenAPI["delta"] = []landscape.SpecFile{{Path: "specs/delta/openapi.yaml", Doc: deltaOpenAPI()}}
	in.Ecosystem.Entries = append(in.Ecosystem.Entries, deltaEntries()...)
	in.Bundles = append(in.Bundles, deltaBundle())
	return in
}

// fixtureInputs are the landscape inputs with the catalog front matter.
func fixtureInputs() landscape.Inputs {
	in := landscapeInputs()
	in.Ecosystem.Entries = catalogEntries()
	in.Deployments = deployments()
	in.Bundles[0].Files[landscape.BundleApplicationFile]["containers"] = betaDeclaredContainers()
	in.Registry.Journeys = fixtureJourneys()
	return in
}

// fixtureJourneys (ADR 0012): item-intake hands off from the derived intake flow (beta calls
// createItem on alpha) to the catalog's intake-flow (a step alpha performs), proven by the call,
// and names a flow no snapshot has; reverse goes the other way, which no step kind proves.
func fixtureJourneys() []landscape.Journey {
	return []landscape.Journey{
		{ID: "item-intake", Name: "Item intake", Summary: "A planner asks for an item and alpha records it.", Actor: "human:planner",
			Outcome: "The item exists.", Owners: []string{"claudioed"}, Path: "config/journeys/item-intake.yaml",
			Stages: []landscape.JourneyStage{
				{ID: "plan", Name: "Plan the work", Flows: []string{"intake"}},
				{ID: "record", Name: "Record the item", Summary: "Alpha records it.", Flows: []string{"intake-flow", "no-such-flow"}},
			}},
		{ID: "reverse", Name: "Reverse", Path: "config/journeys/reverse.yaml",
			Stages: []landscape.JourneyStage{
				{ID: "first", Name: "First", Flows: []string{"intake-flow"}},
				{ID: "second", Name: "Second", Flows: []string{"intake"}},
			}},
	}
}

// fixture builds the fleet model the way the import does: landscape, its findings, the model.
func fixture() Model {
	in := fixtureInputs()
	l := landscape.Build(in)
	l.Findings = finding.Evaluate(&l)
	return Build(&l, in)
}

// same fails the test when got and want differ (reflect.DeepEqual).
func same(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %#v\nwant %#v", label, got, want)
	}
}
