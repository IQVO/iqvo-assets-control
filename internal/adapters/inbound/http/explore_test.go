package http_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// ADR 0015: the explorer reads over the fixture fleet, validated against apis/openapi.yaml.

type briefingDoc struct {
	Snapshot    string           `json:"snapshot"`
	Subject     map[string]any   `json:"subject"`
	Summary     string           `json:"summary"`
	Downstream  []map[string]any `json:"downstream"`
	Suggestions []struct {
		Skill     string         `json:"skill"`
		Arguments map[string]any `json:"arguments"`
	} `json:"suggestions"`
}

func TestBriefingOfResources(t *testing.T) {
	a := newAPI(t)
	id := a.importNow()
	var b briefingDoc
	h := a.call(http.MethodGet, "/v1/resources/system/product-master/briefing?snapshot="+id, nil, nil, http.StatusOK, &b)
	if b.Snapshot != id || b.Subject["id"] != "product-master" || !strings.Contains(b.Summary, "Product Master") ||
		len(b.Downstream) == 0 || len(b.Suggestions) == 0 {
		t.Fatalf("briefing = %+v", b)
	}
	if h.Get("ETag") == "" || h.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("headers = %v", h)
	}
	for _, path := range []string{"/v1/resources/message/" + url.PathEscape(created) + "/briefing",
		"/v1/resources/event/" + url.PathEscape(created) + "/briefing", "/v1/resources/domain/wms/briefing",
		"/v1/resources/owner/claudioed/briefing", "/v1/resources/service/product-master/briefing",
		"/v1/resources/channel/warehouse.product-master.events/briefing", "/v1/resources/container/warehouse-planning-agents/briefing"} {
		t.Run(path, func(t *testing.T) { a.with(t).call(http.MethodGet, path, nil, nil, http.StatusOK, nil) })
	}
}

func TestConnectionPaths(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var p struct {
		Connected, Direct bool
		Paths             []struct {
			Kind   string `json:"kind"`
			Length int    `json:"length"`
			Hops   []struct {
				From, To  map[string]any
				Direction string
			} `json:"hops"`
		} `json:"paths"`
		Summary string `json:"summary"`
	}
	a.call(http.MethodGet, "/v1/paths?from=system:pick-face-replenishment&to=system:product-master", nil, nil, http.StatusOK, &p)
	if !p.Connected || p.Direct || len(p.Paths) == 0 || p.Paths[0].Length != 2 || p.Paths[0].Kind != "dependency" ||
		!strings.Contains(p.Summary, "A dependency chain of 2 hops") {
		t.Fatalf("paths = %+v", p)
	}
	if h := p.Paths[0].Hops[1]; h.To["id"] != "product-master" || h.Direction != "depends-on" {
		t.Fatalf("hop = %+v", h)
	}
	a.call(http.MethodGet, "/v1/paths?from=system:slotting-optimization&to="+url.QueryEscape("event:"+created)+"&maxHops=1", nil,
		nil, http.StatusOK, &p)
	if !p.Direct {
		t.Fatalf("direct = %+v", p)
	}
}

func TestIntegrationOptionsOfASystem(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var o struct {
		Provider        map[string]any   `json:"provider"`
		Existing        map[string]any   `json:"existing"`
		Events          []map[string]any `json:"events"`
		Recommendations []string         `json:"recommendations"`
	}
	a.call(http.MethodGet, "/v1/systems/product-master/integration-options?consumer=slotting-optimization", nil, nil, http.StatusOK, &o)
	if o.Provider["id"] != "product-master" || o.Existing == nil || len(o.Events) == 0 || len(o.Recommendations) == 0 {
		t.Fatalf("options = %+v", o)
	}
	a.call(http.MethodGet, "/v1/systems/product-master/integration-options", nil, nil, http.StatusOK, nil)
}

func TestExplorerProblems(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	cases := map[string]string{
		"/v1/resources/system/nope/briefing":                                     "system-not-found",
		"/v1/resources/message/nope/briefing":                                    "message-not-found",
		"/v1/resources/galaxy/x/briefing":                                        "invalid-parameter",
		"/v1/resources/system/product-master/briefing?snapshot=nope":             "snapshot-not-found",
		"/v1/paths?from=system:nope&to=system:product-master":                    "system-not-found",
		"/v1/paths?from=domain:wms&to=system:product-master":                     "invalid-parameter",
		"/v1/paths?from=product-master&to=system:product-master":                 "invalid-parameter",
		"/v1/paths?from=system:checkout&to=system:product-master&maxHops=7":      "invalid-parameter",
		"/v1/paths?from=system:checkout&to=system:product-master&maxHops=x":      "invalid-parameter",
		"/v1/systems/nope/integration-options":                                   "system-not-found",
		"/v1/systems/product-master/integration-options?consumer=nope":           "system-not-found",
		"/v1/systems/product-master/integration-options?consumer=":               "invalid-parameter",
		"/v1/systems/product-master/integration-options?consumer=product-master": "invalid-parameter",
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
