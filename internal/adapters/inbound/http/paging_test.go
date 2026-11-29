package http_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Pagination, caching, strict validation and links (ADR 0006), all within the contract.

func walk(t *testing.T, a *api, first string) (all []string, pages int) {
	t.Helper()
	next := first
	for next != "" {
		var l itemList
		h := a.call(http.MethodGet, next, nil, nil, http.StatusOK, &l)
		pages++
		all = append(all, ids(l.Items)...)
		if l.Page == nil || l.Page.Self != next {
			t.Fatalf("page of %s = %+v", next, l.Page)
		}
		if (l.NextCursor == "") != (l.Page.Next == "") || (l.Page.Next == "") != (h.Get("Link") == "") {
			t.Fatalf("next of %s: cursor %q, page %q, Link %q", next, l.NextCursor, l.Page.Next, h.Get("Link"))
		}
		if l.Page.Next != "" && h.Get("Link") != "<"+l.Page.Next+`>; rel="next"` {
			t.Fatalf("Link = %q", h.Get("Link"))
		}
		next = l.Page.Next
	}
	return all, pages
}

func TestPaginationIsOptInAndWalksTheWholeCollection(t *testing.T) {
	a := newAPI(t)
	id := a.importNow()
	for _, c := range []string{"/v1/messages?kind=event", "/v1/systems", "/v1/services", "/v1/domains", "/v1/channels",
		"/v1/flows", "/v1/entities", "/v1/owners", "/v1/findings", "/v1/systems/warehouse-planning/findings",
		"/v1/messages/" + url.PathEscape(created) + "/relationships"} {
		t.Run(c, func(t *testing.T) {
			b := a.with(t)
			var whole itemList
			b.call(http.MethodGet, c, nil, nil, http.StatusOK, &whole)
			if whole.Page != nil || whole.NextCursor != "" {
				t.Fatalf("an unpaged list carries a page: %+v", whole.Page)
			}
			sep := "?"
			if strings.Contains(c, "?") {
				sep = "&"
			}
			got, pages := walk(t, b, c+sep+"limit=3")
			if strings.Join(got, ",") != strings.Join(ids(whole.Items), ",") || pages != (len(whole.Items)+2)/3+boolInt(len(whole.Items) == 0) {
				t.Fatalf("pages %d of %d items: %v vs %v", pages, len(whole.Items), got, ids(whole.Items))
			}
		})
	}
	var l itemList
	a.call(http.MethodGet, "/v1/systems?limit=2", nil, nil, http.StatusOK, &l)
	if !strings.Contains(l.Page.Next, "snapshot="+id) || !strings.Contains(l.Page.Next, "limit=2") {
		t.Fatalf("the next link pins the snapshot: %q", l.Page.Next)
	}
	// a cursor alone pages by 100
	var more itemList
	a.call(http.MethodGet, "/v1/messages?cursor="+l.NextCursor, nil, nil, http.StatusBadRequest, nil) // another collection's cursor
	a.call(http.MethodGet, "/v1/systems?cursor="+l.NextCursor, nil, nil, http.StatusOK, &more)
	if more.Page.Limit != 100 || ids(more.Items)[0] == ids(l.Items)[0] {
		t.Fatalf("cursor-only page = %+v", more.Page)
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestSnapshotHistoryPages(t *testing.T) {
	a := newAPI(t)
	first := a.importNow()
	second := a.importNow()
	var l itemList
	a.call(http.MethodGet, "/v1/snapshots?limit=1", nil, nil, http.StatusOK, &l)
	if strings.Join(ids(l.Items), ",") != second || l.Items[0]["self"] != "/v1/snapshots/"+second || l.NextCursor == "" {
		t.Fatalf("first page = %+v", l)
	}
	got, _ := walk(t, a, "/v1/snapshots?limit=1")
	if strings.Join(got, ",") != second+","+first {
		t.Fatalf("history = %v", got)
	}
}

func TestInvalidCursorsAndLimits(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var l itemList
	a.call(http.MethodGet, "/v1/systems?limit=1", nil, nil, http.StatusOK, &l)
	other := a.importNow()
	cases := map[string]string{
		"/v1/systems?limit=0": "limit", "/v1/systems?limit=501": "limit", "/v1/systems?limit=x": "limit",
		"/v1/systems?cursor=%25%25": "cursor", "/v1/systems?cursor=bm90LWpzb24": "cursor",
		"/v1/systems?cursor=" + strings.Repeat("a", 1025): "cursor",
		// a cursor of the first snapshot against the newest
		"/v1/systems?snapshot=" + other + "&cursor=" + l.NextCursor: "cursor",
		"/v1/snapshots?cursor=" + l.NextCursor:                      "cursor",
	}
	for path, param := range cases {
		t.Run(path, func(t *testing.T) {
			var p map[string]any
			a.with(t).call(http.MethodGet, path, nil, nil, http.StatusBadRequest, &p)
			if p["code"] != "invalid-parameter" || p["parameter"] != param {
				t.Fatalf("problem = %v", p)
			}
		})
	}
}

func TestStrictQueryValidation(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	cases := map[string]string{
		"/v1/systems?scope=bogus": "scope", "/v1/services?kind=bogus": "kind", "/v1/messages?kind=bogus": "kind",
		"/v1/findings?severity=bogus": "severity", "/v1/graph?types=system,bogus": "types",
		"/v1/graph?provenance=bogus": "provenance", "/v1/graph?streams=bogus": "streams", "/v1/graph?focus=nocolon": "focus",
		"/v1/graph?depth=0": "depth", "/v1/graph?depth=4": "depth", "/v1/impact?target=system:product-master&depth=0": "depth",
		"/v1/impact?target=system:product-master&depth=7": "depth", "/v1/systems/product-master/impact?depth=9": "depth",
		"/v1/resources/galaxy/x": "type", "/v1/domains/wms/systems?scope=bogus": "scope",
		"/v1/systems/product-master/services?kind=bogus": "kind", "/v1/channels/warehouse.product-master.events/messages?kind=bogus": "kind",
		"/v1/systems/product-master/findings?severity=bogus": "severity",
	}
	for path, param := range cases {
		t.Run(path, func(t *testing.T) {
			var p map[string]any
			a.with(t).call(http.MethodGet, path, nil, nil, http.StatusBadRequest, &p)
			if p["code"] != "invalid-parameter" || p["parameter"] != param || !strings.HasPrefix(p["detail"].(string), param+": ") {
				t.Fatalf("problem = %v", p)
			}
		})
	}
}

func TestETagsAndCacheControl(t *testing.T) {
	a := newAPI(t)
	id := a.importNow()
	h := a.call(http.MethodGet, "/v1/systems", nil, nil, http.StatusOK, nil)
	etag := h.Get("ETag")
	if len(etag) != 34 || h.Get("Cache-Control") != "no-cache" || h.Get("Vary") != "Accept" {
		t.Fatalf("headers = %v", h)
	}
	for _, inm := range []string{etag, "W/" + etag, `"other", ` + etag, "*"} {
		h = a.call(http.MethodGet, "/v1/systems", nil, map[string]string{"If-None-Match": inm}, http.StatusNotModified, nil)
		if h.Get("ETag") != etag || h.Get("Content-Type") != "" {
			t.Fatalf("304 headers = %v", h)
		}
	}
	a.call(http.MethodGet, "/v1/systems", nil, map[string]string{"If-None-Match": `"stale"`}, http.StatusOK, nil)
	h = a.call(http.MethodGet, "/v1/systems?snapshot="+id, nil, nil, http.StatusOK, nil)
	if h.Get("Cache-Control") != "public, max-age=31536000, immutable" || h.Get("ETag") != etag {
		t.Fatalf("pinned headers = %v (the same body has the same tag)", h)
	}
	if other := a.call(http.MethodGet, "/v1/systems?q=product", nil, nil, http.StatusOK, nil).Get("ETag"); other == etag {
		t.Fatal("another body shares the tag")
	}
	for _, p := range []string{"/v1/snapshots", "/v1/snapshots/" + id, "/v1/snapshots/" + id + "/diff?against=" + id} {
		if h = a.call(http.MethodGet, p+qs(p, "snapshot="+id), nil, nil, http.StatusOK, nil); h.Get("Cache-Control") != "no-cache" || h.Get("ETag") == "" {
			t.Fatalf("%s headers = %v", p, h)
		}
	}
	if h = a.call(http.MethodGet, "/v1/systems/nope", nil, nil, http.StatusNotFound, nil); h.Get("ETag") != "" {
		t.Fatal("a problem carries no validator")
	}
}

func qs(path, kv string) string {
	if strings.Contains(path, "?") {
		return "&" + kv
	}
	return "?" + kv
}

func TestLinksCarryTheGatewayPrefix(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	prefix := map[string]string{"X-Forwarded-Prefix": "/api/iqvo-assets-control"}
	var snap map[string]any
	h := a.call(http.MethodPost, "/v1/snapshots", nil, prefix, http.StatusAccepted, &snap)
	if h.Get("Location") != "/api/iqvo-assets-control/v1/snapshots/"+snap["id"].(string) {
		t.Fatalf("Location = %q", h.Get("Location"))
	}
	var l itemList
	a.call(http.MethodGet, "/v1/systems?limit=1", nil, prefix, http.StatusOK, &l)
	if l.Items[0]["self"] != "/api/iqvo-assets-control/v1/systems/"+ids(l.Items)[0] ||
		!strings.HasPrefix(l.Page.Next, "/api/iqvo-assets-control/v1/systems?") || l.Page.Self != "/api/iqvo-assets-control/v1/systems?limit=1" {
		t.Fatalf("links = %v %+v", l.Items[0]["self"], l.Page)
	}
	h = a.call(http.MethodGet, "/v1/context-map?system=product-master", nil, prefix, http.StatusOK, nil)
	if h.Get("Link") != `</api/iqvo-assets-control/v1/systems/product-master/context-map>; rel="successor-version"` {
		t.Fatalf("Link = %q", h.Get("Link"))
	}
	for _, bad := range []string{"api", "/a b", "/x;Set-Cookie: y", "//evil.example", "/a/../b?"} {
		l = itemList{}
		a.call(http.MethodGet, "/v1/systems?limit=1", nil, map[string]string{"X-Forwarded-Prefix": bad}, http.StatusOK, &l)
		if l.Items[0]["self"] != "/v1/systems/"+ids(l.Items)[0] {
			t.Fatalf("prefix %q was echoed: %v", bad, l.Items[0]["self"])
		}
	}
}
