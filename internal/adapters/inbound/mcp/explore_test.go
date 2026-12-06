package mcp_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// ADR 0015: get_briefing, find_path and get_integration_options answer exactly what the Reader
// answers REST, and refuse what REST refuses.

func TestGetBriefingEqualsREST(t *testing.T) {
	h := newHarness(t)
	var got usecases.BriefingView
	h.structured("get_briefing", `{"type":"system","id":"product-master"}`, &got)
	want, err := h.world.reader.Briefing(context.Background(), "latest", "system", "product-master")
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary == "" || got.Subject.ID != "product-master" || got.Summary != want.Summary || len(got.Facts) != len(want.Facts) ||
		!reflect.DeepEqual(got.Downstream, want.Downstream) {
		t.Fatalf("get_briefing = %+v\nwant %+v", got, want)
	}
	for args, slug := range map[string]string{`{"type":"galaxy","id":"x"}`: "invalid-parameter", `{"type":"","id":"x"}`: "invalid-parameter",
		`{"type":"system","id":"nope"}`: "system-not-found", `{"type":"system","id":" "}`: "invalid-parameter"} {
		if msg := h.failure("get_briefing", args); !strings.Contains(msg, slug) {
			t.Fatalf("%s = %s, want %s", args, msg, slug)
		}
	}
}

func TestFindPathEqualsREST(t *testing.T) {
	h := newHarness(t)
	var got usecases.PathsView
	h.structured("find_path", `{"from":"system:pick-face-replenishment","to":"system:product-master","max_hops":3}`, &got)
	want, err := h.world.reader.Paths(context.Background(), "latest", "system:pick-face-replenishment", "system:product-master", 3)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Connected || got.Summary != want.Summary || !reflect.DeepEqual(got.Paths, want.Paths) {
		t.Fatalf("find_path = %+v\nwant %+v", got, want)
	}
	for args, slug := range map[string]string{`{"from":"domain:wms","to":"system:product-master"}`: "invalid-parameter",
		`{"from":"system:a","to":"system:b","max_hops":9}`: "invalid-parameter", `{"from":"system:x","to":" "}`: "invalid-parameter",
		`{"from":"system:nope","to":"system:product-master"}`: "system-not-found"} {
		if msg := h.failure("find_path", args); !strings.Contains(msg, slug) {
			t.Fatalf("%s = %s, want %s", args, msg, slug)
		}
	}
}

func TestGetIntegrationOptionsEqualsREST(t *testing.T) {
	h := newHarness(t)
	var got usecases.IntegrationView
	h.structured("get_integration_options", `{"provider":"product-master","consumer":"slotting-optimization"}`, &got)
	want, err := h.world.reader.IntegrationOptions(context.Background(), "latest", "product-master", "slotting-optimization")
	if err != nil {
		t.Fatal(err)
	}
	if got.Existing == nil || !reflect.DeepEqual(got.Recommendations, want.Recommendations) || len(got.Events) != len(want.Events) {
		t.Fatalf("get_integration_options = %+v\nwant %+v", got, want)
	}
	for args, slug := range map[string]string{`{"provider":"nope"}`: "system-not-found", `{"provider":""}`: "invalid-parameter",
		`{"provider":"product-master","consumer":"product-master"}`: "invalid-parameter"} {
		if msg := h.failure("get_integration_options", args); !strings.Contains(msg, slug) {
			t.Fatalf("%s = %s, want %s", args, msg, slug)
		}
	}
}

func TestTheExploreElementPrompt(t *testing.T) {
	session := connect(t, nil)
	res, err := session.GetPrompt(context.Background(), &sdk.GetPromptParams{Name: "explore_element",
		Arguments: map[string]string{"type": "system", "id": "product-master"}})
	if err != nil || len(res.Messages) != 1 {
		t.Fatalf("prompt = %+v %v", res, err)
	}
	text := res.Messages[0].Content.(*sdk.TextContent).Text
	for _, want := range []string{"get_briefing(type = system, id = product-master)", "get_impact(target = system:product-master",
		"find_path(from = system:product-master"} {
		if !strings.Contains(text, want) {
			t.Fatalf("prompt text lacks %q: %s", want, text)
		}
	}
}
