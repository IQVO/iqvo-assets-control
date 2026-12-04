package http_test

import (
	"net/http"
	"testing"
)

// ADR 0012: the journeys of the registry over the fixture's flows (testdata journeys parsed by
// the real config parser), read like every collection and validated against apis/openapi.yaml.

type journeyList struct {
	Items []map[string]any `json:"items"`
	Next  string           `json:"nextCursor"`
}

// journeyDoc is the part of a Journey answer the tests read.
type journeyDoc struct {
	Source   string `json:"source"`
	Path     string `json:"path"`
	Handoffs []struct {
		FromStage, ToStage, Status string
		Starters                   []struct {
			Actor      map[string]string
			Technology string
		}
		Proofs []struct {
			Message    map[string]any `json:"message"`
			Technology string         `json:"technology"`
			From, To   struct{ System, Flow map[string]any }
		} `json:"proofs"`
	} `json:"handoffs"`
	Stages []struct {
		MissingFlows []string `json:"missingFlows"`
	} `json:"stages"`
	Health map[string]int `json:"health"`
}

func TestJourneysAreListedAndRead(t *testing.T) {
	a := newJourneyAPI(t)
	a.importNow()
	var l journeyList
	a.call(http.MethodGet, "/v1/journeys", nil, nil, http.StatusOK, &l)
	if len(l.Items) != 1 || l.Items[0]["id"] != "capacity-planning" || l.Items[0]["self"] != "/v1/journeys/capacity-planning" {
		t.Fatalf("journeys = %v", l.Items)
	}
	var j journeyDoc
	a.call(http.MethodGet, "/v1/journeys/capacity-planning", nil, nil, http.StatusOK, &j)
	if j.Source != "config" || j.Path != "config/journeys/capacity-planning.yaml" || len(j.Handoffs) != 3 {
		t.Fatalf("journey = %+v", j)
	}
	checkProvenByShiftPlanCommitted(t, j)
	checkManualByThePlanner(t, j)
	if j.Handoffs[2].Status != "broken" || len(j.Stages[2].MissingFlows) != 1 {
		t.Fatalf("publish -> watch = %+v, stages %+v", j.Handoffs[2], j.Stages)
	}
	want := map[string]int{"stages": 4, "flows": 3, "missingFlows": 1, "handoffs": 3, "proven": 1, "manual": 1, "broken": 1}

	for k, v := range want {
		if j.Health[k] != v {
			t.Fatalf("health = %v, want %v", j.Health, want)
		}
	}
}

// checkManualByThePlanner: no system tells track -> publish, but the capacity planner (rest) and an
// MCP client send the publish command: manual, not broken.
func checkManualByThePlanner(t *testing.T, j journeyDoc) {
	t.Helper()
	h := j.Handoffs[1]
	if h.Status != "manual" || len(h.Proofs) != 0 || len(h.Starters) != 2 {
		t.Fatalf("track -> publish = %+v", h)
	}
	if h.Starters[0].Actor["kind"] != "agent" || h.Starters[1].Actor["name"] != "capacity-planner" || h.Starters[1].Technology != "rest" {
		t.Fatalf("starters = %+v", h.Starters)
	}
}

// checkProvenByShiftPlanCommitted: register -> track is proven by the one event Workforce
// Management publishes and Warehouse Planning handles in the drift detection flow.
func checkProvenByShiftPlanCommitted(t *testing.T, j journeyDoc) {
	t.Helper()
	h := j.Handoffs[0]
	if h.Status != "proven" || len(h.Proofs) != 1 {
		t.Fatalf("register -> track = %+v", h)
	}
	p := h.Proofs[0]
	if p.Technology != "event" || p.Message["name"] != "ShiftPlanCommitted" || p.From.System["id"] != "workforce-management" ||
		p.To.System["id"] != "warehouse-planning" || p.To.Flow["id"] != "labour-plan-drift-detection" {
		t.Fatalf("proof = %+v", p)
	}
}

func TestJourneysPageLikeEveryList(t *testing.T) {
	a := newJourneyAPI(t)
	a.importNow()
	var l journeyList
	a.call(http.MethodGet, "/v1/journeys?limit=1", nil, nil, http.StatusOK, &l)
	if len(l.Items) != 1 || l.Next != "" {
		t.Fatalf("one page = %+v", l)
	}
}

func TestAnUnknownJourneyIsNotFound(t *testing.T) {
	a := newJourneyAPI(t)
	a.importNow()
	var p map[string]any
	a.call(http.MethodGet, "/v1/journeys/nope", nil, nil, http.StatusNotFound, &p)
	if p["code"] != "journey-not-found" {
		t.Fatalf("problem = %v", p)
	}
}

func TestJourneysReachFlowsFindingsResourcesAndSearch(t *testing.T) {
	a := newJourneyAPI(t)
	a.importNow()
	var f struct {
		Journeys []map[string]any `json:"journeys"`
		Steps    []map[string]any `json:"steps"`
	}
	a.call(http.MethodGet, "/v1/flows/labour-plan-drift-detection", nil, nil, http.StatusOK, &f)
	if len(f.Journeys) != 1 || f.Journeys[0]["id"] != "capacity-planning" || f.Steps[0]["kind"] == nil {
		t.Fatalf("flow = %+v", f)
	}
	var fs struct{ Items []map[string]any }
	a.call(http.MethodGet, "/v1/findings?code=JOURNEY_BROKEN_HANDOFF", nil, nil, http.StatusOK, &fs)
	if len(fs.Items) != 1 {
		t.Fatalf("broken hand-offs = %v", fs.Items)
	}
	a.call(http.MethodGet, "/v1/findings?code=JOURNEY_UNKNOWN_FLOW", nil, nil, http.StatusOK, &fs)
	if len(fs.Items) != 1 {
		t.Fatalf("unknown flows = %v", fs.Items)
	}
	var rows map[string]any
	a.call(http.MethodGet, "/v1/resources/journey/capacity-planning", nil, nil, http.StatusOK, &rows)
	var hits struct{ Items []map[string]any }
	a.call(http.MethodGet, "/v1/search?q=capacity-planning", nil, nil, http.StatusOK, &hits)
	if len(hits.Items) == 0 || hits.Items[0]["type"] != "journey" {
		t.Fatalf("search = %v", hits.Items)
	}
}

// A registry without journeys answers an empty list, never null.
func TestNoJourneyIsAnEmptyList(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var l journeyList
	a.call(http.MethodGet, "/v1/journeys", nil, nil, http.StatusOK, &l)
	if l.Items == nil || len(l.Items) != 0 {
		t.Fatalf("journeys = %v", l.Items)
	}
}
