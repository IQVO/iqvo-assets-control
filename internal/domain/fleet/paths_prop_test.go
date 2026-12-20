package fleet

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// The reference for connection paths is a brute-force enumeration: every simple path within the
// hop limit, kept when it is as short as the shortest one, in id order, the first three. It shares
// nothing with PathsBetween's two breadth-first searches.

// pathsRefSimple are all simple paths from start to goal of at most limit hops over next, in id order.
func pathsRefSimple(next map[string][]string, start, goal string, limit int) [][]string {
	var out [][]string
	var walk func(path []string)
	walk = func(path []string) {
		cur := path[len(path)-1]
		if cur == goal && len(path) > 1 {
			out = append(out, slices.Clone(path))
			return
		}
		if len(path)-1 == limit {
			return
		}
		for _, n := range next[cur] {
			if !slices.Contains(path, n) {
				walk(append(path, n))
			}
		}
	}
	walk([]string{start})
	slices.SortFunc(out, slices.Compare)
	return out
}

// pathsRefShortest keeps the shortest of the paths, the first three.
func pathsRefShortest(all [][]string) [][]string {
	if len(all) == 0 {
		return nil
	}
	best := len(all[0])
	for _, p := range all {
		best = min(best, len(p))
	}
	var out [][]string
	for _, p := range all {
		if len(p) == best && len(out) < 3 {
			out = append(out, p)
		}
	}
	return out
}

type pathsRefHop struct{ from, to, direction, technologies string }

type pathsRefPath struct {
	kind string
	hops []pathsRefHop
}

type pathsPropFleet struct {
	ids   []string
	edges map[[2]string][]string // from depends on to -> technologies (a self-dependency included)
}

func drawPathsFleet(t *rapid.T) pathsPropFleet {
	n := rapid.IntRange(2, 6).Draw(t, "systems")
	f := pathsPropFleet{edges: map[[2]string][]string{}}
	for i := range n {
		f.ids = append(f.ids, fmt.Sprintf("s%d", i))
	}
	for range rapid.IntRange(0, 12).Draw(t, "dependencies") {
		e := [2]string{rapid.SampledFrom(f.ids).Draw(t, "from"), rapid.SampledFrom(f.ids).Draw(t, "to")}
		f.edges[e] = append(f.edges[e], rapid.SampledFrom([]string{"event", "rest", "mcp"}).Draw(t, "technology"))
	}
	return f
}

func (f pathsPropFleet) model() *Model {
	m := &Model{}
	for _, id := range f.ids {
		s := System{ID: id, Name: strings.ToUpper(id)}
		for _, to := range f.ids {
			if techs, ok := f.edges[[2]string{id, to}]; ok {
				s.DependsOn = append(s.DependsOn, SystemRelationship{System: Ref{Type: TypeSystem, ID: to, Name: strings.ToUpper(to)},
					Technologies: techs})
			}
		}
		m.Systems = append(m.Systems, s)
	}
	return m
}

// adjacency is who each system depends on (directed) or is linked to (undirected), self-dependencies left out.
func (f pathsPropFleet) adjacency(undirected bool) map[string][]string {
	adj := map[string][]string{}
	for e := range f.edges {
		if e[0] == e[1] {
			continue
		}
		adj[e[0]] = addString(adj[e[0]], e[1])
		if undirected {
			adj[e[1]] = addString(adj[e[1]], e[0])
		}
	}
	return adj
}

func (f pathsPropFleet) hop(a, b, prefer string) pathsRefHop {
	forward, fok := f.edges[[2]string{a, b}]
	backward, bok := f.edges[[2]string{b, a}]
	h := pathsRefHop{from: a, to: b, direction: HopDependsOn}
	techs := forward
	if !fok || (prefer == HopDependedOnBy && bok) {
		h.direction, techs = HopDependedOnBy, backward
	}
	techs = slices.Clone(techs)
	slices.Sort(techs)
	h.technologies = strings.Join(slices.Compact(techs), ",")
	return h
}

