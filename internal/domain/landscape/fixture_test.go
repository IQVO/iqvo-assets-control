package landscape

import (
	"reflect"
	"testing"
)

// A small, hand-written fleet that exercises every derivation rule:
//
//   alpha (wms)          owns warehouse.alpha.events / .analytics, AsyncAPI 2.6, an OpenAPI
//   beta (wes)           owns warehouse.beta.events, consumes alpha + work-planning, has a bundle
//   gamma (retail)       AsyncAPI 3, owns retailnetwork.gamma.events, consumes warehouse.alpha.events
//   wes-work-planning    publishes the `work-planning` segment (alias)
//   console (registry)   an experience application without specs

const (
	tCreated  = "com.warehouse.wms.alpha.item.ItemCreated"
	tDeleted  = "com.warehouse.wms.alpha.item.ItemDeleted"
	tArchived = "com.warehouse.wms.alpha.item.ItemArchived"
	tCounted  = "com.warehouse.wms.alpha.item.ItemCounted"
	tMissing  = "com.warehouse.wms.alpha.item.ItemMissing"
	tLost     = "com.warehouse.wms.alpha.item.ItemLost"
	tDone     = "com.warehouse.wes.beta.task.TaskDone"
	tWave     = "com.warehouse.wes.work-planning.wave.WaveReleased"
	tOffer    = "com.retailnetwork.commerce.gamma.offer.OfferPublished"
	// a breaking version of ItemShipped: a new type (fleet CloudEvents standard), the same event
	tShippedV2 = "com.warehouse.wms.alpha.item.ItemShipped.v2"
)

func typeConst(t string) Doc {
	return Doc{"payload": Doc{"type": "object", "properties": Doc{"type": Doc{"type": "string", "const": t}}}}
}

func alphaSpec() Doc {
	return Doc{
		"asyncapi": "2.6.0",
		"info":     Doc{"version": "1.2.0"},
		"channels": Doc{
			"warehouse.alpha.events": Doc{
				"publish": Doc{"operationId": "publishAlphaEvents", "summary": "alpha facts", "message": Doc{"oneOf": []any{
					Doc{"$ref": "#/components/messages/Created"},
					Doc{"name": "ItemDeleted", "x-no-consumer-reason": "audit only", "payload": Doc{"properties": Doc{"type": Doc{"enum": []any{tDeleted}}}}},
					typeConst(tArchived),
					typeConst(tLost),
					// a foreign type quoted on an owned channel is not production
					typeConst(tDone),
				}}},
			},
			"warehouse.alpha.analytics": Doc{
				"x-no-consumer-reason": "analytics channel",
				"subscribe":            Doc{"message": Doc{"oneOf": []any{typeConst(tCreated), typeConst(tCounted)}}},
			},
		},
		"components": Doc{"messages": Doc{"Created": Doc{"name": "ItemCreated", "summary": "An item was created.",
			"description": "Raised on create.", "payload": Doc{"$ref": "#/components/schemas/Created"}}},
			"schemas": Doc{"Created": Doc{"type": "object", "properties": Doc{"type": Doc{"type": "string", "const": tCreated}}}}},
	}
}

func alphaOpenAPI() Doc {
	return Doc{"openapi": "3.0.3", "info": Doc{"version": "0.3.0"}, "paths": Doc{
		"/v1/items": Doc{
			"get":  Doc{"operationId": "listItems", "summary": "List items"},
			"post": Doc{"operationId": "createItem"},
		},
		"/v1/items/{id}": Doc{"delete": Doc{}},
	}}
}

func betaSpec() Doc {
	return Doc{
		"asyncapi": "2.6.0",
		"channels": Doc{
			"warehouse.beta.events": Doc{"subscribe": Doc{"message": typeConst(tDone)}},
			"warehouse.alpha.events": Doc{"subscribe": Doc{"operationId": "onAlpha", "message": Doc{"oneOf": []any{
				typeConst(tCreated), typeConst(tMissing)}}}},
			"warehouse.work-planning.events": Doc{"subscribe": Doc{"message": typeConst(tWave)}},
		},
	}
}

