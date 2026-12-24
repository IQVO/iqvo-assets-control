package fleet

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// The recommendations are fixed sentences over the counts of what a provider offers: a property over
// random offers (none, one, many of each; events consumed or not; surfaces of every authority; a
// provider with and without owners) checks each sentence against its rule in ADR 0015.

// drawIntegrationOptions draws a provider's offers in one of the shapes the rules tell apart: anything,
// nothing at all, as many events as operations (no surface), as many operations as surfaces (no event), two
// or more L1 surfaces. A case the test must reach has a shape of its own: left to chance, a run of 100 draws
// sometimes misses it and the test fails with nothing wrong.
func drawIntegrationOptions(t *rapid.T) IntegrationOptions {
	o := IntegrationOptions{Provider: Ref{Type: TypeSystem, ID: "p", Name: "P"}}
	events, operations, surfaces := rapid.IntRange(0, 3).Draw(t, "events"), rapid.IntRange(0, 3).Draw(t, "operations"),
		rapid.IntRange(0, 3).Draw(t, "surfaces")
	shape := rapid.SampledFrom([]string{"any", "none", "events=operations", "operations=surfaces", "several L1"}).Draw(t, "shape")
	switch shape {
	case "none":
		events, operations, surfaces = 0, 0, 0
	case "events=operations":
		events, operations, surfaces = max(events, 1), max(events, 1), 0
	case "operations=surfaces":
		events, operations, surfaces = 0, max(operations, 1), max(operations, 1)
	case "several L1":
		surfaces = max(surfaces, 2)
	}
	for i := range events {
		o.Events = append(o.Events, IntegrationEvent{Message: Ref{Type: TypeEvent, ID: fmt.Sprintf("e%d", i), Name: fmt.Sprintf("E%d", i)},
			Consumers: rapid.IntRange(0, 2).Draw(t, "consumers")})
	}
	for i := range operations {
		o.Operations = append(o.Operations, IntegrationOperation{
			Message:    Ref{Type: rapid.SampledFrom([]string{TypeQuery, TypeCommand}).Draw(t, "kind"), ID: fmt.Sprintf("o%d", i)},
			Technology: rapid.SampledFrom([]string{"rest", "mcp", "a2a"}).Draw(t, "technology")})
	}
	for i := range surfaces {
		authority := rapid.SampledFrom([]string{AuthorityL1, "L2", "unknown"}).Draw(t, "authority")
		if shape == "several L1" && i < 2 {
			authority = AuthorityL1
		}
		o.AgentSurfaces = append(o.AgentSurfaces, IntegrationSurface{ID: fmt.Sprintf("s%d", i), Authority: authority})
	}
	return o
}

// TestRecommendationsFollowTheirRulesProp: for any offers (none, one or many events, operations and agent
// surfaces; events consumed or not; surfaces of every authority; a provider with and without owners)
// each recommendation is the one its rule states, in order, and "publishes no contract" only when the
// provider offers nothing.
// recommendationsRef restates each rule of the recommendations (ADR 0015) over the offers.
func recommendationsRef(o IntegrationOptions, owned bool) []string {
	var want []string
	if n := len(o.Events); n > 0 {
		line := fmt.Sprintf("React to its events instead of polling: %s published", plural(n, "event", ""))
		if top := o.Events[0]; top.Consumers >= 1 {
			line += fmt.Sprintf(", %s is already consumed by %s.", top.Message.Name, plural(top.Consumers, "system", ""))
		} else {
			line += ", none consumed by another system yet."
		}
		want = append(want, line)
	}
	if len(o.Operations) > 0 {
		queries := len(slices.DeleteFunc(slices.Clone(o.Operations), func(x IntegrationOperation) bool { return x.Message.Type != TypeQuery }))
		techs := []string{}
		for _, k := range []string{"a2a", "mcp", "rest"} {
			if slices.ContainsFunc(o.Operations, func(x IntegrationOperation) bool { return x.Technology == k }) {
				techs = append(techs, k)
			}
		}
		want = append(want, fmt.Sprintf("Call its operations for what events do not carry: %s and %s over %s.",
			plural(queries, "query", "queries"), plural(len(o.Operations)-queries, "command", ""), joinWords(techs)))
	}
	if n := len(o.AgentSurfaces); n > 0 {
		surfaces := "1 MCP tool or A2A skill"
		if n > 1 {
			surfaces = fmt.Sprintf("%d MCP tools and A2A skills", n)
		}
		want = append(want, fmt.Sprintf("Delegate to its agent surfaces: %s, %d of them L1 reads.", surfaces, l1Surfaces(o)))
	}
	if len(want) > 0 {
		return want
	}
	if owned {
		return []string{"P publishes no contract in this snapshot; ask its owners (platform and Ursula)."}
	}
	return []string{"P publishes no contract in this snapshot."}
}

