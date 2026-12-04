package landscape

import (
	"path"
	"strings"
)

var httpMethods = []string{"get", "put", "post", "delete", "patch", "head", "options"}

// openAPIOperations lists every operation of an OpenAPI document in path then method order.
func openAPIOperations(doc Doc) []Operation {
	paths := obj(doc["paths"])
	var ops []Operation
	for _, p := range sortedKeys(paths) {
		item := obj(paths[p])
		for _, m := range httpMethods {
			op := obj(item[m])
			if op == nil {
				continue
			}
			id := str(op["operationId"])
			if id == "" {
				id = strings.ToUpper(m) + " " + p
			}
			effect := "write"
			if m == "get" || m == "head" || m == "options" {
				effect = "read"
			}
			ops = append(ops, Operation{ID: id, Kind: "http", Summary: str(op["summary"]),
				Method: strings.ToUpper(m), Path: p, Effect: effect, NoEventReason: noEventReason(op)})
		}
	}
	return ops
}

// asyncAPIOperations lists the operations of an AsyncAPI document. AsyncAPI 3 operations carry a
// reliable action (send/receive); in 2.6 the publish/subscribe verb is unreliable fleet-wide
// (standard B.6), so the direction comes from channel ownership: an owned channel is sent to.
func asyncAPIOperations(doc Doc, owned []string) []Operation {
	if strings.HasPrefix(str(doc["asyncapi"]), "3") {
		return asyncAPI3Operations(doc)
	}
	channels := obj(doc["channels"])
	var ops []Operation
	for _, key := range sortedKeys(channels) {
		body := obj(channels[key])
		ch := channelAddress(key, body)
		for _, verb := range []string{"publish", "subscribe"} {
			op := obj(body[verb])
			if op == nil {
				continue
			}
			id := str(op["operationId"])
			if id == "" {
				id = verb + " " + ch
			}
			var types []string
			for _, m := range channelMessages(Doc{verb: op}, doc) {
				types = append(types, structuralTypes(m, doc)...)
			}
			ops = append(ops, eventOperation(id, str(op["summary"]), ch, contains(owned, ch), uniqueSorted(types)))
		}
	}
	return ops
}

func asyncAPI3Operations(doc Doc) []Operation {
	operations := obj(doc["operations"])
	var ops []Operation
	for _, id := range sortedKeys(operations) {
		op := obj(operations[id])
		chRef := str(obj(op["channel"])["$ref"])
		chBody := deref(doc, op["channel"])
		ch := channelAddress(path.Base(chRef), chBody)
		var types []string
		msgs := list(op["messages"])
		if msgs == nil {
			for _, m := range channelMessages(chBody, doc) {
				types = append(types, structuralTypes(m, doc)...)
			}
		}
		for _, m := range msgs {
			types = append(types, structuralTypes(m, doc)...)
		}
		ops = append(ops, eventOperation(id, str(op["summary"]), ch, str(op["action"]) == "send", uniqueSorted(types)))
	}
	return ops
}

func eventOperation(id, summary, channel string, send bool, types []string) Operation {
	op := Operation{ID: id, Kind: "event-receive", Summary: summary, Channel: channel, EventTypes: types}
	if send {
		op.Kind, op.Effect = "event-send", "write"
	}
	return op
}

