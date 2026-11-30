package http_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const created = "com.warehouse.wms.product-master.product.ProductClassified"

func TestHealthAndReadiness(t *testing.T) {
	a := newAPI(t)
	a.call(http.MethodGet, "/healthz", nil, nil, http.StatusOK, nil)
	a.call(http.MethodGet, "/readyz", nil, nil, http.StatusOK, nil)
	a.ping = errDown
	var p map[string]any
	a.call(http.MethodGet, "/readyz", nil, nil, http.StatusServiceUnavailable, &p)
	if p["code"] != "dependency-unavailable" {
		t.Fatalf("problem = %v", p)
	}
}

func TestReadsBeforeTheFirstImport(t *testing.T) {
	a := newAPI(t)
	var p map[string]any
	resp := a.call(http.MethodGet, "/v1/domains", nil, nil, http.StatusNotFound, &p)
	if p["code"] != "snapshot-not-found" || p["status"] != float64(404) || p["instance"] != "/v1/domains" ||
		resp.Get("Content-Type") != "application/problem+json" || !strings.HasPrefix(p["type"].(string), "https://errors.iqvo-assets-control") {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodGet, "/v1/snapshots/nope", nil, nil, http.StatusNotFound, nil)
	a.call(http.MethodGet, "/v1/unknown", nil, nil, http.StatusNotFound, nil)
	var list map[string][]any
	a.call(http.MethodGet, "/v1/snapshots", nil, nil, http.StatusOK, &list)
	if len(list["items"]) != 0 {
		t.Fatalf("snapshots = %v", list)
	}
}

func TestRequestSnapshot(t *testing.T) {
	a := newAPI(t)
	var snap map[string]any
	resp := a.call(http.MethodPost, "/v1/snapshots", nil, map[string]string{"Idempotency-Key": "k1"}, http.StatusAccepted, &snap)
	if resp.Get("Location") != "/v1/snapshots/"+snap["id"].(string) || resp.Get("Retry-After") != "10" || snap["status"] != "pending" || resp.Get("Idempotency-Replayed") != "" {
		t.Fatalf("answer = %v %v", resp, snap)
	}
	resp = a.call(http.MethodPost, "/v1/snapshots", nil, map[string]string{"Idempotency-Key": "k1"}, http.StatusAccepted, nil)
	if resp.Get("Idempotency-Replayed") != "true" {
		t.Fatal("a replay is marked")
	}
	var p map[string]any
	a.call(http.MethodPost, "/v1/snapshots", nil, map[string]string{"Idempotency-Key": "bad\tkey"}, http.StatusBadRequest, &p)
	if p["code"] != "idempotency-key-invalid" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodPost, "/v1/snapshots", nil, map[string]string{"Idempotency-Key": strings.Repeat("k", 129)}, http.StatusBadRequest, nil)
}

