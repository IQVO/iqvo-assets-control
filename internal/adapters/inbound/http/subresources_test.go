package http_test

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The sub-resources of ADR 0006: every one answers within the contract, scoped to its parent, and
// an unknown parent is <resource>-not-found (never an empty list).

type itemList struct {
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"nextCursor"`
	Page       *struct {
		Self  string `json:"self"`
		Limit int    `json:"limit"`
		Next  string `json:"next"`
	} `json:"page"`
	Message map[string]any `json:"message"`
}

func ids(items []map[string]any) []string {
	out := []string{}
	for _, it := range items {
		if id, ok := it["id"].(string); ok {
			out = append(out, id)
		} else if v, ok := it["version"].(string); ok {
			out = append(out, v)
		}
	}
	return out
}

func TestSystemSubCollections(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	l := list(a, "/v1/systems/product-master/services")
	if got := ids(l.Items); strings.Join(got, ",") != "product-master,product-master-api" || l.Items[1]["self"] != "/v1/services/product-master-api" {
		t.Fatalf("services = %v %v", got, l.Items)
	}
	l = list(a, "/v1/systems/product-master/services?kind=api")
	if got := ids(l.Items); strings.Join(got, ",") != "product-master-api" {
		t.Fatalf("api services = %v", got)
	}
	l = list(a, "/v1/domains/wms/systems?scope=internal")
	systemSubCollections(t, a, l)
}

func systemSubCollections(t *testing.T, a *api, l itemList) {
	t.Helper()
	if !slices.Contains(ids(l.Items), "product-master") || l.Items[0]["self"] != "/v1/systems/"+ids(l.Items)[0] {
		t.Fatalf("wms systems = %v", ids(l.Items))
	}
	l = list(a, "/v1/systems/warehouse-planning/findings?severity=warning")
	for _, f := range l.Items {
		if f["system"].(map[string]any)["id"] != "warehouse-planning" || f["severity"] != "warning" {
			t.Fatalf("finding = %v", f)
		}
	}
	if len(l.Items) == 0 {
		t.Fatal("warehouse-planning has warnings in the fixture fleet")
	}
	ownedBy(t, a, "claudioed")
}

func TestMessageAndChannelSubCollections(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	ev := url.PathEscape(created)
	l := list(a, "/v1/messages/"+ev+"/versions")
	if strings.Join(ids(l.Items), ",") != "1.0.0,1.1.0" || l.Message["id"] != created || l.Items[1]["latest"] != true ||
		l.Items[0]["self"] != "/v1/messages/"+ev+"?version=1.0.0" {
		t.Fatalf("versions = %v %v", l.Items, l.Message)
	}
	l = list(a, "/v1/messages/product-master-ProductClassified/producers")
	if strings.Join(ids(l.Items), ",") != "product-master" || l.Items[0]["self"] != "/v1/services/product-master" {
		t.Fatalf("producers = %v", l.Items)
	}
	l = list(a, "/v1/messages/"+ev+"/consumers")
	if !slices.Contains(ids(l.Items), "slotting-optimization") {
		t.Fatalf("consumers = %v", l.Items)
	}
	l = list(a, "/v1/channels/warehouse.product-master.events/messages?kind=event")
	if !slices.Contains(ids(l.Items), created) || l.Items[0]["schema"] != nil {
		t.Fatalf("channel messages = %v", ids(l.Items))
	}
}

// list reads a list into a fresh value (json.Unmarshal merges into reused maps).
func list(a *api, path string) itemList {
	a.t.Helper()
	var l itemList
	a.call(http.MethodGet, path, nil, nil, http.StatusOK, &l)
	return l
}

// ownedBy: /v1/owners/{id}/systems is /v1/systems filtered on the direct owners.
func ownedBy(t *testing.T, a *api, owner string) {
	t.Helper()
	var all, got itemList
	a.call(http.MethodGet, "/v1/systems", nil, nil, http.StatusOK, &all)
	a.call(http.MethodGet, "/v1/owners/"+owner+"/systems", nil, nil, http.StatusOK, &got)
	want := []string{}
	for _, s := range all.Items {
		for _, o := range s["owners"].([]any) {
			if o.(map[string]any)["id"] == owner {
				want = append(want, s["id"].(string))
			}
		}
	}
	if !reflect.DeepEqual(ids(got.Items), want) {
		t.Fatalf("systems of %s = %v, want %v", owner, ids(got.Items), want)
	}
}

// The successors answer exactly what the deprecated RPC-style reads answer.
func TestSuccessorsAnswerWhatTheDeprecatedReadsAnswer(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	ev := url.PathEscape(created)
	pairs := map[string]string{
		"/v1/context-map?system=product-master":                     "/v1/systems/product-master/context-map",
		"/v1/impact?target=system:product-master&depth=2":           "/v1/systems/product-master/impact?depth=2",
		"/v1/impact?target=service:product-master-api":              "/v1/services/product-master-api/impact",
		"/v1/impact?target=" + url.QueryEscape("event:"+created):    "/v1/messages/" + ev + "/impact",
		"/v1/impact?target=channel:warehouse.product-master.events": "/v1/channels/warehouse.product-master.events/impact",
		"/v1/resources/message/" + ev:                               "/v1/messages/" + ev + "/relationships",
		"/v1/resources/system/product-master":                       "/v1/systems/product-master/relationships",
		"/v1/resources/service/product-master-api":                  "/v1/services/product-master-api/relationships",
		"/v1/resources/domain/wms":                                  "/v1/domains/wms/relationships",
		"/v1/resources/channel/warehouse.product-master.events":     "/v1/channels/warehouse.product-master.events/relationships",
		"/v1/resources/entity/product-master.product":               "/v1/entities/product-master.product/relationships",
		"/v1/resources/user/claudioed":                              "/v1/owners/claudioed/relationships",
	}
	for old, successor := range pairs {
		t.Run(successor, func(t *testing.T) {
			b := a.with(t)
			var was, now map[string]any
			h := b.call(http.MethodGet, old, nil, nil, http.StatusOK, &was)
			b.call(http.MethodGet, successor, nil, nil, http.StatusOK, &now)
			if !reflect.DeepEqual(was, now) {
				t.Fatalf("%s answers\n%v\nbut %s answers\n%v", old, was, successor, now)
			}
			if h.Get("Deprecation") != "@1795910400" || h.Get("Sunset") != "Tue, 01 Jun 2027 00:00:00 GMT" {
				t.Fatalf("deprecation headers = %v", h)
			}
			if !strings.HasSuffix(h.Get("Link"), `>; rel="successor-version"`) || !strings.HasPrefix(h.Get("Link"), "</v1/") {
				t.Fatalf("successor link = %q", h.Get("Link"))
			}
		})
	}
	h := a.call(http.MethodGet, "/v1/impact?target=system:product-master&depth=2&snapshot=latest", nil, nil, http.StatusOK, nil)
	if h.Get("Link") != `</v1/systems/product-master/impact?depth=2&snapshot=latest>; rel="successor-version"` {
		t.Fatalf("successor link = %q", h.Get("Link"))
	}
	// a request that names no resource still says it is deprecated, without a successor
	h = a.call(http.MethodGet, "/v1/impact?target=flow:x", nil, nil, http.StatusBadRequest, nil)
	if h.Get("Deprecation") == "" || h.Get("Link") != "" {
		t.Fatalf("headers = %v", h)
	}
	h = a.call(http.MethodGet, "/v1/context-map", nil, nil, http.StatusBadRequest, nil)
	if h.Get("Sunset") == "" || h.Get("Link") != "" {
		t.Fatalf("headers = %v", h)
	}
	if h = a.call(http.MethodGet, "/v1/systems/product-master/impact", nil, nil, http.StatusOK, nil); h.Get("Deprecation") != "" {
		t.Fatal("a successor is not deprecated")
	}
}

func TestUnknownParentsAreNotFound(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	cases := map[string]string{
		"/v1/systems/nope/services": "system-not-found", "/v1/systems/nope/findings": "system-not-found",
		"/v1/systems/nope/context-map": "system-not-found", "/v1/systems/nope/impact": "system-not-found",
		"/v1/systems/nope/relationships": "system-not-found", "/v1/domains/nope/systems": "domain-not-found",
		"/v1/domains/nope/relationships": "domain-not-found", "/v1/owners/nope/systems": "owner-not-found",
		"/v1/owners/nope/relationships": "owner-not-found", "/v1/messages/nope/versions": "message-not-found",
		"/v1/messages/nope/producers": "message-not-found", "/v1/messages/nope/consumers": "message-not-found",
		"/v1/messages/nope/impact": "message-not-found", "/v1/messages/nope/relationships": "message-not-found",
		"/v1/channels/nope/messages": "channel-not-found", "/v1/channels/nope/impact": "channel-not-found",
		"/v1/channels/nope/relationships": "channel-not-found", "/v1/services/nope/impact": "service-not-found",
		"/v1/services/nope/relationships": "service-not-found", "/v1/flows/nope/relationships": "flow-not-found",
		"/v1/entities/nope/relationships": "entity-not-found",
	}
	for path, code := range cases {
		t.Run(path, func(t *testing.T) {
			var p map[string]any
			a.with(t).call(http.MethodGet, path, nil, nil, http.StatusNotFound, &p)
			if p["code"] != code {
				t.Fatalf("problem = %v", p)
			}
		})
	}
}