func (f pathsPropFleet) path(ids []string, kind, prefer string) pathsRefPath {
	p := pathsRefPath{kind: kind}
	for i := 0; i+1 < len(ids); i++ {
		p.hops = append(p.hops, f.hop(ids[i], ids[i+1], prefer))
	}
	return p
}

// expect is the reference answer between two distinct systems.
func (f pathsPropFleet) expect(from, to string, maxHops int) []pathsRefPath {
	if maxHops < 1 {
		maxHops = DefaultMaxHops
	}
	directed := f.adjacency(false)
	forward := pathsRefShortest(pathsRefSimple(directed, from, to, maxHops))
	backward := pathsRefShortest(pathsRefSimple(directed, to, from, maxHops))
	var out []pathsRefPath
	if len(forward) > 0 && (len(backward) == 0 || len(forward[0]) <= len(backward[0])) {
		for _, p := range forward {
			out = append(out, f.path(p, PathDependency, HopDependsOn))
		}
	}
	if len(backward) > 0 && (len(forward) == 0 || len(backward[0]) <= len(forward[0])) {
		for _, p := range backward {
			if len(out) < 3 {
				out = append(out, f.path(reversed(p), PathDependency, HopDependedOnBy))
			}
		}
	}
	if len(out) == 0 {
		for _, p := range pathsRefShortest(pathsRefSimple(f.adjacency(true), from, to, maxHops)) {
			out = append(out, f.path(p, PathRelated, HopDependsOn))
		}
	}
	return out
}

func gotPaths(p ConnectionPaths) []pathsRefPath {
	var out []pathsRefPath
	for _, cp := range p.Paths {
		r := pathsRefPath{kind: cp.Kind}
		for _, h := range cp.Hops {
			r.hops = append(r.hops, pathsRefHop{h.From.ID, h.To.ID, h.Direction, strings.Join(h.Technologies, ",")})
		}
		out = append(out, r)
	}
	return out
}

// drawPathEnds draws the two ends; in half the runs of distinct ends both depend on a shared provider,
// so a related path (no chain either way) is reached often.
func drawPathEnds(t *rapid.T, f pathsPropFleet) (from, to string) {
	from, to = rapid.SampledFrom(f.ids).Draw(t, "a"), rapid.SampledFrom(f.ids).Draw(t, "b")
	others := slices.DeleteFunc(slices.Clone(f.ids), func(id string) bool { return id == from || id == to })
	if len(others) > 0 && from != to && rapid.Bool().Draw(t, "siblings") {
		shared := rapid.SampledFrom(others).Draw(t, "shared")
		f.edges[[2]string{from, shared}] = append(f.edges[[2]string{from, shared}], "event")
		f.edges[[2]string{to, shared}] = append(f.edges[[2]string{to, shared}], "rest")
	}
	return from, to
}

// checkPaths compares an answer between two distinct systems with the reference and answers the case
// it reached.
func checkPaths(t *rapid.T, got ConnectionPaths, want []pathsRefPath, maxHops int) string {
	if g := gotPaths(got); !slices.EqualFunc(g, want, func(a, b pathsRefPath) bool { return a.kind == b.kind && slices.Equal(a.hops, b.hops) }) {
		t.Fatalf("within %d:\n got %+v\nwant %+v", maxHops, g, want)
	}
	for _, p := range got.Paths {
		if p.Length != len(p.Hops) {
			t.Fatalf("length %d of %d hops", p.Length, len(p.Hops))
		}
	}
	connected := len(want) > 0
	direct := connected && want[0].kind == PathDependency && len(want[0].hops) == 1
	if got.Connected != connected || got.Direct != direct {
		t.Fatalf("connected %v direct %v, want %v %v", got.Connected, got.Direct, connected, direct)
	}
	checkPathsSummary(t, got, want, maxHops, direct)
	switch {
	case !connected:
		return "unconnected"
	case direct:
		return "direct"
	case want[0].kind == PathRelated:
		return "related"
	}
	return "chain"
}