func gammaSpec() Doc {
	return Doc{
		"asyncapi": "3.0.0",
		"channels": Doc{
			"offers":  Doc{"address": "retailnetwork.gamma.events", "messages": Doc{"Offer": typeConst(tOffer)}},
			"alphaIn": Doc{"address": "warehouse.alpha.events", "messages": Doc{"Created": typeConst(tCreated)}},
		},
		"operations": Doc{
			"sendOffer":   Doc{"action": "send", "channel": Doc{"$ref": "#/channels/offers"}, "summary": "offers"},
			"receiveItem": Doc{"action": "receive", "channel": Doc{"$ref": "#/channels/alphaIn"}, "messages": []any{Doc{"$ref": "#/channels/alphaIn/messages/Created"}}},
		},
	}
}

func workPlanningSpec() Doc {
	return Doc{"asyncapi": "2.6.0", "channels": Doc{
		"warehouse.work-planning.events": Doc{"publish": Doc{"message": typeConst(tWave)}},
	}}
}

func betaBundle() Bundle {
	return Bundle{Application: "beta", Version: "1.4.0", Repository: "IQVO/beta", Ref: "develop", Commit: "beef", Path: "system/1.4.0",
		Files: map[string]Doc{
			BundleApplicationFile: {
				"application": Doc{"id": "beta", "name": "Beta Service", "kind": "bounded-context", "description": " Beta does work. ",
					"repository": "https://github.com/IQVO/beta", "owners": []any{"claudioed"}},
				"subdomain":      Doc{"id": "wes"},
				"boundedContext": Doc{"classification": "Core", "tier": "WES, core", "purpose": "Runs tasks.", "publishes": []any{"warehouse.beta.events", "warehouse.beta.analytics"}},
				"tags":           []any{"task", "wave"},
			},
			BundleAssetsFile: {"assets": []any{
				Doc{"id": "beta/asyncapi", "kind": "asyncapi", "path": "asyncapi/asyncapi.yaml", "spec": Doc{"version": "2.6.0"}, "version": "0.9.0", "exposure": "kafka"},
				Doc{"id": "beta/mcp", "kind": "mcp", "documents": Doc{"serverCard": "mcp/server-card.json", "primitives": "mcp/primitives.json"}},
				Doc{"id": "beta/a2a", "kind": "a2a", "path": "a2a/agent-card.json"},
				Doc{"id": "beta/openapi", "kind": "openapi", "path": "openapi/missing.yaml"},
			}},
			"asyncapi/asyncapi.yaml": betaSpec(),
			"mcp/primitives.json": {"tools": []any{
				Doc{"name": "get_task", "title": "Get a task", "annotations": Doc{"readOnlyHint": true}, "_meta": Doc{"com.warehouse/authority": "L1"}},
				Doc{"name": "close_task", "description": "Close a task. Then more."},
			}, "resources": []any{Doc{"uri": "beta://tasks", "name": "tasks"}}, "resourceTemplates": []any{Doc{"uriTemplate": "beta://tasks/{id}"}},
				"prompts": []any{Doc{"name": "triage"}}},
			"a2a/agent-card.json": {"skills": []any{Doc{"id": "plan", "name": "Plan work", "tags": []any{"read", "authority:L2"}}}},
			BundleInteractionsFile: {
				"interactions": []any{
					Doc{"id": "create-item", "technology": "rest", "operation": Doc{"asset": "alpha/openapi", "id": "createItem",
						"rest": Doc{"method": "POST", "path": "/v1/items"}},
						"business": Doc{"capability": "work.items", "process": "intake", "useCase": "CreateItem", "purpose": " Make an item. ",
							"criticality": "blocking", "onFailure": "reject", "triggers": []any{Doc{"kind": "api", "via": "rest", "ref": "createTask", "actor": "human:planner"}}}},
					Doc{"id": "publish-done", "technology": "event.publish", "operation": Doc{"asset": "beta/asyncapi", "id": "publishDone",
						"event": Doc{"channel": "warehouse.beta.events", "type": tDone}}},
					Doc{"id": "ghost", "technology": "mcp", "operation": Doc{"asset": "alpha/mcp", "id": "nothing"}},
					Doc{"id": "wrong-op", "technology": "rest", "operation": Doc{"asset": "alpha/openapi", "id": "noSuchOperation"}},
				},
				"subscriptions": []any{
					Doc{"id": "consume-alpha", "operation": Doc{"asset": "alpha/asyncapi", "id": "publishAlphaEvents",
						"event": Doc{"channel": "warehouse.alpha.events", "types": []any{tCreated}}},
						"business": Doc{"useCases": []any{"RefreshItems"}, "projection": "ItemView"}},
				},
			},
		}}
}

