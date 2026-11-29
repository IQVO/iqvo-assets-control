package fleet

import (
	"cmp"
	"errors"
	"slices"
	"strings"
)

// ErrInvalidTarget is an impact target that is not `<type>:<id>` of a system, service, message
// or channel; ErrUnknownTarget one missing from the snapshot.
var (
	ErrInvalidTarget = errors.New("target must be system:<id>, service:<id>, event:<type>, command:<id>, query:<id> or channel:<id>")
	ErrUnknownTarget = errors.New("the target is not in the snapshot")
)

// Affected is a system that depends on the target, directly (distance 1) or transitively.
type Affected struct {
	Resource        Ref      `json:"resource"`
	Distance        int      `json:"distance"`
	Path            []Ref    `json:"path"`
	Technologies    []string `json:"technologies"`
	RelationshipIDs []string `json:"relationshipIds"`
}

// Impact is who depends on the target.
type Impact struct {
	Target        Ref            `json:"target"`
	Affected      []Affected     `json:"affected"`
	Relationships []Relationship `json:"relationships"`
}

// hit is one way a system is reached.
type hit struct {
	system string
	rel    *Relationship
}

// directDependents are the systems that depend on the target itself: the consumers of an event,
// the callers of a command or query, the consumers of what a channel transports, the
// dependents of a system, and for a service the dependents of every message it provides.
func (ix *Index) directDependents(target Ref) []hit {
	var out []hit
	switch target.Type {
	case TypeSystem:
		out = ix.related(ix.in[target.Key()], RelDependsOn, func(r *Relationship) string { return r.From.ID })
	case TypeEvent:
		out = ix.related(ix.out[target.Key()], RelReceives, func(r *Relationship) string { return ix.systemOf(r.To) })
	case TypeCommand, TypeQuery:
		out = ix.related(ix.in[target.Key()], RelSends, func(r *Relationship) string { return ix.systemOf(r.From) })
	case TypeChannel:
		for _, r := range ix.out[target.Key()] {
			if r.Type == RelTransports {
				out = append(out, ix.directDependents(r.To)...)
			}
		}
	case TypeService:
		out = ix.serviceDependents(target)
	}
	return out
}

// related are the hits of the relationships of one type, each on the system sys names.
func (ix *Index) related(rels []*Relationship, typ string, sys func(*Relationship) string) []hit {
	var out []hit
	for _, r := range rels {
		if r.Type == typ {
			out = append(out, hit{sys(r), r})
		}
	}
	return out
}

// serviceDependents are the dependents of every event a service sends and every command or
// query it receives.
func (ix *Index) serviceDependents(target Ref) []hit {
	var out []hit
	for _, r := range ix.out[target.Key()] {
		if r.Type == RelSends && r.To.Type == TypeEvent {
			out = append(out, ix.directDependents(r.To)...)
		}
	}
	for _, r := range ix.in[target.Key()] {
		if r.Type == RelReceives && r.From.Type != TypeEvent {
			out = append(out, ix.directDependents(r.From)...)
		}
	}
	return out
}

func (ix *Index) systemOf(r Ref) string {
	_, sys := ix.owningDomainAndSystem(r)
	return sys
}

// ImpactOf walks the dependents of a target up to depth hops (default 3).
func (ix *Index) ImpactOf(typ, id string, depth int) (Impact, error) {
	switch typ {
	case TypeSystem, TypeService, TypeEvent, TypeCommand, TypeQuery, TypeChannel, "message":
	default:
		return Impact{}, ErrInvalidTarget
	}
	target, ok := ix.Resolve(typ, id)
	if !ok {
		return Impact{}, ErrUnknownTarget
	}
	if depth < 1 {
		depth = 3
	}
	w := &walk{ix: ix, target: target, own: ix.systemOf(target), found: map[string]*Affected{}, rels: map[string]*Relationship{}}
	var frontier []*Affected
	for _, h := range ix.directDependents(target) {
		if w.record(h, nil) {
			frontier = append(frontier, w.found[h.system])
		}
	}
	for d := 2; d <= depth; d++ {
		var next []*Affected
		for _, a := range frontier {
			for _, h := range ix.directDependents(a.Resource) {
				if w.record(h, a) {
					next = append(next, w.found[h.system])
				}
			}
		}
		frontier = next
	}
	return impactOf(target, w.found, w.rels), nil
}

// walk is one impact analysis in progress.
type walk struct {
	ix     *Index
	target Ref
	own    string
	found  map[string]*Affected
	rels   map[string]*Relationship
}

// record notes that a hit reaches its system from `from` (nil: from the target); it answers
// whether the system is new. Every way in at the shortest distance is kept.
func (w *walk) record(h hit, from *Affected) bool {
	if h.system == "" || h.system == w.own {
		return false
	}
	dist, path := 1, []Ref{w.target}
	if from != nil {
		dist, path = from.Distance+1, append([]Ref{}, from.Path...)
	}
	a, seen := w.found[h.system]
	if !seen {
		sys := w.ix.refs[TypeSystem+":"+h.system]
		a = &Affected{Resource: sys, Distance: dist, Path: append(path, sys), Technologies: []string{}, RelationshipIDs: []string{}}
		w.found[h.system] = a
	}
	if a.Distance == dist {
		a.RelationshipIDs = addString(a.RelationshipIDs, h.rel.ID)
		a.Technologies = addString(a.Technologies, h.rel.Technology)
		w.rels[h.rel.ID] = h.rel
	}
	return !seen
}

func impactOf(target Ref, found map[string]*Affected, rels map[string]*Relationship) Impact {
	im := Impact{Target: target, Affected: []Affected{}, Relationships: []Relationship{}}
	for _, a := range found {
		slices.Sort(a.Technologies)
		slices.Sort(a.RelationshipIDs)
		im.Affected = append(im.Affected, *a)
	}
	slices.SortFunc(im.Affected, func(a, b Affected) int {
		return cmp.Or(cmp.Compare(a.Distance, b.Distance), strings.Compare(a.Resource.ID, b.Resource.ID))
	})
	for _, r := range rels {
		im.Relationships = append(im.Relationships, *r)
	}
	sortBy(im.Relationships, func(x Relationship) string { return x.ID })
	return im
}
