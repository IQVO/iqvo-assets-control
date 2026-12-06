package a2a

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0010 (AC-A1): the read-only agent of the registry. Goal-shaped skills, find_capability and
// assess_change_impact (plus the explorer skills of ADR 0015, explore_test.go), all L1, over the same use
// cases REST and MCP read through.

func TestFindCapabilityAnswersWhichAgentAtWhatAuthority(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	const question = "which agent can publish a capacity plan"
	env, text := w.skill(t, skillFindCapability, map[string]any{"q": question})
	c := env.Data.Capability
	if env.Problem != nil || c == nil || env.Skill != skillFindCapability || c.Total == 0 || len(c.Matches) == 0 {
		t.Fatalf("envelope = %+v", env)
	}
	top := c.Matches[0]
	want := map[string]string{"id": "warehouse-planning:mcp-tool:publish_capacity_plan", "authority": "L3", "system": "warehouse-planning",
		"kind": "mcp-tool", "release": "2.0.5", "endpoint": "http://localhost:8010/api/mcp/warehouse-planning"}
	got := map[string]string{"id": top.ID, "authority": top.Authority, "system": top.System, "kind": top.Kind, "release": top.Release, "endpoint": top.Endpoint}
	if !reflect.DeepEqual(got, want) || top.Description == "" {
		t.Fatalf("best match = %+v, want %v", top, want)
	}
	if !strings.Contains(text, "warehouse-planning:mcp-tool:publish_capacity_plan (L3)") {
		t.Fatalf("summary = %q, want it to name the best match and its level", text)
	}
	if c.Snapshot == "" || c.Query != question {
		t.Fatalf("snapshot/query = %q / %q", c.Snapshot, c.Query)
	}
}

func TestFindCapabilityFiltersAndLimits(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, _ := w.skill(t, skillFindCapability, map[string]any{"q": "capacity plan", "kind": "a2a-skill"})
	if env.Problem != nil || len(env.Data.Capability.Matches) != 2 {
		t.Fatalf("skills = %+v (problem %+v)", env.Data.Capability, env.Problem)
	}
	env, _ = w.skill(t, skillFindCapability, map[string]any{"q": "capacity plan", "maxAuthority": "L1"})
	for _, m := range env.Data.Capability.Matches {
		if m.Authority != "L1" {
			t.Fatalf("maxAuthority L1 leaked %s (%s)", m.ID, m.Authority)
		}
	}
	env, _ = w.skill(t, skillFindCapability, map[string]any{"q": "capacity plan", "limit": 3})
	if c := env.Data.Capability; len(c.Matches) != 3 || c.Total <= 3 {
		t.Fatalf("limit 3 = %d of %d", len(c.Matches), c.Total)
	}
	env, text := w.skill(t, skillFindCapability, map[string]any{"q": "teleport pallets"})
	if c := env.Data.Capability; env.Problem != nil || c == nil || c.Total != 0 || c.Matches == nil || len(c.Matches) != 0 || !strings.Contains(text, "no agent") {
		t.Fatalf("no match is an empty answer, not a problem: %+v %q", env, text)
	}
}

// distances maps each affected system to its distance, requiring every one to carry its type, technologies and path.
func distances(t *testing.T, env wireEnvelope) map[string]int {
	t.Helper()
	got := map[string]int{}
	for _, a := range env.Data.Impact.Affected {
		got[a.ID] = a.Distance
		if a.Type != "system" || len(a.Technologies) == 0 || len(a.Path) == 0 {
			t.Fatalf("affected %+v lacks its type, technologies or path", a)
		}
	}
	return got
}

