package fleet

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
	"testing"

	"pgregory.net/rapid"
)

// propSystems are the system ids of the fixture fleet.
func propSystems(m *Model) []string {
	ids := make([]string, 0, len(m.Systems))
	for _, s := range m.Systems {
		ids = append(ids, s.ID)
	}
	sort.Strings(ids)
	return ids
}

// propModel is the fixture fleet plus random system -> system dependencies (cycles and self-dependencies
// included), so impact walks have several hops to take.
func propModel(rt *rapid.T) Model {
	m := fixture()
	systems := propSystems(&m)
	pair := rapid.Custom(func(t *rapid.T) [2]string {
		return [2]string{rapid.SampledFrom(systems).Draw(t, "from"), rapid.SampledFrom(systems).Draw(t, "to")}
	})
	for i, p := range rapid.SliceOfN(pair, 0, 12).Draw(rt, "dependencies") {
		m.Relationships = append(m.Relationships, Relationship{ID: fmt.Sprintf("rsh-prop-%d", i), Type: RelDependsOn, Technology: "rest",
			From: Ref{Type: TypeSystem, ID: p[0]}, To: Ref{Type: TypeSystem, ID: p[1]}, Provenance: []string{ProvenancePinned}})
	}
	return m
}

// propDependents is the reference for a system target: the systems that depend on it, hop by hop (a
// breadth-first walk over the reversed dependsOn edges), each with its shortest distance within depth.
func propDependents(m *Model, target string, depth int) map[string]int {
	dist := map[string]int{target: 0}
	frontier := []string{target}
	for d := 1; d <= depth && len(frontier) > 0; d++ {
		var next []string
		for _, cur := range frontier {
			for _, r := range m.Relationships {
				if r.Type == RelDependsOn && r.To.Type == TypeSystem && r.To.ID == cur && r.From.Type == TypeSystem {
					if _, seen := dist[r.From.ID]; !seen {
						dist[r.From.ID] = d
						next = append(next, r.From.ID)
					}
				}
			}
		}
		frontier = next
	}
	delete(dist, target)
	return dist
}

// propWays is the reference for how each affected system is reached: the dependsOn relationships (and their
// technologies) from the system to a system one hop nearer the target, i.e. every way in at the shortest distance.
func propWays(m *Model, target string, dist map[string]int) map[string][2][]string {
	ways := map[string][2][]string{}
	nearer := func(id string, d int) bool {
		if d == 0 {
			return id == target
		}
		got, ok := dist[id]
		return ok && got == d
	}
	for _, r := range m.Relationships {
		d, affected := dist[r.From.ID]
		if r.Type != RelDependsOn || r.From.Type != TypeSystem || r.To.Type != TypeSystem || !affected || r.From.ID == target || !nearer(r.To.ID, d-1) {
			continue
		}
		w := ways[r.From.ID]
		w[0], w[1] = addString(w[0], r.ID), addString(w[1], r.Technology)
		ways[r.From.ID] = w
	}
	return ways
}

// propCheckAffected checks one impact answer against the reverse walk: the same systems at the same
// distances, each reached over a path that starts at the target and ends at the system, sorted, with every
// relationship it cites answered.
func propCheckAffected(rt *rapid.T, m *Model, im Impact, target string, want map[string]int) map[string]int {
	got := map[string]int{}
	ways := propWays(m, target, want)
	for _, a := range im.Affected {
		if _, dup := got[a.Resource.ID]; dup {
			rt.Fatalf("%s is affected twice", a.Resource.ID)
		}
		got[a.Resource.ID] = a.Distance
		if len(a.Path) != a.Distance+1 || a.Path[0].ID != target || a.Path[len(a.Path)-1].ID != a.Resource.ID {
			rt.Fatalf("path of %s at distance %d = %v", a.Resource.ID, a.Distance, a.Path)
		}
		w := ways[a.Resource.ID]
		slices.Sort(w[0])
		slices.Sort(w[1])
		if !slices.Equal(a.RelationshipIDs, w[0]) || !slices.Equal(a.Technologies, w[1]) {
			rt.Fatalf("%s at distance %d is reached by %v over %v, the dependencies say %v over %v",
				a.Resource.ID, a.Distance, a.RelationshipIDs, a.Technologies, w[0], w[1])
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		rt.Fatalf("impact of %s = %v, reverse walk = %v", target, got, want)
	}
	if !slices.IsSortedFunc(im.Affected, func(a, b Affected) int {
		return cmp.Or(cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.Resource.ID, b.Resource.ID))
	}) {
		rt.Fatalf("affected is not sorted by distance then id: %v", got)
	}
	answered := map[string]bool{}
	for _, r := range im.Relationships {
		answered[r.ID] = true
	}
	for _, a := range im.Affected {
		for _, id := range a.RelationshipIDs {
			if !answered[id] {
				rt.Fatalf("relationship %s of %s is not in the answer", id, a.Resource.ID)
			}
		}
	}
	return got
}

