package mcp_test

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0010 (AC-M1): find_capability and list_agent_surfaces, over the fixture fleet's
// warehouse-planning bundle (13 MCP tools and 2 A2A skills, each declaring its authority).

type capabilities struct {
	Snapshot struct {
		ID string `json:"id"`
	} `json:"snapshot"`
	Total int                  `json:"total"`
	Items []fleet.AgentSurface `json:"items"`
}

func surfaceIDs(items []fleet.AgentSurface) []string {
	return ids(items, func(s fleet.AgentSurface) string { return s.ID })
}

func TestFindCapabilityAnswersWhoCanDoItAtWhatAuthority(t *testing.T) {
	h := newHarness(t)
	var got capabilities
	h.structured("find_capability", `{"q":"which agent can publish a capacity plan"}`, &got)
	if got.Snapshot.ID != h.world.snapshot || got.Total == 0 || len(got.Items) == 0 {
		t.Fatalf("answer = %+v", got)
	}
	top := got.Items[0]
	if top.ID != "warehouse-planning:mcp-tool:publish_capacity_plan" || top.Authority != "L3" || top.System.ID != "warehouse-planning" ||
		top.Endpoint != "http://localhost:8010/api/mcp/warehouse-planning" || top.Release != "2.0.5" {
		t.Fatalf("best match = %+v", top)
	}
	var again capabilities
	h.structured("find_capability", `{"q":"which agent can publish a capacity plan"}`, &again)
	if strings.Join(surfaceIDs(again.Items), ",") != strings.Join(surfaceIDs(got.Items), ",") {
		t.Fatal("the same question must rank the same way")
	}
}

func TestFindCapabilityFiltersByKindAndMaxAuthority(t *testing.T) {
	h := newHarness(t)
	var skills capabilities
	h.structured("find_capability", `{"q":"capacity plan","kind":"a2a-skill"}`, &skills)
	if len(skills.Items) != 2 {
		t.Fatalf("skills = %v", surfaceIDs(skills.Items))
	}
	for _, s := range skills.Items {
		if s.Kind != fleet.SurfaceA2ASkill {
			t.Fatalf("kind filter leaked %s", s.ID)
		}
	}
	var reads capabilities
	h.structured("find_capability", `{"q":"capacity plan","max_authority":"L1"}`, &reads)
	if len(reads.Items) == 0 {
		t.Fatal("expected the read tools")
	}
	for _, s := range reads.Items {
		if s.Authority != "L1" {
			t.Fatalf("max_authority L1 leaked %s (%s)", s.ID, s.Authority)
		}
	}
	var all capabilities
	h.structured("find_capability", `{"q":"capacity plan"}`, &all)
	if all.Total <= reads.Total {
		t.Fatalf("the writes are found without a ceiling: %d vs %d", all.Total, reads.Total)
	}
	var limited capabilities
	h.structured("find_capability", `{"q":"capacity plan","limit":2}`, &limited)
	if len(limited.Items) != 2 || limited.Total != all.Total {
		t.Fatalf("limit keeps the total: %d items of %d (want 2 of %d)", len(limited.Items), limited.Total, all.Total)
	}
	var none capabilities
	h.structured("find_capability", `{"q":"teleport pallets"}`, &none)
	if none.Total != 0 || none.Items == nil || len(none.Items) != 0 {
		t.Fatalf("no match is an empty list: %+v", none)
	}
}

func TestFindCapabilityRefusesBadArguments(t *testing.T) {
	h := newHarness(t)
	for args, want := range map[string]string{
		`{}`:                                       "q",
		`{"q":"  "}`:                               "invalid-parameter: q",
		`{"q":"a\u0000b"}`:                         "invalid-parameter: q",
		`{"q":"plan","kind":"tool"}`:               "invalid-parameter: kind",
		`{"q":"plan","max_authority":"L9"}`:        "invalid-parameter: max_authority",
		`{"q":"plan","max_authority":"unknown"}`:   "invalid-parameter: max_authority",
		`{"q":"plan","limit":-1}`:                  "invalid-parameter: limit",
		`{"q":"plan","limit":101}`:                 "invalid-parameter: limit",
		`{"q":"plan","snapshot":"nope"}`:           "snapshot-not-found",
		`{"q":"` + strings.Repeat("x", 600) + `"}`: "invalid-parameter: q",
	} {
		text := h.failure("find_capability", args)
		if want != "" && !strings.Contains(text, want) {
			t.Errorf("find_capability %.60s: %q, want it to hold %q", args, text, want)
		}
	}
}