func TestAssessChangeImpactAnswersTheDependentsOfATarget(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, text := w.skill(t, skillAssessChangeImpact, map[string]any{"target": "system:product-master", "depth": 3})
	im := env.Data.Impact
	if env.Problem != nil || im == nil || env.Skill != skillAssessChangeImpact {
		t.Fatalf("envelope = %+v", env)
	}
	got := distances(t, env)
	if !reflect.DeepEqual(got, map[string]int{"slotting-optimization": 1, "pick-face-replenishment": 2}) {
		t.Fatalf("affected = %v, want slotting-optimization at 1 and pick-face-replenishment at 2", got)
	}
	if im.Target != "system:product-master" || im.Depth != 3 || im.Snapshot == "" {
		t.Fatalf("target/depth/snapshot = %q %d %q", im.Target, im.Depth, im.Snapshot)
	}
	if !strings.Contains(text, "system:product-master") || !strings.Contains(text, "2 system") {
		t.Fatalf("summary = %q", text)
	}
	env, _ = w.skill(t, skillAssessChangeImpact, map[string]any{"target": "system:product-master", "depth": 1})
	if len(env.Data.Impact.Affected) != 1 || env.Data.Impact.Affected[0].ID != "slotting-optimization" {
		t.Fatalf("depth 1 = %+v", env.Data.Impact)
	}
}

func TestRejectionsAreAnsweredInBandWithRESTClassification(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	cases := []struct {
		name   string
		skill  string
		args   map[string]any
		status int
		slug   string
	}{
		{"find: no question", skillFindCapability, map[string]any{}, 400, "invalid-argument"},
		{"find: blank question", skillFindCapability, map[string]any{"q": "   "}, 400, "invalid-argument"},
		{"find: only punctuation", skillFindCapability, map[string]any{"q": "?!"}, 400, "invalid-parameter"},
		{"find: bad kind", skillFindCapability, map[string]any{"q": "plan", "kind": "tool"}, 400, "invalid-parameter"},
		{"find: bad ceiling", skillFindCapability, map[string]any{"q": "plan", "maxAuthority": "unknown"}, 400, "invalid-parameter"},
		{"find: bad limit", skillFindCapability, map[string]any{"q": "plan", "limit": 101}, 400, "invalid-parameter"},
		{"find: unknown snapshot", skillFindCapability, map[string]any{"q": "plan", "snapshot": "nope"}, 404, "snapshot-not-found"},
		{"find: unknown argument", skillFindCapability, map[string]any{"q": "plan", "publish": true}, 400, "invalid-argument"},
		{"find: wrong type", skillFindCapability, map[string]any{"q": "plan", "limit": "ten"}, 400, "invalid-argument"},
		{"impact: no target", skillAssessChangeImpact, map[string]any{}, 400, "invalid-argument"},
		{"impact: malformed target", skillAssessChangeImpact, map[string]any{"target": "product-master"}, 400, "invalid-parameter"},
		{"impact: unknown target", skillAssessChangeImpact, map[string]any{"target": "system:no-such-system"}, 404, "system-not-found"},
		{"impact: depth too deep", skillAssessChangeImpact, map[string]any{"target": "system:product-master", "depth": 9}, 400, "invalid-parameter"},
		{"impact: unknown snapshot", skillAssessChangeImpact, map[string]any{"target": "system:product-master", "snapshot": "nope"}, 404, "snapshot-not-found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := w.skill(t, tc.skill, tc.args)
			wantProblem(t, env, tc.status, tc.slug)
		})
	}
	for _, s := range w.seen {
		for _, key := range snakeCaseKeys {
			if strings.Contains(s, key) {
				t.Fatalf("an answer teaches %q, a name this surface refuses: %q", key, s)
			}
		}
	}
}

// The snake_case names of REST and MCP are refused as unknown arguments (the answer only echoes the
// caller's own word).
func TestASnakeCaseArgumentIsRefused(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	env, _ := w.skill(t, skillFindCapability, map[string]any{"q": "plan", "max_authority": "L1"})
	wantProblem(t, env, 400, "invalid-argument")
}