func TestEveryReadAfterAnImport(t *testing.T) {
	a := newAPI(t)
	id := a.importNow()
	var snap map[string]any
	a.call(http.MethodGet, "/v1/snapshots/"+id, nil, nil, http.StatusOK, &snap)
	if snap["status"] != "completed" {
		t.Fatalf("snapshot = %v", snap)
	}
	ev := url.PathEscape(created)
	reads := []string{
		"/v1/snapshots",
		"/v1/domains", "/v1/domains/wms", "/v1/domains?snapshot=" + id,
		"/v1/systems", "/v1/systems?domain=wms&scope=internal&q=product", "/v1/systems/warehouse-planning", "/v1/systems/product-master",
		"/v1/services", "/v1/services?system=product-master&domain=wms&kind=api", "/v1/services/product-master",
		"/v1/services/warehouse-planning", "/v1/services?kind=context",
		"/v1/containers", "/v1/containers?system=warehouse-planning&service=warehouse-planning-mcp&kind=agent",
		"/v1/containers/warehouse-planning-agents", "/v1/containers?limit=2", "/v1/services/warehouse-planning/containers?kind=database",
		"/v1/services/warehouse-planning/interfaces", "/v1/services/warehouse-planning/interfaces?limit=2",
		"/v1/graph?lens=services&detail=containers", "/v1/resources/container/warehouse-planning-projector",
		"/v1/messages", "/v1/messages?kind=event&domain=wms&system=product-master&service=product-master&channel=warehouse.product-master.events&q=Product",
		"/v1/messages?kind=query", "/v1/messages?kind=command", "/v1/messages/" + ev, "/v1/messages/product-master-ProductClassified?version=1.0.0",
		"/v1/channels", "/v1/channels/warehouse.product-master.events",
		"/v1/flows", "/v1/entities", "/v1/entities/product-master.product", "/v1/owners", "/v1/owners/claudioed",
		"/v1/resources/system/product-master", "/v1/resources/message/" + ev, "/v1/resources/service/product-master",
		"/v1/graph", "/v1/graph?lens=domains", "/v1/graph?lens=all&detail=all&types=system,channel&provenance=catalog,derived,pinned&streams=events",
		"/v1/graph?lens=message-flow&focus=" + url.QueryEscape("event:"+created) + "&depth=2", "/v1/graph?lens=teams", "/v1/graph?lens=services&detail=3",
		"/v1/context-map?system=product-master",
		"/v1/impact?target=system:product-master", "/v1/impact?target=" + url.QueryEscape("event:"+created) + "&depth=6",
		"/v1/impact?target=service:product-master", "/v1/impact?target=channel:warehouse.product-master.events",
		"/v1/findings", "/v1/findings?severity=warning&code=UNRESOLVED_INTERACTION&system=warehouse-planning",
		"/v1/search?q=product",
	}
	for _, path := range reads {
		t.Run(path, func(t *testing.T) { a.with(t).call(http.MethodGet, path, nil, nil, http.StatusOK, nil) })
	}
	var sys map[string]any
	a.call(http.MethodGet, "/v1/systems/warehouse-planning", nil, nil, http.StatusOK, &sys)
	if sys["standard"].(map[string]any)["level"] != "bundle" || len(sys["services"].([]any)) != 1 {
		t.Fatalf("warehouse-planning = %v", sys)
	}
	var msgs struct {
		Items []map[string]any `json:"items"`
	}
	a.call(http.MethodGet, "/v1/messages?kind=command&service=product-master-api", nil, nil, http.StatusOK, &msgs)
	for _, m := range msgs.Items {
		if m["http"].(map[string]any)["method"] == "GET" {
			t.Fatalf("a GET operation is a query: %v", m["id"])
		}
	}
}

func TestProblems(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	cases := map[string]string{
		"/v1/domains/nope":                     "domain-not-found",
		"/v1/systems/nope":                     "system-not-found",
		"/v1/services/nope":                    "service-not-found",
		"/v1/messages/nope":                    "message-not-found",
		"/v1/channels/nope":                    "channel-not-found",
		"/v1/flows/nope":                       "flow-not-found",
		"/v1/entities/nope":                    "entity-not-found",
		"/v1/owners/nope":                      "owner-not-found",
		"/v1/resources/system/nope":            "system-not-found",
		"/v1/context-map?system=nope":          "system-not-found",
		"/v1/context-map":                      "invalid-parameter",
		"/v1/graph?depth=x":                    "invalid-parameter",
		"/v1/graph?lens=galaxy":                "invalid-parameter",
		"/v1/graph?detail=9":                   "invalid-parameter",
		"/v1/graph?focus=system:nope":          "focus-not-found",
		"/v1/impact?target=system:nope":        "system-not-found",
		"/v1/impact?target=flow:x":             "invalid-parameter",
		"/v1/impact?target=system:x&depth=abc": "invalid-parameter",
		"/v1/search?q=":                        "invalid-parameter",
		"/v1/snapshots/nope/diff":              "snapshot-not-found",
		"/v1/domains?snapshot=nope":            "snapshot-not-found",
	}
	for path, code := range cases {
		t.Run(path, func(t *testing.T) {
			var p map[string]any
			status := http.StatusBadRequest
			if strings.HasSuffix(code, "not-found") {
				status = http.StatusNotFound
			}
			a.with(t).call(http.MethodGet, path, nil, nil, status, &p)
			if p["code"] != code {
				t.Fatalf("problem = %v", p)
			}
		})
	}
}

