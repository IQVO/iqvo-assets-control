package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Stateless (Agentic Standard v2, AS-4): no Mcp-Session-Id is issued, and a legacy initialize
// handshake and a sessionless tools/list and tools/call all work over plain HTTP.

func newHTTPServer(t *testing.T) *httptest.Server {
	t.Helper()
	w := newWorld(t)
	srv := httptest.NewServer(inboundmcp.Handler(inboundmcp.NewServer(inboundmcp.Deps{Reads: w.reader, Version: testVersion})))
	t.Cleanup(srv.Close)
	return srv
}

func post(t *testing.T, srv *httptest.Server, body string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(raw)
}

func TestInitializeIssuesNoSessionIDAndCarriesTheVersion(t *testing.T) {
	status, header, body := post(t, newHTTPServer(t), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	if status != http.StatusOK || header.Get("Mcp-Session-Id") != "" || !strings.Contains(body, `"name":"iqvo-assets-control-mcp"`) ||
		!strings.Contains(body, `"version":"`+testVersion+`"`) {
		t.Fatalf("initialize = %d session %q body %s", status, header.Get("Mcp-Session-Id"), body)
	}
}

func TestToolsListAndCallOverHTTPWithoutASession(t *testing.T) {
	srv := newHTTPServer(t)
	status, _, body := post(t, srv, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	if status != http.StatusOK || !strings.Contains(body, "get_impact") || !strings.Contains(body, "find_consumers") {
		t.Fatalf("tools/list = %d %s", status, body)
	}
	status, _, body = post(t, srv, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_system","arguments":{"id":"product-master"}}}`)
	if status != http.StatusOK || !strings.Contains(body, `\"id\":\"product-master\"`) {
		t.Fatalf("tools/call = %d %s", status, body)
	}
}

// The resource template and the prompt (AS-3).

func readResource(t *testing.T, session *sdk.ClientSession, uri string) (*sdk.ReadResourceResult, error) {
	t.Helper()
	return session.ReadResource(context.Background(), &sdk.ReadResourceParams{URI: uri})
}

func TestTheSystemResource(t *testing.T) {
	h := newHarness(t)
	res, err := readResource(t, h.session, "iqvo-assets-control://systems/product-master")
	if err != nil || len(res.Contents) != 1 || res.Contents[0].MIMEType != "application/json" {
		t.Fatalf("read = %+v %v", res, err)
	}
	var s fleet.System
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &s); err != nil || s.ID != "product-master" || s.Domain.ID != "wms" {
		t.Fatalf("resource body = %s (%v)", res.Contents[0].Text, err)
	}
	if _, err := readResource(t, h.session, "iqvo-assets-control://systems/nope"); err == nil || !strings.Contains(err.Error(), "system-not-found") {
		t.Fatalf("an unknown system = %v", err)
	}
	for _, uri := range []string{"iqvo-assets-control://systems/a/b", "iqvo-assets-control://systems/"} {
		if _, err := readResource(t, h.session, uri); err == nil {
			t.Fatalf("%s must not resolve", uri)
		}
	}
}

func TestTheSystemResourceWithoutASnapshotOrWithABrokenStore(t *testing.T) {
	empty, err := usecases.NewReader(emptySnapshots{}, emptySnapshots{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readResource(t, connect(t, empty), "iqvo-assets-control://systems/x"); err == nil || !strings.Contains(err.Error(), "snapshot-not-found") {
		t.Fatalf("no snapshot = %v", err)
	}
	if _, err := readResource(t, connect(t, brokenReads{}), "iqvo-assets-control://systems/x"); err == nil ||
		!strings.Contains(err.Error(), "internal-error") || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("a broken store = %v", err)
	}
}

func getPrompt(t *testing.T, session *sdk.ClientSession, target string) string {
	t.Helper()
	res, err := session.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: "assess_change_impact", Arguments: map[string]string{"target": target}})
	if err != nil || len(res.Messages) != 1 {
		t.Fatalf("prompt = %+v %v", res, err)
	}
	return res.Messages[0].Content.(*sdk.TextContent).Text
}

func TestTheAssessChangeImpactPrompt(t *testing.T) {
	session := connect(t, nil)
	text := getPrompt(t, session, " system:product-master ")
	if !strings.Contains(text, "get_impact(target = system:product-master, depth = 3)") || strings.Contains(text, "TARGET") {
		t.Fatalf("prompt text = %s", text)
	}
	if again := getPrompt(t, session, "TARGET x"); !strings.Contains(again, "get_impact(target = TARGET x, depth = 3)") {
		t.Fatalf("a target naming the placeholder is substituted in one pass, never re-expanded: %s", again)
	}
	for _, bad := range []string{"", "a\nb", strings.Repeat("y", 600)} {
		if text := getPrompt(t, session, bad); !strings.Contains(text, "get_impact(target = <target>,") {
			t.Fatalf("an unusable target %q must give the placeholder: %s", bad, text)
		}
	}
	for _, named := range []string{"search", "get_impact", "find_producers", "find_consumers", "get_system", "get_resources", "list_findings"} {
		if !strings.Contains(text, named+"(") {
			t.Errorf("the procedure does not name %s", named)
		}
	}
}

// The server card (MC-1..MC-5) and its committed copy.

func TestTheServerCardIsTheCommittedOneAtTheServedVersion(t *testing.T) {
	srv := httptest.NewServer(inboundmcp.CardHandler("9.9.9"))
	t.Cleanup(srv.Close)
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var served map[string]any
	if err := json.Unmarshal(raw, &served); err != nil || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("card = %s (%v) %q", raw, err, resp.Header.Get("Content-Type"))
	}
	if served["version"] != "9.9.9" || served["name"] != "com.iqvo.platform/iqvo-assets-control" {
		t.Fatalf("card identity = %v %v", served["name"], served["version"])
	}
	for _, banned := range []string{"tools", "resources", "prompts"} {
		if _, ok := served[banned]; ok {
			t.Fatalf("the card lists %s (MC-3)", banned)
		}
	}
	file, err := os.ReadFile("../../../../apis/mcp/server-card.json")
	if err != nil {
		t.Fatal(err)
	}
	var committed map[string]any
	if err := json.Unmarshal(file, &committed); err != nil {
		t.Fatal(err)
	}
	served["version"] = committed["version"]
	a, _ := json.Marshal(served)
	b, _ := json.Marshal(committed)
	if string(a) != string(b) {
		t.Fatalf("the served card differs from apis/mcp/server-card.json beyond its version:\nserved    %s\ncommitted %s", a, b)
	}
}
