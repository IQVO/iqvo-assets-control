package http_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// ADR 0016: the decision records of the fixture repositories (warehouse-planning and
// slotting-optimization are systems, warehouse-infra is no system) as read-only resources.

type decisionList struct {
	Items []map[string]any `json:"items"`
}

func decisionIDs(l decisionList) string {
	var ids []string
	for _, d := range l.Items {
		ids = append(ids, d["id"].(string))
	}
	return strings.Join(ids, ",")
}

func listedDecisions(t *testing.T) map[string]map[string]any {
	t.Helper()
	a := newAPI(t)
	a.importNow()
	var l decisionList
	a.call(http.MethodGet, "/v1/decisions", nil, nil, http.StatusOK, &l)
	if got, want := decisionIDs(l), "slotting-optimization:0001,warehouse-docs:0001,warehouse-docs.network:0001,warehouse-infra:0001,warehouse-planning:0001,warehouse-planning:0002,warehouse-planning:0003"; got != want {
		t.Fatalf("decisions = %s, want %s", got, want)
	}
	byID := map[string]map[string]any{}
	for _, d := range l.Items {
		byID[d["id"].(string)] = d
	}
	return byID
}

func TestADecisionRecordOfASystemNamesItsSystemAndWhatItSays(t *testing.T) {
	one := listedDecisions(t)["warehouse-planning:0001"]
	sys, _ := one["system"].(map[string]any)
	if one["scope"] != "system" || sys["id"] != "warehouse-planning" || one["status"] != "accepted" || one["date"] != "2026-11-01" ||
		one["title"] != "warehouse-planning is a bounded context" || one["self"] != "/v1/decisions/warehouse-planning:0001" ||
		!strings.HasPrefix(one["summary"].(string), "Planning turns demand into per-shift capacity plans") ||
		one["path"] != "docs/adr/0001-planning-bounded-context.md" || one["repository"] != "IQVO/warehouse-planning" {
		t.Fatalf("record = %v", one)
	}
}

func TestADecisionRecordOfNoSystemIsFleetScoped(t *testing.T) {
	byID := listedDecisions(t)
	if docs := byID["warehouse-docs.network:0001"]; docs["scope"] != "fleet" || docs["system"] != nil || docs["collection"] != "warehouse-docs.network" ||
		docs["title"] != "The retail network is a domain of ten contexts" {
		t.Fatalf("a record of a repository that is no system is fleet scoped: %v", docs)
	}
	if byID["warehouse-infra:0001"]["scope"] != "system" {
		t.Fatalf("the platform repository is a registered system: %v", byID["warehouse-infra:0001"])
	}
}

func TestDecisionStatusesAndRelationsComeFromTheStatusSection(t *testing.T) {
	byID := listedDecisions(t)
	if byID["warehouse-planning:0002"]["status"] != "superseded" || byID["slotting-optimization:0001"]["status"] != "proposed" {
		t.Fatalf("statuses = %v / %v", byID["warehouse-planning:0002"]["status"], byID["slotting-optimization:0001"]["status"])
	}
	rel, _ := byID["warehouse-planning:0003"]["relations"].([]any)
	if len(rel) != 2 || rel[0].(map[string]any)["kind"] != "supersedes" || rel[0].(map[string]any)["decision"] != "warehouse-planning:0002" {
		t.Fatalf("relations = %v", rel)
	}
}

func TestDecisionRecordsFilter(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	for path, want := range map[string]string{
		"/v1/decisions?system=warehouse-planning":                 "warehouse-planning:0001,warehouse-planning:0002,warehouse-planning:0003",
		"/v1/decisions?scope=fleet":                               "warehouse-docs:0001,warehouse-docs.network:0001",
		"/v1/decisions?status=superseded":                         "warehouse-planning:0002",
		"/v1/decisions?collection=slotting-optimization":          "slotting-optimization:0001",
		"/v1/decisions?q=VERSIONED":                               "warehouse-planning:0003",
		"/v1/decisions?system=warehouse-planning&status=accepted": "warehouse-planning:0001,warehouse-planning:0003",
		"/v1/decisions?system=warehouse-planning&limit=2":         "warehouse-planning:0001,warehouse-planning:0002",
	} {
		var l decisionList
		a.call(http.MethodGet, path, nil, nil, http.StatusOK, &l)
		if got := decisionIDs(l); got != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
	a.call(http.MethodGet, "/v1/decisions?status=done", nil, nil, http.StatusBadRequest, nil)
	a.call(http.MethodGet, "/v1/decisions?scope=team", nil, nil, http.StatusBadRequest, nil)
}

func TestADecisionRecordAnswersAndAnUnknownOneIs404(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var one map[string]any
	a.call(http.MethodGet, "/v1/decisions/warehouse-planning:0003", nil, nil, http.StatusOK, &one)
	if one["id"] != "warehouse-planning:0003" || one["status"] != "accepted" {
		t.Fatalf("record = %v", one)
	}
	a.call(http.MethodGet, "/v1/decisions/warehouse-planning:9999", nil, nil, http.StatusNotFound, nil)
}

func TestADecisionTextIsServedByteForByteWithItsDigest(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	var one map[string]any
	a.call(http.MethodGet, "/v1/decisions/warehouse-planning:0002", nil, nil, http.StatusOK, &one)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, a.srv.URL+"/v1/decisions/warehouse-planning:0002/text", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/markdown") ||
		resp.Header.Get("ETag") != `"`+one["sha256"].(string)+`"` || !strings.HasPrefix(string(body), "# 2. One capacity plan per shift") ||
		resp.Header.Get("Repr-Digest") == "" || int(one["size"].(float64)) != len(body) {
		t.Fatalf("text = %d %v etag %s\n%s", resp.StatusCode, resp.Header, resp.Header.Get("ETag"), body)
	}
	cached, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, a.srv.URL+"/v1/decisions/warehouse-planning:0002/text", nil)
	cached.Header.Set("If-None-Match", resp.Header.Get("ETag"))
	again, err := http.DefaultClient.Do(cached)
	if err != nil {
		t.Fatal(err)
	}
	_ = again.Body.Close()
	if again.StatusCode != http.StatusNotModified {
		t.Fatalf("revalidation = %d", again.StatusCode)
	}
	a.call(http.MethodGet, "/v1/decisions/warehouse-planning:9999/text", nil, nil, http.StatusNotFound, nil)
	a.call(http.MethodGet, "/v1/decisions/warehouse-planning:0002/text", nil, map[string]string{"Accept": "application/pdf"}, http.StatusNotAcceptable, nil)
}
