package fleet

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Connection paths (ADR 0015): "how is A connected to B?". Both ends resolve to their systems and
// a breadth-first search over the system dependency graph (DependsOn / DependedOnBy, read
// undirected for reachability) finds up to three shortest paths, in a deterministic order (the
// ids along the path). Every hop says which way the dependency points and what it carries.

// Directions of a hop.
const (
	// HopDependsOn is a hop whose from-system depends on its to-system.
	HopDependsOn = "depends-on"
	// HopDependedOnBy is a hop whose to-system depends on its from-system.
	HopDependedOnBy = "depended-on-by"
)

// Bounds of a path search.
const (
	DefaultMaxHops = 4
	MaxHops        = 6
	maxPaths       = 3
)

// ErrNotTraceable is a path end that is not a system, service, container, message or channel.
var ErrNotTraceable = errors.New("trace a system, service, container, message or channel")

// PathHop is one dependency on a path between two systems.
type PathHop struct {
	From         Ref                 `json:"from"`
	To           Ref                 `json:"to"`
	Direction    string              `json:"direction"`
	Technologies []string            `json:"technologies"`
	MessageCount int                 `json:"messageCount"`
	Messages     []DependencyMessage `json:"messages"`
}

// Kinds of a connection path.
const (
	// PathDependency is a dependency chain: every hop points the same way (from depends on ... on to,
	// or to depends on ... on from).
	PathDependency = "dependency"
	// PathRelated is a path through shared neighbours with mixed directions, answered only when no
	// dependency chain exists.
	PathRelated = "related"
)

// ConnectionPath is one shortest path, hop by hop.
type ConnectionPath struct {
	Kind   string    `json:"kind"`
	Length int       `json:"length"`
	Hops   []PathHop `json:"hops"`
}

// ConnectionPaths answers how two resources are connected through their systems.
type ConnectionPaths struct {
	From       Ref              `json:"from"`
	To         Ref              `json:"to"`
	FromSystem Ref              `json:"fromSystem"`
	ToSystem   Ref              `json:"toSystem"`
	Connected  bool             `json:"connected"`
	Direct     bool             `json:"direct"`
	Paths      []ConnectionPath `json:"paths"`
	Summary    string           `json:"summary"`
}

// traceable are the types a path end may be.
var traceable = []string{TypeSystem, TypeService, TypeContainer, TypeEvent, TypeCommand, TypeQuery, TypeMessage, TypeChannel}

// PathEnd resolves one end of a path: the resource and the system it belongs to.
// ErrInvalidExploreType / ErrNotTraceable for a type it cannot trace, ErrUnknownTarget when the
// resource (or its system) is not in the snapshot.
func (ix *Index) PathEnd(typ, id string) (r, system Ref, err error) {
	if !slices.Contains(ExploreTypes, typ) {
		return Ref{}, Ref{}, ErrInvalidExploreType
	}
	if !slices.Contains(traceable, typ) {
		return Ref{}, Ref{}, ErrNotTraceable
	}
	if r, err = ix.ResolveTarget(typ, id); err != nil {
		return Ref{}, Ref{}, err
	}
	system, ok := ix.systemRefOf(r)
	if !ok {
		return Ref{}, Ref{}, ErrUnknownTarget
	}
	return r, system, nil
}

// PathsBetween finds how the systems of two resolved ends (see PathEnd) are connected, within maxHops
// hops: first by a dependency chain (from depends on ... depends on to, or the reverse), the up to three
// shortest of kind PathDependency; only when no chain exists, by the undirected dependency graph (shared
// neighbours, mixed directions), kind PathRelated.
func (ix *Index) PathsBetween(from, fromSystem, to, toSystem Ref, maxHops int) ConnectionPaths {
	if maxHops < 1 {
		maxHops = DefaultMaxHops
	}
	out := ConnectionPaths{From: from, To: to, FromSystem: fromSystem, ToSystem: toSystem, Paths: []ConnectionPath{}}
	if fromSystem.ID == toSystem.ID {
		out.Connected = true
		out.Summary = sameSystem(from, to, fromSystem)
		return out
	}
	dependsOn, dependedOnBy := ix.directedAdjacency()
	paths := ix.chains(dependsOn, dependedOnBy, fromSystem.ID, toSystem.ID, maxHops)
	if len(paths) == 0 {
		adj := ix.systemAdjacency()
		for _, ids := range searchPaths(adj, adj, fromSystem.ID, toSystem.ID, maxHops) {
			paths = append(paths, ix.path(ids, PathRelated, HopDependsOn))
		}
	}
	out.Paths = paths
	out.Connected = len(paths) > 0
	out.Direct = out.Connected && paths[0].Kind == PathDependency && paths[0].Length == 1
	out.Summary = ix.pathSummary(out, maxHops)
	return out
}

