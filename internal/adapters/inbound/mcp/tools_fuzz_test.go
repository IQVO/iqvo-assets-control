package mcp_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// FuzzToolArguments: any tool of the server called with any argument bytes answers a result or an isError
// tool result or a protocol error (never a panic, never a hang) and no isError text is the internal-error
// slug: a bad argument is always the caller's mistake, never a server failure.
func FuzzToolArguments(f *testing.F) {
	w := newWorld(f)
	requests, err := usecases.NewSnapshotRequester(w.store, system.Clock{}, system.IDs{})
	if err != nil {
		f.Fatal(err)
	}
	session := connectDeps(f, inboundmcp.Deps{Reads: w.reader, Refresh: requests, Version: testVersion})
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil || len(listed.Tools) == 0 {
		f.Fatalf("ListTools: %v", err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}
	at := func(name string) int { return slices.Index(names, name) }
	f.Add(at("list_systems"), `{}`)
	f.Add(at("list_systems"), `{"scope":"nope"}`)
	f.Add(at("list_systems"), `{"limit":3,"cursor":"x"}`)
	f.Add(at("get_system"), `{"id":"no-such-system"}`)
	f.Add(at("get_system"), `{"id":"alpha","snapshot":"nope"}`)
	f.Add(at("list_findings"), `{"code":"lower"}`)
	f.Add(at("request_snapshot_refresh"), `{"idempotency_key":"k","initiated_by":"agent"}`)
	f.Add(at("request_snapshot_refresh"), `{"idempotency_key":"bad\u0001key"}`)
	f.Add(at("search"), `{"q":"item","type":"message"}`)
	f.Add(at("get_briefing"), `{"target":"event:x:y","depth":99}`)
	f.Add(0, `[]`)
	f.Fuzz(func(t *testing.T, which int, args string) {
		name := names[(which%len(names)+len(names))%len(names)]
		if !json.Valid([]byte(args)) {
			args = "{}"
		}
		res, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
		if err != nil {
			return // a protocol-level refusal (arguments that do not fit the tool's input schema)
		}
		if text := errorText(res); strings.HasPrefix(text, "internal-error") {
			t.Fatalf("tool %s with %s failed internally: %s", name, args, text)
		}
	})
}

// FuzzResourceURIs: any URI read from the server answers a resource or a protocol error, never a panic.
func FuzzResourceURIs(f *testing.F) {
	w := newWorld(f)
	session := connect(f, w.reader)
	for _, u := range []string{"iqvo-assets-control://systems/alpha", "iqvo-assets-control://systems/alpha/specifications/openapi", "iqvo-assets-control://systems/", "x://", "iqvo-assets-control://systems/a/b/c", "iqvo-assets-control://systems/%00"} {
		f.Add(u)
	}
	f.Fuzz(func(t *testing.T, uri string) {
		res, err := session.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: uri})
		if err == nil && (res == nil || len(res.Contents) == 0) {
			t.Fatalf("ReadResource(%q) answered nothing and no error", uri)
		}
	})
}