// mcpOperations lists the tools, resources, resource templates and prompts of a primitives
// manifest (warehouse/mcp-primitives/v1).
func mcpOperations(doc Doc) []Operation {
	var ops []Operation
	for _, t := range list(doc["tools"]) {
		tool := obj(t)
		effect := "write"
		if b, _ := obj(tool["annotations"])["readOnlyHint"].(bool); b {
			effect = "read"
		}
		ops = append(ops, Operation{ID: str(tool["name"]), Kind: "mcp-tool", Summary: firstSentence(tool),
			Effect: effect, Authority: metaAuthority(tool)})
	}
	for _, key := range []string{"resources", "resourceTemplates"} {
		for _, r := range list(doc[key]) {
			res := obj(r)
			id := str(res["uri"])
			if id == "" {
				id = str(res["uriTemplate"])
			}
			if id == "" {
				id = str(res["name"])
			}
			ops = append(ops, Operation{ID: id, Kind: "mcp-resource", Summary: firstSentence(res), Effect: "read",
				Authority: metaAuthority(res)})
		}
	}
	for _, p := range list(doc["prompts"]) {
		prompt := obj(p)
		ops = append(ops, Operation{ID: str(prompt["name"]), Kind: "mcp-prompt", Summary: firstSentence(prompt)})
	}
	return ops
}

// a2aOperations lists the skills of an A2A agent card.
func a2aOperations(doc Doc) []Operation {
	var ops []Operation
	for _, s := range list(doc["skills"]) {
		skill := obj(s)
		op := Operation{ID: str(skill["id"]), Kind: "a2a-skill", Summary: str(skill["name"])}
		for _, tag := range strs(skill["tags"]) {
			if tag == "read" || tag == "write" {
				op.Effect = tag
			} else if level, ok := strings.CutPrefix(tag, "authority:"); ok {
				op.Authority = level
			}
		}
		ops = append(ops, op)
	}
	return ops
}

// metaAuthority reads the fleet authority level (`com.warehouse/authority`) of an MCP primitive.
func metaAuthority(primitive Doc) string {
	return str(obj(primitive["_meta"])["com.warehouse/authority"])
}

// maxSummary bounds an operation summary taken from a description.
const maxSummary = 200

// firstSentence is the title of a primitive, or the first sentence of its description.
func firstSentence(primitive Doc) string {
	if t := str(primitive["title"]); t != "" {
		return t
	}
	d := strings.TrimSpace(str(primitive["description"]))
	if sentence, _, ok := strings.Cut(d, ". "); ok {
		d = sentence + "."
	}
	return d[:min(len(d), maxSummary)]
}

// specAssets builds the catalog-level assets of an application from its ecosystem spec copies.
func specAssets(appID string, eco Ecosystem, owned []string) []Asset {
	var assets []Asset
	if spec, ok := eco.AsyncAPI[appID]; ok {
		assets = append(assets, Asset{ID: appID + "/" + AssetAsyncAPI, Kind: AssetAsyncAPI,
			Version: str(obj(spec.Doc["info"])["version"]), SpecVersion: str(spec.Doc["asyncapi"]), Exposure: "kafka",
			Documents: []string{spec.Path}, Operations: asyncAPIOperations(spec.Doc, owned)})
	}
	for _, spec := range eco.OpenAPI[appID] {
		base := strings.TrimSuffix(path.Base(spec.Path), path.Ext(spec.Path))
		assets = append(assets, Asset{ID: appID + "/" + base, Kind: AssetOpenAPI,
			Version: str(obj(spec.Doc["info"])["version"]), SpecVersion: str(spec.Doc["openapi"]), Exposure: "kong",
			Documents: []string{spec.Path}, Operations: openAPIOperations(spec.Doc)})
	}
	return assets
}

// NoEventReasonKey is the OpenAPI operation extension a producer sets to say why a write raises no
// event (the command-side twin of x-no-consumer-reason, ADR 0013).
const NoEventReasonKey = "x-no-event-reason"

// noEventReason is the declared reason of an operation, or a generic one when the spec marks it
// retired (x-retired) or deprecated: such an operation is refused or frozen and raises nothing.
func noEventReason(op Doc) string {
	if r := strings.TrimSpace(str(op[NoEventReasonKey])); r != "" {
		return r
	}
	if retired, _ := op["x-retired"].(bool); retired {
		return "Retired: the operation is refused (410 Gone) and raises no event."
	}
	if dep, _ := op["deprecated"].(bool); dep {
		return "Deprecated: the operation is frozen and raises no event."
	}
	return ""
}