// checkPathsSummary checks the counts the summary states: the hop limit searched when unconnected (and
// the hint to look further below MaxHops), the number of paths shown when several and not direct.
func checkPathsSummary(t *rapid.T, got ConnectionPaths, want []pathsRefPath, maxHops int, direct bool) {
	limit := maxHops
	if limit < 1 {
		limit = DefaultMaxHops
	}
	if len(want) == 0 {
		if !strings.Contains(got.Summary, "are not connected within "+plural(limit, "hop", "")+".") ||
			strings.Contains(got.Summary, "Look up to 6 hops") != (limit < MaxHops) {
			t.Fatalf("summary %q within %d", got.Summary, limit)
		}
		return
	}
	// a direct answer names the one hop only; a longer one counts the paths shown when there are several
	several := len(want) > 1 && !direct
	if strings.Contains(got.Summary, "shortest paths shown") != several ||
		(several && !strings.Contains(got.Summary, fmt.Sprintf(" %d shortest paths shown.", len(want)))) {
		t.Fatalf("summary %q for %d paths", got.Summary, len(want))
	}
}

// TestPathsBetweenMatchTheBruteForceReferenceProp: for random fleets (cycles, mutual and self
// dependencies) and every hop limit (non-positive ones read as the default), the paths, their kind,
// length, hop directions and technologies, Connected, Direct and the summary's counts are the
// reference's.
func TestPathsBetweenMatchTheBruteForceReferenceProp(t *testing.T) {
	reached := map[string]bool{}
	rapid.Check(t, func(t *rapid.T) {
		f := drawPathsFleet(t)
		from, to := drawPathEnds(t, f)
		ix := NewIndex(f.model())
		maxHops := rapid.IntRange(-1, MaxHops).Draw(t, "maxHops")
		got := ix.PathsBetween(ix.systems[from].ref(), ix.systems[from].ref(), ix.systems[to].ref(), ix.systems[to].ref(), maxHops)
		if from == to {
			if !got.Connected || len(got.Paths) != 0 || got.Summary != fmt.Sprintf("%s and %s are the same resource.", strings.ToUpper(from), strings.ToUpper(to)) {
				t.Fatalf("same system: %+v", got)
			}
			reached["same"] = true
			return
		}
		want := f.expect(from, to, maxHops)
		reached[checkPaths(t, got, want, maxHops)] = true
		reached["several"] = reached["several"] || len(want) > 1
		reached["default limit"] = reached["default limit"] || maxHops < 1
	})
	for _, k := range []string{"same", "unconnected", "direct", "related", "chain", "several", "default limit"} {
		if !reached[k] {
			t.Errorf("the generator never reached %q", k)
		}
	}
}

// Three forward chains and a backward one as short: the forward ones fill the three paths shown and the
// backward one is left out.
func TestChainsAreCappedAtThreeAcrossBothDirections(t *testing.T) {
	f := pathsPropFleet{ids: []string{"a", "b", "c", "d", "e", "z"}, edges: map[[2]string][]string{
		{"a", "b"}: {"rest"}, {"a", "c"}: {"rest"}, {"a", "d"}: {"rest"}, {"b", "z"}: {"rest"}, {"c", "z"}: {"rest"},
		{"d", "z"}: {"rest"}, {"z", "e"}: {"event"}, {"e", "a"}: {"event"}}}
	ix := NewIndex(f.model())
	a, z := ix.systems["a"].ref(), ix.systems["z"].ref()
	got := ix.PathsBetween(a, a, z, z, 4)
	want := f.expect("a", "z", 4)
	if len(want) != 3 || !slices.EqualFunc(gotPaths(got), want, func(x, y pathsRefPath) bool { return x.kind == y.kind && slices.Equal(x.hops, y.hops) }) {
		t.Fatalf("a -> z = %+v, want %+v", gotPaths(got), want)
	}
	if !strings.HasSuffix(got.Summary, " 3 shortest paths shown.") {
		t.Fatalf("summary = %q", got.Summary)
	}
}