// TestImpactOfASystemIsTheReverseDependencyWalkProp: for any dependency graph, the systems affected by a system
// are exactly those that reach it by dependsOn edges within the depth, each at its shortest distance; a deeper
// walk keeps every distance; the answer is repeatable.
func TestImpactOfASystemIsTheReverseDependencyWalkProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		m := propModel(rt)
		ix := NewIndex(&m)
		target := rapid.SampledFrom(propSystems(&m)).Draw(rt, "target")
		depth := rapid.IntRange(0, 6).Draw(rt, "depth")
		im, err := ix.ImpactOf(TypeSystem, target, depth)
		if err != nil {
			rt.Fatal(err)
		}
		eff := depth
		if eff < 1 {
			eff = 3 // documented default
		}
		got := propCheckAffected(rt, &m, im, target, propDependents(&m, target, eff))
		deeper, _ := ix.ImpactOf(TypeSystem, target, eff+1)
		for id, d := range got {
			if now := propDistance(deeper, id); now != d {
				rt.Fatalf("%s moved from distance %d to %d when the depth grew", id, d, now)
			}
		}
		again, _ := ix.ImpactOf(TypeSystem, target, depth)
		if fmt.Sprint(again) != fmt.Sprint(im) {
			rt.Fatalf("two identical impact queries answered differently")
		}
	})
}

func propDistance(im Impact, id string) int {
	for _, a := range im.Affected {
		if a.Resource.ID == id {
			return a.Distance
		}
	}
	return -1
}

// TestImpactOfAnyTargetProp: whatever the target (a system, service, event, command, query or channel of the
// fixture, in a model with random dependencies), the walk answers or refuses with a documented error, never
// lists the target's own system, and every distance is within the depth.
func TestImpactOfAnyTargetProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		m := propModel(rt)
		ix := NewIndex(&m)
		var refs []Ref
		for key, r := range ix.refs {
			if key == r.Key() {
				refs = append(refs, r)
			}
		}
		slices.SortFunc(refs, func(a, b Ref) int { return cmp.Compare(a.Key(), b.Key()) })
		r := rapid.SampledFrom(refs).Draw(rt, "target")
		depth := rapid.IntRange(-1, 5).Draw(rt, "depth")
		im, err := ix.ImpactOf(r.Type, r.ID, depth)
		if err != nil {
			if !errors.Is(err, ErrInvalidTarget) {
				rt.Fatalf("ImpactOf(%s, %d): %v", r.Key(), depth, err)
			}
			return
		}
		eff := depth
		if eff < 1 {
			eff = 3
		}
		own := ix.systemOf(r)
		for _, a := range im.Affected {
			if a.Distance < 1 || a.Distance > eff || a.Resource.ID == own || a.Resource.Type != TypeSystem {
				rt.Fatalf("%s affects %+v at depth %d", r.Key(), a, depth)
			}
		}
	})
}

// propGraphQuery draws a query over every lens (and two bad ones), detail, filter and focus.
func propGraphQuery(rt *rapid.T, focuses []string) GraphQuery {
	lenses := []string{"", LensAll, LensDomains, LensSystems, LensServices, LensTeams, LensMessageFlow, "nope"}
	types := []string{TypeDomain, TypeSubdomain, TypeSystem, TypeService, TypeEvent, TypeCommand, TypeQuery, TypeChannel, TypeUser, TypeTeam, TypeContainer}
	q := GraphQuery{
		Lens:        rapid.SampledFrom(lenses).Draw(rt, "lens"),
		Detail:      rapid.IntRange(-2, 5).Draw(rt, "detail"),
		Depth:       rapid.IntRange(0, 3).Draw(rt, "depth"),
		Types:       rapid.SliceOfNDistinct(rapid.SampledFrom(types), 0, 4, func(s string) string { return s }).Draw(rt, "types"),
		Provenances: rapid.SliceOfN(rapid.SampledFrom([]string{ProvenanceDeclared, ProvenancePinned, "nope"}), 0, 2).Draw(rt, "provenances"),
		Streams:     rapid.SliceOfN(rapid.SampledFrom([]string{"events", "analytics"}), 0, 2).Draw(rt, "streams"),
	}
	if rapid.Bool().Draw(rt, "focused") {
		q.Focus = rapid.SampledFrom(append([]string{"system:ghost", "garbage"}, focuses...)).Draw(rt, "focus")
	}
	return q
}

// propGraphError is the documented error of a bad query, nil when the query is good.
func propGraphError(q GraphQuery) error {
	switch {
	case q.Lens == "nope":
		return ErrInvalidLens
	case q.Focus == "system:ghost" || q.Focus == "garbage":
		return ErrUnknownFocus
	}
	return nil
}

