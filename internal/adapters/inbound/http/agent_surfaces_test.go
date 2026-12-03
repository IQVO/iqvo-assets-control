package http_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// ADR 0010: the agent surfaces of the fixture's warehouse-planning bundle (13 MCP tools and 2 A2A
// skills, each declaring its authority) as first-class read-only resources.

type surfaceList struct {
	Items []map[string]any `json:"items"`
	Page  map[string]any   `json:"page"`
	Next  string           `json:"nextCursor"`
}

func surfaceIDs(l surfaceList) []string {
	var ids []string
	for _, s := range l.Items {
		ids = append(ids, s["id"].(string))
	}
	return ids
}

func surfacesByID(t *testing.T) map[string]map[string]any {
	t.Helper()
	a := newAPI(t)
	a.importNow()
	var l surfaceList
	a.call(http.MethodGet, "/v1/agent-surfaces", nil, nil, http.StatusOK, &l)
	if len(l.Items) != 15 {
		t.Fatalf("agent surfaces = %d, want the 13 tools and 2 skills of warehouse-planning: %v", len(l.Items), surfaceIDs(l))
	}
	byID := map[string]map[string]any{}
	for _, s := range l.Items {
		byID[s["id"].(string)] = s
	}
	return byID
}

func TestAnMCPToolIsListedWithItsAuthorityAndEndpoint(t *testing.T) {
	byID := surfacesByID(t)
	tool := byID["warehouse-planning:mcp-tool:get_capacity_plan"]
	if tool == nil || tool["authority"] != "L1" || tool["kind"] != "mcp-tool" || tool["release"] != "2.0.5" ||
		tool["self"] != "/v1/agent-surfaces/warehouse-planning:mcp-tool:get_capacity_plan" ||
		tool["endpoint"] != "http://localhost:8010/api/mcp/warehouse-planning" || tool["interface"] != "warehouse-planning-mcp" {
		t.Fatalf("tool = %v", tool)
	}
	if w := byID["warehouse-planning:mcp-tool:create_capacity_plan"]; w == nil || w["authority"] != "L3" {
		t.Fatalf("write tool = %v", w)
	}
}

func TestAnA2ASkillIsListedWithTheLevelOfItsTag(t *testing.T) {
	byID := surfacesByID(t)
	skill := byID["warehouse-planning:a2a-skill:evaluate_capacity_plan"]
	if skill == nil || skill["authority"] != "L3" || skill["kind"] != "a2a-skill" || skill["endpoint"] == "" {
		t.Fatalf("skill = %v", skill)
	}
	if byID["warehouse-planning:a2a-skill:path_capacity"]["authority"] != "L1" {
		t.Fatalf("skill tags carry the level: %v", byID["warehouse-planning:a2a-skill:path_capacity"])
	}
}

func TestAgentSurfacesFilterAndPageLikeEveryList(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var l surfaceList
	a.call(http.MethodGet, "/v1/agent-surfaces?kind=a2a-skill", nil, nil, http.StatusOK, &l)
	if len(l.Items) != 2 {
		t.Fatalf("skills = %v", surfaceIDs(l))
	}
	a.call(http.MethodGet, "/v1/agent-surfaces?authority=L3&kind=mcp-tool", nil, nil, http.StatusOK, &l)
	if len(l.Items) != 5 {
		t.Fatalf("L3 tools = %v", surfaceIDs(l))
	}
	a.call(http.MethodGet, "/v1/agent-surfaces?system=warehouse-planning&q=PUBLISH_capacity", nil, nil, http.StatusOK, &l)
	if got := strings.Join(surfaceIDs(l), ","); got != "warehouse-planning:mcp-tool:publish_capacity_plan" {
		t.Fatalf("q = %s", got)
	}
	a.call(http.MethodGet, "/v1/agent-surfaces?system=nope", nil, nil, http.StatusOK, &l)
	if len(l.Items) != 0 {
		t.Fatalf("an unknown system filters to nothing: %v", surfaceIDs(l))
	}

	var all, walked []string
	a.call(http.MethodGet, "/v1/agent-surfaces", nil, nil, http.StatusOK, &l)
	all = surfaceIDs(l)
	path := "/v1/agent-surfaces?limit=6"
	for pages := 0; path != ""; pages++ {
		if pages > 5 {
			t.Fatal("the walk does not end")
		}
		l = surfaceList{} // a decode keeps what the page does not carry
		h := a.call(http.MethodGet, path, nil, nil, http.StatusOK, &l)
		walked = append(walked, surfaceIDs(l)...)
		path = ""
		if l.Next != "" {
			path = "/v1/agent-surfaces?limit=6&cursor=" + url.QueryEscape(l.Next)
			if !strings.Contains(h.Get("Link"), `rel="next"`) {
				t.Fatalf("Link = %q", h.Get("Link"))
			}
		}
	}
	if strings.Join(walked, ",") != strings.Join(all, ",") {
		t.Fatalf("a paged walk reads the same items in the same order:\n%v\n%v", walked, all)
	}
}

func TestOneAgentSurfaceAndItsProblems(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var s map[string]any
	a.call(http.MethodGet, "/v1/agent-surfaces/warehouse-planning:mcp-tool:publish_capacity_plan", nil, nil, http.StatusOK, &s)
	if s["name"] != "publish_capacity_plan" || s["authority"] != "L3" || s["system"].(map[string]any)["id"] != "warehouse-planning" {
		t.Fatalf("surface = %v", s)
	}
	if ev := s["evidence"].([]any); len(ev) != 1 || !strings.HasSuffix(ev[0].(map[string]any)["path"].(string), "system/2.0.5/mcp/primitives.json") {
		t.Fatalf("evidence = %v", s["evidence"])
	}
	one := "/v1/agent-surfaces/warehouse-planning:mcp-tool:publish_capacity_plan"
	etag := a.call(http.MethodGet, one, nil, nil, http.StatusOK, nil).Get("ETag")
	if etag == "" {
		t.Fatal("a strong ETag on every GET")
	}
	a.call(http.MethodGet, one, nil, map[string]string{"If-None-Match": etag}, http.StatusNotModified, nil)

	var p map[string]any
	a.call(http.MethodGet, "/v1/agent-surfaces/nope", nil, nil, http.StatusNotFound, &p)
	if p["code"] != "agent-surface-not-found" || p["type"] != "https://errors.iqvo-assets-control.iqvo.dev/agent-surface-not-found" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodGet, "/v1/agent-surfaces?kind=tool", nil, nil, http.StatusBadRequest, &p)
	if p["code"] != "invalid-parameter" || p["parameter"] != "kind" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodGet, "/v1/agent-surfaces?authority=L9", nil, nil, http.StatusBadRequest, &p)
	if p["parameter"] != "authority" {
		t.Fatalf("problem = %v", p)
	}
	a.call(http.MethodGet, "/v1/agent-surfaces?limit=0", nil, nil, http.StatusBadRequest, nil)
	a.call(http.MethodGet, "/v1/agent-surfaces?snapshot=nope", nil, nil, http.StatusNotFound, &p)
	if p["code"] != "snapshot-not-found" {
		t.Fatalf("problem = %v", p)
	}
}