func TestDiff(t *testing.T) {
	a := newAPI(t)
	first := a.importNow()
	second := a.importNow()
	var d map[string]any
	a.call(http.MethodGet, "/v1/snapshots/"+second+"/diff", nil, nil, http.StatusOK, &d)
	if d["from"].(map[string]any)["id"] != first {
		t.Fatalf("diff = %v", d)
	}
	a.call(http.MethodGet, "/v1/snapshots/"+first+"/diff?against="+second, nil, nil, http.StatusOK, nil)
	var pending map[string]any
	a.call(http.MethodPost, "/v1/snapshots", nil, nil, http.StatusAccepted, &pending)
	var p map[string]any
	a.call(http.MethodGet, "/v1/snapshots/"+pending["id"].(string)+"/diff", nil, nil, http.StatusConflict, &p)
	if p["code"] != "snapshot-not-completed" {
		t.Fatalf("problem = %v", p)
	}
}

func bundleBody(t *testing.T, version string) []byte {
	dir := filepath.Join(fakegithubDir(), "IQVO", "warehouse-planning", "system", "2.0.5")
	files := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files[filepath.ToSlash(rel)] = readFile(t, p)
		}
		return err
	})
	b, _ := json.Marshal(map[string]any{"application": "warehouse-planning", "version": version, "files": files})
	return b
}

func TestPushSystemBundle(t *testing.T) {
	a := newAPI(t)
	var r map[string]any
	resp := a.call(http.MethodPost, "/v1/system-bundles", bundleBody(t, "2.0.6"), map[string]string{"Idempotency-Key": "b1"}, http.StatusCreated, &r)
	if r["application"] != "warehouse-planning" || r["version"] != "2.0.6" || len(r["sha256"].(string)) != 64 || resp.Get("Idempotency-Replayed") != "" {
		t.Fatalf("receipt = %v", r)
	}
	resp = a.call(http.MethodPost, "/v1/system-bundles", bundleBody(t, "2.0.6"), map[string]string{"Idempotency-Key": "b1"}, http.StatusCreated, nil)
	if resp.Get("Idempotency-Replayed") != "true" {
		t.Fatal("replay not marked")
	}
	var p map[string]any
	a.call(http.MethodPost, "/v1/system-bundles", bundleBody(t, "2.0.7"), map[string]string{"Idempotency-Key": "b1"}, http.StatusConflict, &p)
	if p["code"] != "idempotency-key-reused" {
		t.Fatalf("problem = %v", p)
	}
	changed := strings.Replace(string(bundleBody(t, "2.0.6")), "capacity", "kapacity", 1)
	a.call(http.MethodPost, "/v1/system-bundles", []byte(changed), nil, http.StatusConflict, &p)
	if p["code"] != "bundle-version-exists" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodPost, "/v1/system-bundles", []byte(`{"application":"x","version":"1","files":{}}`), nil, http.StatusUnprocessableEntity, &p)
	if p["code"] != "invalid-bundle" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodPost, "/v1/system-bundles", []byte(`{"application":`), nil, http.StatusBadRequest, &p)
	a.call(http.MethodPost, "/v1/system-bundles", []byte(`{"unknown":1}`), nil, http.StatusBadRequest, &p)
	a.call(http.MethodPost, "/v1/system-bundles", []byte(`{}`), map[string]string{"Idempotency-Key": "é"}, http.StatusBadRequest, nil)
	// the pushed 2.0.6 outranks the GitHub 2.0.5 at the next import
	a.importNow()
	var app map[string]any
	a.call(http.MethodGet, "/v1/systems/warehouse-planning", nil, nil, http.StatusOK, &app)
	if app["standard"].(map[string]any)["bundleVersion"] != "2.0.6" {
		t.Fatalf("standard = %v", app["standard"])
	}
}
