package http_test

import (
	"net/http"
	"strings"
	"testing"
)

// ADR 0009: the containers of the fixture's warehouse-planning chart (rendered with the fixture
// platform values) and the 301 of its former per-interface service ids.

func TestTheContainersOfARenderedChart(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var l struct {
		Items []map[string]any `json:"items"`
	}
	a.call(http.MethodGet, "/v1/services/warehouse-planning/containers", nil, nil, http.StatusOK, &l)
	got := []string{}
	for _, c := range l.Items {
		got = append(got, c["id"].(string)+":"+c["kind"].(string))
	}
	if strings.Join(got, ",") != "warehouse-planning:application,warehouse-planning-agents:agent,warehouse-planning-analytics-db:database,"+
		"warehouse-planning-db:database,warehouse-planning-projector:worker" {
		t.Fatalf("containers = %v", got)
	}
	if l.Items[1]["self"] != "/v1/containers/warehouse-planning-agents" {
		t.Fatalf("self = %v", l.Items[1]["self"])
	}
	var c map[string]any
	a.call(http.MethodGet, "/v1/containers/warehouse-planning-agents", nil, nil, http.StatusOK, &c)
	if serves := c["serves"].([]any); len(serves) != 2 || serves[0] != "warehouse-planning-a2a" || c["image"] != "warehouse/warehouse-planning" {
		t.Fatalf("agents = %v", c)
	}
	var il struct {
		Service map[string]any   `json:"service"`
		Items   []map[string]any `json:"items"`
	}
	a.call(http.MethodGet, "/v1/services/warehouse-planning/interfaces", nil, nil, http.StatusOK, &il)
	if il.Service["id"] != "warehouse-planning" || len(il.Items) != 4 || il.Items[1]["servedBy"].([]any)[0] != "warehouse-planning" {
		t.Fatalf("interfaces = %v", il)
	}
	var p map[string]any
	a.call(http.MethodGet, "/v1/containers/nope", nil, nil, http.StatusNotFound, &p)
	if p["code"] != "container-not-found" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodGet, "/v1/containers?kind=pod", nil, nil, http.StatusBadRequest, &p)
	if p["parameter"] != "kind" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodGet, "/v1/services/nope/interfaces", nil, nil, http.StatusNotFound, nil)
	a.call(http.MethodGet, "/v1/services/warehouse-planning/interfaces?limit=0", nil, nil, http.StatusBadRequest, nil)
	var findings struct {
		Items []map[string]any `json:"items"`
	}
	a.call(http.MethodGet, "/v1/findings?code=CHART_RENDER_FAILED", nil, nil, http.StatusOK, &findings)
	if len(findings.Items) != 1 || !strings.Contains(findings.Items[0]["message"].(string), "charts/slotting-optimization") {
		t.Fatalf("render findings = %v", findings.Items)
	}
}

func TestAFormerPerInterfaceServiceIDMovesToItsService(t *testing.T) {
	a := newAPI(t)
	id := a.importNow()
	cases := map[string]string{
		"/v1/services/warehouse-planning-mcp":                          "/v1/services/warehouse-planning",
		"/v1/services/product-master-api/relationships?limit=5":        "/v1/services/product-master/relationships?limit=5",
		"/v1/services/product-master-api/impact?snapshot=" + id:        "/v1/services/product-master/impact?snapshot=" + id,
		"/v1/services/warehouse-planning-a2a/containers?kind=database": "/v1/services/warehouse-planning/containers?kind=database",
		"/v1/services/warehouse-planning-api/interfaces":               "/v1/services/warehouse-planning/interfaces",
	}
	for from, to := range cases {
		h := a.call(http.MethodGet, from, nil, nil, http.StatusMovedPermanently, nil)
		if h.Get("Location") != to || h.Get("Deprecation") != "@1795910400" || h.Get("Sunset") != "Tue, 01 Jun 2027 00:00:00 GMT" ||
			h.Get("Link") != "<"+to+`>; rel="successor-version"` {
			t.Fatalf("%s: %v", from, h)
		}
	}
	h := a.call(http.MethodGet, "/v1/services/warehouse-planning-mcp", nil, map[string]string{"X-Forwarded-Prefix": "/api/iqvo-assets-control"},
		http.StatusMovedPermanently, nil)
	if h.Get("Location") != "/api/iqvo-assets-control/v1/services/warehouse-planning" {
		t.Fatalf("behind the gateway: %v", h)
	}
	a.call(http.MethodGet, "/v1/services/warehouse-planning", nil, nil, http.StatusOK, nil)
	a.call(http.MethodGet, "/v1/services/warehouse-planning-mcp?snapshot=nope", nil, nil, http.StatusNotFound, nil)
}
