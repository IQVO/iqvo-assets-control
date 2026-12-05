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

// ConnectionPath is one shortest path, hop by hop.
type ConnectionPath struct {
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

// PathsBetween finds the shortest dependency paths (at most three, of at most maxHops hops)
// between the systems of two resolved ends (see PathEnd).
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
	adj := ix.systemAdjacency()
	distFrom, distTo := bfs(adj, fromSystem.ID, maxHops), bfs(adj, toSystem.ID, maxHops)
	d, ok := distFrom[toSystem.ID]
	if ok {
		for _, ids := range shortestPaths(adj, fromSystem.ID, toSystem.ID, d, distTo) {
			out.Paths = append(out.Paths, ix.path(ids))
		}
	}
	out.Connected = len(out.Paths) > 0
	out.Direct = out.Connected && d == 1
	out.Summary = ix.pathSummary(out, maxHops)
	return out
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

// path builds the hops of one path of system ids.
func (ix *Index) path(ids []string) ConnectionPath {
	p := ConnectionPath{Length: len(ids) - 1, Hops: make([]PathHop, 0, len(ids)-1)}
	for i := 0; i+1 < len(ids); i++ {
		p.Hops = append(p.Hops, ix.hop(ids[i], ids[i+1]))
	}
	return p
}

// hop is the dependency between two adjacent systems: from depends on to, else to on from.
func (ix *Index) hop(from, to string) PathHop {
	a, b := ix.systems[from], ix.systems[to]
	h := PathHop{From: a.ref(), To: b.ref(), Direction: HopDependsOn}
	rels := dependencyOn(a, to)
	if len(rels) == 0 {
		h.Direction = HopDependedOnBy
		rels = dependencyOn(b, from)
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
		verb := "depends on"
		if h.Direction == HopDependedOnBy {
			verb = "is depended on by"
		}
		fmt.Fprintf(&b, "%s %s %s directly over %s (%s).", name(h.From), verb, name(h.To), techWords(h.Technologies),
			carried(h.Technologies, h.MessageCount))
		return b.String()
	}
	steps := make([]string, 0, len(first.Hops))
	for _, h := range first.Hops {
		verb := "depends on"
		if h.Direction == HopDependedOnBy {
			verb = "is depended on by"
		}
		steps = append(steps, fmt.Sprintf("%s %s %s over %s", name(h.From), verb, name(h.To), techWords(h.Technologies)))
	}
	fmt.Fprintf(&b, "%s reaches %s in %s: %s.", name(p.FromSystem), name(p.ToSystem), plural(first.Length, "hop", ""),
		strings.Join(steps, "; "))
	if len(p.Paths) > 1 {
		fmt.Fprintf(&b, " %d shortest paths shown.", len(p.Paths))
	}
	return b.String()
}

// techWords is "rest", "event and rest", or "an unnamed technology".
func techWords(t []string) string {
	if len(t) == 0 {
		return "an unnamed technology"
	}
	return joinWords(t)
}