// TestGraphProjectionIsConsistentProp: any lens, detail, filter and focus gives a graph whose nodes are unique,
// whose edges join two of its nodes (no loops, unique ids, weight = merged relationships) and whose
// parents are drawn; a bigger neighbourhood only adds nodes; bad lenses and foci are the documented errors.
func TestGraphProjectionIsConsistentProp(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	var focuses []string
	for key, r := range ix.refs {
		if key == r.Key() {
			focuses = append(focuses, key)
		}
	}
	sort.Strings(focuses)
	rapid.Check(t, func(rt *rapid.T) {
		q := propGraphQuery(rt, focuses)
		g, err := ix.Graph(q)
		if want := propGraphError(q); !errors.Is(err, want) || (want == nil && err != nil) {
			rt.Fatalf("Graph(%+v) = %v, want %v", q, err, want)
		}
		if err != nil {
			return
		}
		propCheckGraph(rt, q, g)
		if q.Focus == "" {
			return
		}
		propCheckNeighbourhood(rt, ix, q, g)
		wider := q
		wider.Depth = max(q.Depth, 1) + 1
		g2, err := ix.Graph(wider)
		if err != nil {
			rt.Fatal(err)
		}
		in2 := propNodeSet(g2)
		for id := range propNodeSet(g) {
			if !in2[id] {
				rt.Fatalf("node %s vanished when the neighbourhood grew to depth %d", id, wider.Depth)
			}
		}
	})
}

// propWithin is every node within depth hops of start over the edges of g, either direction.
func propWithin(g Graph, start string, depth int) map[string]bool {
	adj := map[string][]string{}
	for _, e := range g.Edges {
		adj[e.From], adj[e.To] = append(adj[e.From], e.To), append(adj[e.To], e.From)
	}
	within := map[string]bool{start: true}
	frontier := []string{start}
	for d := 0; d < depth; d++ {
		var next []string
		for _, n := range frontier {
			for _, m := range adj[n] {
				if !within[m] {
					within[m] = true
					next = append(next, m)
				}
			}
		}
		frontier = next
	}
	return within
}

// propCheckNeighbourhood: with a focus, the graph holds exactly the nodes within the depth of the focus (over the
// edges of the same query without a focus) plus the boxes they sit in. A focus the lens does not draw is skipped.
func propCheckNeighbourhood(rt *rapid.T, ix *Index, q GraphQuery, g Graph) {
	whole := q
	whole.Focus, whole.Depth = "", 0
	big, err := ix.Graph(whole)
	if err != nil {
		rt.Fatal(err)
	}
	if !propNodeSet(big)[g.Focus.Key()] {
		return
	}
	within := propWithin(big, g.Focus.Key(), max(q.Depth, 1))
	have := propNodeSet(g)
	for id := range within {
		if !have[id] {
			rt.Fatalf("Graph(%+v): %s is within %d hops of the focus but not drawn", q, id, q.Depth)
		}
	}
	boxes := map[string]bool{}
	for _, n := range g.Nodes {
		if n.Parent != "" {
			boxes[n.Parent] = true
		}
	}
	for id := range have {
		if !within[id] && !boxes[id] {
			rt.Fatalf("Graph(%+v): %s is neither within %d hops of the focus nor a box of a drawn node", q, id, q.Depth)
		}
	}
}

func propNodeSet(g Graph) map[string]bool {
	set := map[string]bool{}
	for _, n := range g.Nodes {
		set[n.ID] = true
	}
	return set
}

func propCheckGraph(rt *rapid.T, q GraphQuery, g Graph) {
	nodes := map[string]bool{}
	for _, n := range g.Nodes {
		if nodes[n.ID] || n.ID != n.Ref.Key() {
			rt.Fatalf("Graph(%+v): node %q duplicated or not its ref key %q", q, n.ID, n.Ref.Key())
		}
		nodes[n.ID] = true
	}
	for _, n := range g.Nodes {
		if n.Parent != "" && !nodes[n.Parent] {
			rt.Fatalf("Graph(%+v): parent %q of %s is not drawn", q, n.Parent, n.ID)
		}
	}
	if q.Focus != "" && (g.Focus == nil || !nodes[g.Focus.Key()]) {
		rt.Fatalf("Graph(%+v): the focus is not a node", q)
	}
	propCheckEdges(rt, q, g, nodes)
}

func propCheckEdges(rt *rapid.T, q GraphQuery, g Graph, nodes map[string]bool) {
	seen := map[string]bool{}
	for _, e := range g.Edges {
		if !nodes[e.From] || !nodes[e.To] || e.From == e.To || seen[e.ID] || e.Weight != len(e.RelationshipIDs) || e.Weight < 1 {
			rt.Fatalf("Graph(%+v): bad edge %+v", q, e)
		}
		seen[e.ID] = true
	}
}

// TestParseTargetRoundTripProp: <type>:<id> parses back to its parts (the id may hold colons); a string with
// an empty part is not a target.
func TestParseTargetRoundTripProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		typ := rapid.StringMatching(`[a-z-]{0,10}`).Draw(rt, "type")
		id := rapid.String().Draw(rt, "id")
		gotTyp, gotID, ok := ParseTarget(typ + ":" + id)
		if ok != (typ != "" && id != "") || gotTyp != typ || gotID != id {
			rt.Fatalf("ParseTarget(%q) = %q, %q, %v", typ+":"+id, gotTyp, gotID, ok)
		}
	})
}