func TestRequestShapeProblems(t *testing.T) {
	w := newWire(t, Deps{Reads: newReads(t)})
	for name, part := range map[string]*a2a.Part{
		"not json":         a2a.NewTextPart("not json at all"),
		"no skill":         a2a.NewDataPart(map[string]any{"arguments": map[string]any{}}),
		"extra field":      a2a.NewDataPart(map[string]any{"skill": skillFindCapability, "arguments": map[string]any{"q": "x"}, "extra": 1}),
		"trailing data":    a2a.NewTextPart(`{"skill":"find_capability","arguments":{"q":"x"}} {"skill":"assess_change_impact"}`),
		"a file part":      a2a.NewRawPart([]byte("x")),
		"arguments as str": a2a.NewDataPart(map[string]any{"skill": skillFindCapability, "arguments": "q=x"}),
	} {
		t.Run(name, func(t *testing.T) {
			env, _ := w.call(t, part)
			if env.Problem == nil || env.Problem.Status != 400 {
				t.Fatalf("problem = %+v, want a 400", env.Problem)
			}
		})
	}
	env, _ := w.skill(t, "launch_rocket", map[string]any{})
	wantProblem(t, env, 400, "unknown-skill")
	// the MCP surface's one write is not a skill of this read-only agent
	env, _ = w.skill(t, "request_snapshot_refresh", map[string]any{"idempotency_key": "k"})
	wantProblem(t, env, 400, "unknown-skill")
	env, _ = w.call(t, a2a.NewTextPart(`{"skill":"find_capability","arguments":{"q":"publish a capacity plan"}}`))
	if env.Problem != nil || env.Data.Capability == nil {
		t.Fatalf("a text part holding the skill JSON must be accepted, got %+v", env)
	}
}

type failingReads struct{ err error }

func (f failingReads) FindCapability(context.Context, string, usecases.CapabilityQuery) (usecases.CapabilityMatches, error) {
	return usecases.CapabilityMatches{}, f.err
}

func (f failingReads) Impact(context.Context, string, string, int) (usecases.ImpactView, error) {
	return usecases.ImpactView{}, f.err
}

func (f failingReads) Briefing(context.Context, string, string, string) (usecases.BriefingView, error) {
	return usecases.BriefingView{}, f.err
}

func (f failingReads) Paths(context.Context, string, string, string, int) (usecases.PathsView, error) {
	return usecases.PathsView{}, f.err
}

func (f failingReads) IntegrationOptions(context.Context, string, string, string) (usecases.IntegrationView, error) {
	return usecases.IntegrationView{}, f.err
}

func (f failingReads) Search(context.Context, string, string) (usecases.List[fleet.SearchHit], error) {
	return usecases.List[fleet.SearchHit]{}, f.err
}

func TestAnInfrastructureErrorIsAnInternalErrorWithoutItsText(t *testing.T) {
	w := newWire(t, Deps{Reads: failingReads{errors.New("dial tcp 10.0.0.7:5432: password=hunter2")}})
	for _, skill := range []struct {
		id   string
		args map[string]any
	}{{skillFindCapability, map[string]any{"q": "plan"}}, {skillAssessChangeImpact, map[string]any{"target": "system:x"}},
		{skillExplainElement, map[string]any{"target": "system:x"}}, {skillTraceConnection, map[string]any{"from": "system:x", "to": "system:y"}},
		{skillPlanIntegration, map[string]any{"provider": "x"}}, {skillSearchCatalog, map[string]any{"q": "x"}}} {
		env, text := w.skill(t, skill.id, skill.args)
		wantProblem(t, env, 500, "internal-error")
		if strings.Contains(text, "hunter2") || strings.Contains(env.Problem.Detail, "hunter2") || strings.Contains(env.Problem.Detail, "5432") {
			t.Fatalf("infrastructure text leaked: %q / %+v", text, env.Problem)
		}
	}
}

// TestCardIsServedAndDialable proves discovery end to end: the card handler serves the card at the
// well-known path and a client built from the FETCHED card reaches the agent.
func TestCardIsServedAndDialable(t *testing.T) {
	srv := serve(t, Deps{Reads: newReads(t)})
	res, err := http.Get(srv.URL + a2asrv.WellKnownAgentCardPath)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("card fetch = %v / %v", res, err)
	}
	defer func() { _ = res.Body.Close() }()
	var card a2a.AgentCard
	if err := json.NewDecoder(res.Body).Decode(&card); err != nil {
		t.Fatal(err)
	}
	client, err := a2aclient.NewFromCard(context.Background(), &card)
	if err != nil {
		t.Fatal(err)
	}
	w := &wire{client: client}
	env, _ := w.skill(t, skillFindCapability, map[string]any{"q": "capacity"})
	if env.Data.Capability == nil || env.Data.Capability.Total == 0 {
		t.Fatalf("a client built from the served card could not call the agent: %+v", env)
	}
}
