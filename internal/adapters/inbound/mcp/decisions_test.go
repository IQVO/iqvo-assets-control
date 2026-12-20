package mcp_test

import (
	"strings"
	"testing"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0016: list_decisions and get_decision over the fixture fleet's decision records.

func decisionIDs(items []fleet.Decision) string {
	ids := make([]string, 0, len(items))
	for _, d := range items {
		ids = append(ids, d.ID)
	}
	return strings.Join(ids, ",")
}

func TestListDecisionsFiltersAndPages(t *testing.T) {
	h := newHarness(t)
	var all list[fleet.Decision]
	h.structured("list_decisions", `{}`, &all)
	if len(all.Items) != 7 {
		t.Fatalf("decisions = %s", decisionIDs(all.Items))
	}
	var planning list[fleet.Decision]
	h.structured("list_decisions", `{"system":"warehouse-planning","status":"accepted"}`, &planning)
	if got := decisionIDs(planning.Items); got != "warehouse-planning:0001,warehouse-planning:0003" {
		t.Fatalf("planning accepted = %s", got)
	}
	var fleetWide list[fleet.Decision]
	h.structured("list_decisions", `{"scope":"fleet"}`, &fleetWide)
	if got := decisionIDs(fleetWide.Items); got != "warehouse-docs:0001,warehouse-docs.network:0001" {
		t.Fatalf("fleet scope = %s", got)
	}
	var page struct {
		Items      []fleet.Decision `json:"items"`
		NextCursor string           `json:"nextCursor"`
	}
	h.structured("list_decisions", `{"limit":3}`, &page)
	if len(page.Items) != 3 || page.NextCursor == "" {
		t.Fatalf("first page = %s cursor %q", decisionIDs(page.Items), page.NextCursor)
	}
}

func TestListDecisionsRefusesWhatItCannotAnswer(t *testing.T) {
	h := newHarness(t)
	for args, want := range map[string]string{
		`{"system":"nope"}`:     "system-not-found",
		`{"status":"done"}`:     "invalid-parameter: status",
		`{"scope":"team"}`:      "invalid-parameter: scope",
		`{"limit":501}`:         "invalid-parameter: limit",
		`{"system":"a\u0007b"}`: "invalid-parameter: system",
		`{"snapshot":"nope"}`:   "snapshot-not-found",
	} {
		if text := h.failure("list_decisions", args); !strings.Contains(text, want) {
			t.Errorf("list_decisions %s: %q, want it to hold %q", args, text, want)
		}
	}
}

type decisionPayload struct {
	Decision  fleet.Decision `json:"decision"`
	Text      string         `json:"text"`
	Truncated bool           `json:"truncated"`
	Notice    string         `json:"notice"`
}

func TestGetDecisionAnswersTheRecordAndItsText(t *testing.T) {
	h := newHarness(t)
	var got decisionPayload
	h.structured("get_decision", `{"id":"warehouse-planning:0003"}`, &got)
	if got.Decision.ID != "warehouse-planning:0003" || got.Truncated || !strings.HasPrefix(got.Text, "# 3. Capacity plans are versioned") {
		t.Fatalf("decision = %+v", got)
	}
	if text := h.failure("get_decision", `{"id":"warehouse-planning:9999"}`); !strings.HasPrefix(text, "decision-not-found") {
		t.Fatalf("unknown id: %s", text)
	}
	if text := h.failure("get_decision", `{"id":" "}`); !strings.HasPrefix(text, "invalid-parameter") {
		t.Fatalf("blank id: %s", text)
	}
	defer inboundmcp.SetDecisionCap(20)()
	var cut decisionPayload
	h.structured("get_decision", `{"id":"warehouse-planning:0003"}`, &cut)
	if !cut.Truncated || len(cut.Text) > 20 || !strings.Contains(cut.Notice, "GET /v1/decisions/warehouse-planning:0003/text") {
		t.Fatalf("truncated = %+v", cut)
	}
}