func fixtureInputs() Inputs {
	return Inputs{
		Ecosystem: Ecosystem{
			Repository: "IQVO/ecosystem", Ref: "develop", Commit: "ec0",
			Catalog: Catalog{
				Domains: []CatalogDomain{
					{ID: "wms", Name: "WMS", Summary: "wms summary"},
					{ID: "wes", Name: "WES", Summary: "wes summary"},
					{ID: "retail-network", Name: "Retail Network", TypeOrg: "retailnetwork"},
				},
				Contexts: []CatalogContext{
					{ID: "alpha", Subdomain: "wms", Classification: "Core", Tier: "WMS", Purpose: "Holds items.",
						Topics: []string{"warehouse.alpha.events", "warehouse.alpha.analytics"}},
					{ID: "beta", Subdomain: "wes", Classification: "Supporting", Topics: []string{"warehouse.beta.events"}},
					{ID: "gamma", Subdomain: "retail-network", CESegment: "commerce", Topics: []string{"retailnetwork.gamma.events"}},
					{ID: "wes-work-planning", Subdomain: "wes", Topics: []string{"warehouse.work-planning.events"}},
				},
			},
			AsyncAPI: map[string]SpecFile{
				"alpha":             {Path: "specs/alpha/asyncapi.yaml", Doc: alphaSpec()},
				"beta":              {Path: "specs/beta/asyncapi.yaml", Doc: betaSpec()},
				"gamma":             {Path: "specs/gamma/asyncapi.yaml", Doc: gammaSpec()},
				"wes-work-planning": {Path: "specs/wes-work-planning/asyncapi.yaml", Doc: workPlanningSpec()},
			},
			OpenAPI:           map[string][]SpecFile{"alpha": {{Path: "specs/alpha/openapi.yaml", Doc: alphaOpenAPI()}}},
			NoConsumerReasons: map[string]string{tArchived: "  allowlisted  "},
		},
		Registry: Registry{
			Domains:      []Domain{{ID: "operator-experience", Name: "Operator Experience"}, {ID: "wms", Name: "duplicate"}},
			Applications: []RegisteredApplication{{ID: "console", Kind: KindExperience, DomainID: "operator-experience", Purpose: "UI"}, {ID: "alpha", Kind: KindPlatform}},
		},
		Bundles: []Bundle{betaBundle()},
		Pins: []PinSet{
			{Application: "beta", Repository: "IQVO/beta", Commit: "b1", Pins: []Pin{
				{Local: "testdata/alpha.openapi.yaml", Repo: "IQVO/alpha", Path: "apis/openapi.yaml"},
				{Local: "testdata/alpha2.openapi.yaml", Repo: "IQVO/alpha", Path: "apis/openapi.yaml"},
				{Local: "testdata/self.yaml", Repo: "IQVO/beta", Path: "apis/asyncapi.yaml"},
				{Local: "testdata/x.yaml", Repo: "IQVO/not-an-app", Path: "apis/openapi.yaml"},
				{Local: "testdata/readme", Repo: "IQVO/alpha", Path: "README.md"},
			}},
			{Application: "gamma", Repository: "IQVO/gamma", Commit: "g1", Pins: []Pin{{Local: "a.yaml", Repo: "IQVO/alpha", Path: "apis/asyncapi.yaml"}}},
			{Application: "e2e-tests", Repository: "IQVO/e2e-tests", Pins: []Pin{{Repo: "IQVO/alpha", Path: "apis/openapi.yaml"}}},
		},
	}
}

func fixture() Landscape { return Build(fixtureInputs()) }

func relationBy(l *Landscape, prov, tech, from, to string) (Relation, bool) {
	for _, r := range l.Relations {
		if r.Provenance == prov && r.Technology == tech && r.From == from && r.To == to {
			return r, true
		}
	}
	return Relation{}, false
}

// same fails the test when got and want differ (reflect.DeepEqual).
func same(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %#v\nwant %#v", label, got, want)
	}
}
