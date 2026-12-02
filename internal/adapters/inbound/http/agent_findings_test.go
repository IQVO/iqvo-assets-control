package http_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// ADR 0011 (AC-F2): the governance findings of the agent surfaces are findings like any other: the
// same /v1/findings and /v1/systems/{id}/findings, filtered by the rule id or a prefix of it.

type findingList struct {
	Items []struct {
		ID       string `json:"id"`
		Code     string `json:"code"`
		Rule     string `json:"rule"`
		Severity string `json:"severity"`
		Subject  struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		} `json:"subject"`
		System   struct{ ID string } `json:"system"`
		Evidence []struct {
			Path  string `json:"path"`
			Field string `json:"field"`
		} `json:"evidence"`
	} `json:"items"`
}

// sloppyPlanning is a warehouse-planning 9.0.0 bundle with one violation of every rule but the MCP
// one: get_a declares nothing, set_b is read-declared but not read-only, the card lists three skills
// and the L3 skill write_z has no L3 counterpart by name.
func sloppyPlanning(t *testing.T) []byte {
	var body map[string]any
	if err := json.Unmarshal(bundleBody(t, "9.0.0"), &body); err != nil {
		t.Fatal(err)
	}
	files := body["files"].(map[string]any)
	delete(files, "SHA256SUMS")
	files["mcp/primitives.json"] = `{"tools":[
	 {"name":"get_a","annotations":{"readOnlyHint":true}},
	 {"name":"set_b","annotations":{"readOnlyHint":false},"_meta":{"com.warehouse/authority":"L1"}},
	 {"name":"book_c","_meta":{"com.warehouse/authority":"L3"}}]}`
	files["a2a/agent-card.json"] = `{"supportedInterfaces":[{"url":"http://x/"}],"skills":[
	 {"id":"s1","tags":["authority:L1"]},{"id":"s2","tags":["authority:L1"]},{"id":"write_z","tags":["write","authority:L3"]}]}`
	b, _ := json.Marshal(body)
	return b
}

func sloppyAPI(t *testing.T) *api {
	t.Helper()
	a := newAPI(t)
	a.call(http.MethodPost, "/v1/system-bundles", sloppyPlanning(t), nil, http.StatusCreated, nil)
	a.importNow()
	return a
}

func TestTheGovernanceFindingsAreServedByTheFindingsEndpoint(t *testing.T) {
	a := sloppyAPI(t)
	var all findingList
	a.call(http.MethodGet, "/v1/findings?rule=agent-", nil, nil, http.StatusOK, &all)
	got := map[string]string{}
	for _, f := range all.Items {
		got[f.Rule] = f.Code + "|" + f.Severity + "|" + f.Subject.ID + "|" + f.Subject.Version + "|" + f.System.ID
		if f.Evidence[0].Path != "system/9.0.0/mcp/primitives.json" || f.Evidence[0].Field == "" {
			t.Errorf("%s evidence = %+v", f.Rule, f.Evidence)
		}
	}
	want := map[string]string{
		"agent-surface-no-authority": "AGENT_SURFACE_NO_AUTHORITY|warning|warehouse-planning:mcp-tool:get_a|9.0.0|warehouse-planning",
		"agent-write-below-l3":       "AGENT_WRITE_BELOW_L3|warning|warehouse-planning:mcp-tool:set_b|9.0.0|warehouse-planning",
	}
	if len(got) != len(want) {
		t.Fatalf("agent- findings = %v", got)
	}
	for rule, w := range want {
		if got[rule] != w {
			t.Errorf("%s = %q, want %q", rule, got[rule], w)
		}
	}

	var a2a findingList
	a.call(http.MethodGet, "/v1/findings?rule=a2a-", nil, nil, http.StatusOK, &a2a)
	rules := map[string]string{}
	for _, f := range a2a.Items {
		rules[f.Rule] = f.Severity + "|" + f.Subject.ID
	}
	if len(a2a.Items) != 2 || rules["a2a-too-many-skills"] != "warning|warehouse-planning" ||
		rules["a2a-skill-without-mcp-write"] != "info|warehouse-planning:a2a-skill:write_z" {
		t.Fatalf("a2a- findings = %v", rules)
	}

	var ctx findingList
	a.call(http.MethodGet, "/v1/findings?rule=context-", nil, nil, http.StatusOK, &ctx)
	if len(ctx.Items) != 0 {
		t.Fatalf("context- findings = %+v", ctx.Items)
	}
	// the code filter and the rule filter agree
	var byCode findingList
	a.call(http.MethodGet, "/v1/findings?code=A2A_TOO_MANY_SKILLS", nil, nil, http.StatusOK, &byCode)
	if len(byCode.Items) != 1 || byCode.Items[0].Rule != "a2a-too-many-skills" {
		t.Fatalf("by code = %+v", byCode.Items)
	}
}

func TestTheGovernanceFindingsOfASystemAndTheirPaging(t *testing.T) {
	a := sloppyAPI(t)
	var sys findingList
	a.call(http.MethodGet, "/v1/systems/warehouse-planning/findings?rule=a2a-too-many", nil, nil, http.StatusOK, &sys)
	if len(sys.Items) != 1 || sys.Items[0].Evidence[0].Field != "/skills" {
		t.Fatalf("system findings = %+v", sys.Items)
	}
	var page struct {
		Items []map[string]any `json:"items"`
		Next  string           `json:"nextCursor"`
	}
	a.call(http.MethodGet, "/v1/findings?rule=agent-&limit=1", nil, nil, http.StatusOK, &page)
	if len(page.Items) != 1 || page.Next == "" {
		t.Fatalf("page = %+v", page)
	}
	// the other findings carry no rule at all
	var plain struct {
		Items []map[string]any `json:"items"`
	}
	a.call(http.MethodGet, "/v1/findings?severity=error", nil, nil, http.StatusOK, &plain)
	for _, f := range plain.Items {
		if _, has := f["rule"]; has {
			t.Fatalf("finding %v has a rule", f)
		}
	}
}

func TestTheGovernanceFindingsNeverFailAnImport(t *testing.T) {
	a := sloppyAPI(t) // importNow fails the test when the import errors
	var all findingList
	a.call(http.MethodGet, "/v1/findings?rule=a", nil, nil, http.StatusOK, &all)
	for _, f := range all.Items {
		if f.Severity == "error" {
			t.Errorf("%s is an error", f.Rule)
		}
	}
}

func TestAMalformedRuleFilterIs400(t *testing.T) {
	a := newAPI(t)
	a.importNow()
	for _, path := range []string{"/v1/findings?rule=AGENT-", "/v1/systems/warehouse-planning/findings?rule=a_b"} {
		var p map[string]any
		a.call(http.MethodGet, path, nil, nil, http.StatusBadRequest, &p)
		if p["parameter"] != "rule" || !strings.HasPrefix(p["detail"].(string), "rule: ") {
			t.Errorf("%s = %v", path, p)
		}
	}
}