func TestListAgentSurfacesFiltersByContextKindAndAuthority(t *testing.T) {
	h := newHarness(t)
	var all list[fleet.AgentSurface]
	h.structured("list_agent_surfaces", `{}`, &all)
	if len(all.Items) != 15 {
		t.Fatalf("surfaces = %v", surfaceIDs(all.Items))
	}
	var ctx list[fleet.AgentSurface]
	h.structured("list_agent_surfaces", `{"context":"warehouse-planning","kind":"mcp-tool","authority":"L3"}`, &ctx)
	if len(ctx.Items) != 5 {
		t.Fatalf("L3 tools of warehouse-planning = %v", surfaceIDs(ctx.Items))
	}
	for _, s := range ctx.Items {
		if s.System.ID != "warehouse-planning" || s.Kind != fleet.SurfaceMCPTool || s.Authority != fleet.AuthorityL3 {
			t.Fatalf("filters leaked %+v", s)
		}
	}
	var skills list[fleet.AgentSurface]
	h.structured("list_agent_surfaces", `{"kind":"a2a-skill"}`, &skills)
	if got := strings.Join(surfaceIDs(skills.Items), ","); got != "warehouse-planning:a2a-skill:evaluate_capacity_plan,warehouse-planning:a2a-skill:path_capacity" {
		t.Fatalf("skills = %s", got)
	}
	var unknown list[fleet.AgentSurface]
	h.structured("list_agent_surfaces", `{"authority":"unknown"}`, &unknown)
	if len(unknown.Items) != 0 {
		t.Fatalf("every fixture surface declares its level: %v", surfaceIDs(unknown.Items))
	}
}

func TestListAgentSurfacesPagesLikeEveryList(t *testing.T) {
	h := newHarness(t)
	var page struct {
		Items      []fleet.AgentSurface `json:"items"`
		NextCursor string               `json:"nextCursor"`
	}
	h.structured("list_agent_surfaces", `{"limit":10}`, &page)
	if len(page.Items) != 10 || page.NextCursor == "" {
		t.Fatalf("first page = %d items, cursor %q", len(page.Items), page.NextCursor)
	}
	first := surfaceIDs(page.Items)
	var rest struct {
		Items      []fleet.AgentSurface `json:"items"`
		NextCursor string               `json:"nextCursor"`
	}
	h.structured("list_agent_surfaces", `{"limit":10,"cursor":"`+page.NextCursor+`"}`, &rest)
	if len(rest.Items) != 5 || rest.NextCursor != "" || rest.Items[0].ID == first[0] {
		t.Fatalf("second page = %v cursor %q", surfaceIDs(rest.Items), rest.NextCursor)
	}
}

func TestListAgentSurfacesRefusesWhatItCannotAnswer(t *testing.T) {
	h := newHarness(t)
	for args, want := range map[string]string{
		`{"context":"nope"}`:     "system-not-found",
		`{"kind":"tool"}`:        "invalid-parameter: kind",
		`{"authority":"L9"}`:     "invalid-parameter: authority",
		`{"limit":501}`:          "invalid-parameter: limit",
		`{"cursor":"garbage"}`:   "invalid-parameter: cursor",
		`{"context":"a\u0007b"}`: "invalid-parameter: context",
		`{"snapshot":"nope"}`:    "snapshot-not-found",
	} {
		if text := h.failure("list_agent_surfaces", args); !strings.Contains(text, want) {
			t.Errorf("list_agent_surfaces %s: %q, want it to hold %q", args, text, want)
		}
	}
}