// chains are the shortest dependency chains between two systems: from depends on ... depends on to,
// and to depends on ... depends on from (read back from from); the shorter direction wins, both when
// they are as long (from's chains first), at most maxPaths in all.
func (ix *Index) chains(dependsOn, dependedOnBy map[string][]string, from, to string, maxHops int) []ConnectionPath {
	forward := searchPaths(dependsOn, dependedOnBy, from, to, maxHops)
	backward := searchPaths(dependsOn, dependedOnBy, to, from, maxHops)
	var out []ConnectionPath
	if len(forward) > 0 && (len(backward) == 0 || len(forward[0]) <= len(backward[0])) {
		for _, ids := range forward {
			out = append(out, ix.path(ids, PathDependency, HopDependsOn))
		}
	}
	if len(backward) > 0 && (len(forward) == 0 || len(backward[0]) <= len(forward[0])) {
		for _, ids := range backward {
			if len(out) < maxPaths {
				out = append(out, ix.path(reversed(ids), PathDependency, HopDependedOnBy))
			}
		}
	}
	return out
}

func reversed(ids []string) []string {
	out := slices.Clone(ids)
	slices.Reverse(out)
	return out
}

// searchPaths are the shortest paths (at most maxPaths, at most maxHops hops) from start to goal
// following next; prev is next reversed (the same map for an undirected graph).
func searchPaths(next, prev map[string][]string, start, goal string, maxHops int) [][]string {
	d, ok := bfs(next, start, maxHops)[goal]
	if !ok {
		return nil
	}
	return shortestPaths(next, start, goal, d, bfs(prev, goal, maxHops))
}

// directedAdjacency is the system dependency graph both ways: who each system depends on, and who
// depends on it, neighbours sorted by id.
func (ix *Index) directedAdjacency() (dependsOn, dependedOnBy map[string][]string) {
	dependsOn, dependedOnBy = map[string][]string{}, map[string][]string{}
	for i := range ix.M.Systems {
		s := &ix.M.Systems[i]
		for _, d := range s.DependsOn {
			if d.System.ID != s.ID {
				dependsOn[s.ID] = addString(dependsOn[s.ID], d.System.ID)
				dependedOnBy[d.System.ID] = addString(dependedOnBy[d.System.ID], s.ID)
			}
		}
	}
	for _, m := range []map[string][]string{dependsOn, dependedOnBy} {
		for id := range m {
			slices.Sort(m[id])
		}
	}
	return dependsOn, dependedOnBy
}

// systemAdjacency is the undirected system dependency graph, neighbours sorted by id.
func (ix *Index) systemAdjacency() map[string][]string {
	adj := map[string][]string{}
	for i := range ix.M.Systems {
		s := &ix.M.Systems[i]
		for _, d := range s.DependsOn {
			if d.System.ID == s.ID {
				continue
			}
			adj[s.ID] = addString(adj[s.ID], d.System.ID)
			adj[d.System.ID] = addString(adj[d.System.ID], s.ID)
		}
	}
	for id := range adj {
		slices.Sort(adj[id])
	}
	return adj
}

// bfs is the hop distance of every system within limit hops of start.
func bfs(adj map[string][]string, start string, limit int) map[string]int {
	dist := map[string]int{start: 0}
	frontier := []string{start}
	for d := 1; d <= limit && len(frontier) > 0; d++ {
		var next []string
		for _, id := range frontier {
			for _, n := range adj[id] {
				if _, seen := dist[n]; !seen {
					dist[n] = d
					next = append(next, n)
				}
			}
		}
		frontier = next
	}
	return dist
}

// shortestPaths enumerates the paths of length d from start to goal, neighbours in id order, at
// most maxPaths of them: a step is taken only onto a system exactly one hop closer to the goal.
func shortestPaths(adj map[string][]string, start, goal string, d int, distTo map[string]int) [][]string {
	var out [][]string
	var walk func(path []string)
	walk = func(path []string) {
		if len(out) == maxPaths {
			return
		}
		cur := path[len(path)-1]
		if cur == goal {
			out = append(out, slices.Clone(path))
			return
		}
		left := d - (len(path) - 1)
		for _, n := range adj[cur] {
			if dn, ok := distTo[n]; ok && dn == left-1 && !slices.Contains(path, n) {
				walk(append(path, n))
			}
		}
	}
	walk([]string{start})
	return out
}