func l1Surfaces(o IntegrationOptions) int {
	return len(slices.DeleteFunc(slices.Clone(o.AgentSurfaces), func(s IntegrationSurface) bool { return s.Authority != "L1" }))
}

// recommendationShapes are the cases a rule tells apart that one run of offers reached.
func recommendationShapes(o IntegrationOptions, owned bool) []string {
	e, op, s := len(o.Events), len(o.Operations), len(o.AgentSurfaces)
	cases := map[string]bool{
		"consumed":                       e > 0 && o.Events[0].Consumers > 0,
		"not consumed":                   e > 0 && o.Events[0].Consumers == 0,
		"several L1":                     l1Surfaces(o) > 1,
		"no contract":                    e+op+s == 0,
		"ask owners":                     e+op+s == 0 && owned,
		"as many events as operations":   e > 0 && e == op && s == 0,
		"as many operations as surfaces": e == 0 && op > 0 && op == s,
	}
	var out []string
	for k, ok := range cases {
		if ok {
			out = append(out, k)
		}
	}
	return out
}

func TestRecommendationsFollowTheirRulesProp(t *testing.T) {
	reached := map[string]bool{}
	rapid.Check(t, func(t *rapid.T) {
		o := drawIntegrationOptions(t)
		owned := rapid.Bool().Draw(t, "owned")
		sys := System{ID: "p", Name: "P"}
		if owned {
			sys.Owners = []Ref{{Type: TypeTeam, ID: "platform"}, {Type: TypeUser, ID: "u", Name: "Ursula"}}
		}
		ix := NewIndex(&Model{Systems: []System{sys}})
		if got, want := ix.recommend(o), recommendationsRef(o, owned); !slices.Equal(got, want) {
			t.Fatalf("recommend(%+v):\n got %q\nwant %q", o, got, want)
		}
		for _, k := range recommendationShapes(o, owned) {
			reached[k] = true
		}
	})
	for _, k := range []string{"consumed", "not consumed", "several L1", "no contract", "ask owners", "as many events as operations",
		"as many operations as surfaces"} {
		if !reached[k] {
			t.Errorf("the generator never reached %q", k)
		}
	}
}

// TestEveryIntegrationGolden pins the recommendations and the summary of every provider and consumer pair
// of the fixture (and every provider asked without a consumer).
func TestEveryIntegrationGolden(t *testing.T) {
	ix := index(t)
	all := map[string]any{}
	for _, p := range ix.M.Systems {
		for _, c := range append([]string{""}, propSystems(ix.M)...) {
			o, ok := ix.IntegrationOptionsOf(p.ID, c)
			if !ok {
				t.Fatalf("%s/%s not found", p.ID, c)
			}
			all[p.ID+" <- "+c] = map[string]any{"recommendations": o.Recommendations, "summary": o.Summary}
		}
	}
	golden(t, "integration-all", all)
	if !strings.Contains(fmt.Sprint(all), "ask its owners (Claudio)") {
		t.Fatal("no provider without a contract and with owners")
	}
}