// path builds the hops of one path of system ids; a hop between two systems that depend on each other
// reads in the prefer direction (a chain keeps one direction throughout).
func (ix *Index) path(ids []string, kind, prefer string) ConnectionPath {
	p := ConnectionPath{Kind: kind, Length: len(ids) - 1, Hops: make([]PathHop, 0, len(ids)-1)}
	for i := 0; i+1 < len(ids); i++ {
		p.Hops = append(p.Hops, ix.hop(ids[i], ids[i+1], prefer))
	}
	return p
}

// hop is the dependency between two adjacent systems, in the prefer direction when both exist.
func (ix *Index) hop(from, to, prefer string) PathHop {
	a, b := ix.systems[from], ix.systems[to]
	h := PathHop{From: a.ref(), To: b.ref(), Direction: HopDependsOn}
	forward, backward := dependencyOn(a, to), dependencyOn(b, from)
	rels := forward
	if len(forward) == 0 || (prefer == HopDependedOnBy && len(backward) > 0) {
		h.Direction, rels = HopDependedOnBy, backward
	}
	sums := summarize(rels, nil)
	h.Technologies, h.Messages = []string{}, []DependencyMessage{}
	if len(sums) > 0 {
		h.Technologies, h.MessageCount, h.Messages = sums[0].Technologies, sums[0].MessageCount, sums[0].Messages
	}
	return h
}

// dependencyOn is s's dependency on the system id.
func dependencyOn(s *System, id string) []SystemRelationship {
	var out []SystemRelationship
	for _, d := range s.DependsOn {
		if d.System.ID == id {
			out = append(out, d)
		}
	}
	return out
}

func sameSystem(from, to, system Ref) string {
	if from.Key() == to.Key() {
		return fmt.Sprintf("%s and %s are the same resource.", name(from), name(to))
	}
	return fmt.Sprintf("%s and %s are in the same system, %s: no dependency between systems is needed.", name(from), name(to),
		name(system))
}

// pathSummary is the one-paragraph answer: the shortest path in words.
func (ix *Index) pathSummary(p ConnectionPaths, maxHops int) string {
	var b strings.Builder
	if p.From.Key() != p.FromSystem.Key() {
		fmt.Fprintf(&b, "%s belongs to %s. ", name(p.From), name(p.FromSystem))
	}
	if p.To.Key() != p.ToSystem.Key() {
		fmt.Fprintf(&b, "%s belongs to %s. ", name(p.To), name(p.ToSystem))
	}
	if !p.Connected {
		fmt.Fprintf(&b, "%s and %s are not connected within %s.", name(p.FromSystem), name(p.ToSystem), plural(maxHops, "hop", ""))
		if maxHops < MaxHops {
			fmt.Fprintf(&b, " Look up to %d hops to search further.", MaxHops)
		}
		return b.String()
	}
	first := p.Paths[0]
	if p.Direct {
		h := first.Hops[0]
		fmt.Fprintf(&b, "%s %s %s directly over %s (%s).", name(h.From), verb(h), name(h.To), techWords(h.Technologies),
			carried(h.Technologies, h.MessageCount))
		return b.String()
	}
	steps := make([]string, 0, len(first.Hops))
	for _, h := range first.Hops {
		steps = append(steps, fmt.Sprintf("%s %s %s over %s", name(h.From), verb(h), name(h.To), techWords(h.Technologies)))
	}
	if first.Kind == PathDependency {
		fmt.Fprintf(&b, "A dependency chain of %s links %s and %s: %s.", plural(first.Length, "hop", ""), name(p.FromSystem),
			name(p.ToSystem), strings.Join(steps, "; "))
	} else {
		fmt.Fprintf(&b, "No dependency chain links %s and %s within %s; they are related through %s (mixed directions): %s.",
			name(p.FromSystem), name(p.ToSystem), plural(maxHops, "hop", ""), joinWords(through(first)), strings.Join(steps, "; "))
	}
	if len(p.Paths) > 1 {
		fmt.Fprintf(&b, " %d shortest paths shown.", len(p.Paths))
	}
	return b.String()
}

func verb(h PathHop) string {
	if h.Direction == HopDependedOnBy {
		return "is depended on by"
	}
	return "depends on"
}

// through are the names of the systems between a path's ends.
func through(p ConnectionPath) []string {
	out := make([]string, 0, len(p.Hops))
	for _, h := range p.Hops[:len(p.Hops)-1] {
		out = append(out, name(h.To))
	}
	return out
}

// techWords is "rest", "event and rest", or "an unnamed technology".
func techWords(t []string) string {
	if len(t) == 0 {
		return "an unnamed technology"
	}
	return joinWords(t)
}
