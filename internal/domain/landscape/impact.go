package landscape

import (
	"errors"
	"sort"
	"strings"
)

// Impact target types.
const (
	TargetApplication = "application"
	TargetEvent       = "event"
	TargetOperation   = "operation"
)

// Impact errors.
var (
	ErrInvalidTarget = errors.New("target must be application:<id>, event:<type> or operation:<assetId>#<operationId>")
	ErrUnknownTarget = errors.New("target is not in the landscape")
)

// ImpactTarget is the changing element.
type ImpactTarget struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Affected is one application that depends on the target.
type Affected struct {
	ApplicationID string   `json:"applicationId"`
	Distance      int      `json:"distance"`
	Path          []string `json:"path"`
	Technologies  []string `json:"technologies"`
	RelationIDs   []string `json:"relationIds"`
}

// Impact is who depends on the target, directly and transitively.
type Impact struct {
	Target    ImpactTarget `json:"target"`
	Affected  []Affected   `json:"affected"`
	Relations []Relation   `json:"relations"`
}

// ParseImpactTarget parses `application:<id>`, `event:<type>` or `operation:<assetId>#<operationId>`.
func ParseImpactTarget(s string) (ImpactTarget, error) {
	kind, id, ok := strings.Cut(s, ":")
	if !ok || id == "" {
		return ImpactTarget{}, ErrInvalidTarget
	}
	switch kind {
	case TargetApplication, TargetEvent:
		return ImpactTarget{Type: kind, ID: id}, nil
	case TargetOperation:
		asset, op, ok := strings.Cut(id, "#")
		if !ok || asset == "" || op == "" {
			return ImpactTarget{}, ErrInvalidTarget
		}
		return ImpactTarget{Type: kind, ID: id}, nil
	}
	return ImpactTarget{}, ErrInvalidTarget
}

// dependency is one "dependent depends on provider" fact backed by a relation.
type dependency struct {
	dependent string
	rel       *Relation
}

// dependents indexes, per provider, who depends on it: a provider change hits its callers
// (rest/mcp/a2a: from = caller) and a producer change hits its consumers (event: to = consumer).
func (l *Landscape) dependents() map[string][]dependency {
	out := map[string][]dependency{}
	for i := range l.Relations {
		r := &l.Relations[i]
		if r.From == r.To {
			continue
		}
		provider, dependent := r.To, r.From
		if r.Technology == TechEvent {
			provider, dependent = r.From, r.To
		}
		out[provider] = append(out[provider], dependency{dependent: dependent, rel: r})
	}
	return out
}

// Impact computes who depends on the target up to depth hops.
func (l *Landscape) Impact(t ImpactTarget, depth int) (Impact, error) {
	root, seeds, err := l.impactSeeds(t)
	if err != nil {
		return Impact{}, err
	}
	w := impactWalk{reached: map[string]*Affected{}, used: map[string]*Relation{}}
	w.reached[root] = &Affected{ApplicationID: root, Path: []string{root}}
	frontier := w.step(seeds, 1)
	deps := l.dependents()
	for d := 2; d <= depth && len(frontier) > 0; d++ {
		var next []dependencyFrom
		for _, n := range frontier {
			for _, dep := range deps[n] {
				next = append(next, dependencyFrom{from: n, dependency: dep})
			}
		}
		frontier = w.step(next, d)
	}
	return w.result(t, root), nil
}

type dependencyFrom struct {
	from string
	dependency
}

type impactWalk struct {
	reached map[string]*Affected
	used    map[string]*Relation
}

// step reaches the dependents of one level; a node already reached at an earlier level is not
// revisited, one reached at this level collects every relation leading to it.
func (w *impactWalk) step(links []dependencyFrom, distance int) []string {
	var frontier []string
	for _, link := range links {
		a, ok := w.reached[link.dependent]
		if ok && a.Distance != distance {
			continue
		}
		if !ok {
			parent := w.reached[link.from]
			a = &Affected{ApplicationID: link.dependent, Distance: distance,
				Path: append(append([]string{}, parent.Path...), link.dependent)}
			w.reached[link.dependent] = a
			frontier = append(frontier, link.dependent)
		}
		if !contains(a.Technologies, link.rel.Technology) {
			a.Technologies = append(a.Technologies, link.rel.Technology)
		}
		if !contains(a.RelationIDs, link.rel.ID) {
			a.RelationIDs = append(a.RelationIDs, link.rel.ID)
		}
		w.used[link.rel.ID] = link.rel
	}
	sort.Strings(frontier)
	return frontier
}

func (w *impactWalk) result(t ImpactTarget, root string) Impact {
	out := Impact{Target: t, Affected: []Affected{}, Relations: []Relation{}}
	for id, a := range w.reached {
		if id == root && a.Distance == 0 {
			continue
		}
		sort.Strings(a.Technologies)
		sort.Strings(a.RelationIDs)
		out.Affected = append(out.Affected, *a)
	}
	sort.Slice(out.Affected, func(i, j int) bool {
		if out.Affected[i].Distance != out.Affected[j].Distance {
			return out.Affected[i].Distance < out.Affected[j].Distance
		}
		return out.Affected[i].ApplicationID < out.Affected[j].ApplicationID
	})
	for _, r := range w.used {
		out.Relations = append(out.Relations, *r)
	}
	sort.Slice(out.Relations, func(i, j int) bool { return out.Relations[i].ID < out.Relations[j].ID })
	return out
}

// impactSeeds resolves the target to its owning application and its direct dependents.
func (l *Landscape) impactSeeds(t ImpactTarget) (string, []dependencyFrom, error) {
	switch t.Type {
	case TargetApplication:
		if _, ok := l.Application(t.ID); !ok {
			return "", nil, ErrUnknownTarget
		}
		var seeds []dependencyFrom
		for _, dep := range l.dependents()[t.ID] {
			seeds = append(seeds, dependencyFrom{from: t.ID, dependency: dep})
		}
		return t.ID, seeds, nil
	case TargetEvent:
		e, ok := l.EventType(t.ID)
		if !ok {
			return "", nil, ErrUnknownTarget
		}
		return e.ProducerID, l.seedsWhere(e.ProducerID, func(r *Relation) bool {
			return r.Technology == TechEvent && (contains(r.Operation.EventTypes, e.Type) ||
				(len(r.Operation.EventTypes) == 0 && r.Operation.AssetID == e.ProducerID+"/"+AssetAsyncAPI))
		}), nil
	case TargetOperation:
		assetID, opID, _ := strings.Cut(t.ID, "#")
		op, ok := l.operation(assetID, opID)
		if !ok {
			return "", nil, ErrUnknownTarget
		}
		return AssetOwner(assetID), l.seedsWhere(AssetOwner(assetID), func(r *Relation) bool {
			return operationMatches(r, assetID, op)
		}), nil
	}
	return "", nil, ErrInvalidTarget
}

func (l *Landscape) seedsWhere(provider string, match func(*Relation) bool) []dependencyFrom {
	var out []dependencyFrom
	for _, dep := range l.dependents()[provider] {
		if match(dep.rel) {
			out = append(out, dependencyFrom{from: provider, dependency: dep})
		}
	}
	return out
}

func (l *Landscape) operation(assetID, opID string) (Operation, bool) {
	a, ok := l.Asset(assetID)
	if !ok {
		return Operation{}, false
	}
	for _, op := range a.Operations {
		if op.ID == opID {
			return op, true
		}
	}
	return Operation{}, false
}

// operationMatches reports whether r depends on op of assetID. An event operation matches the
// event relations on its channel or carrying one of its types, and whole-asset pins of its asset;
// any other operation matches the relations naming it and the whole-asset relations (pins).
func operationMatches(r *Relation, assetID string, op Operation) bool {
	if op.Channel == "" || r.Technology != TechEvent {
		return r.Operation.AssetID == assetID && (r.Operation.OperationID == op.ID || r.Operation.OperationID == "")
	}
	if r.Operation.Channel == "" && len(r.Operation.EventTypes) == 0 {
		return r.Operation.AssetID == assetID
	}
	if r.Operation.Channel == op.Channel {
		return true
	}
	for _, t := range r.Operation.EventTypes {
		if contains(op.EventTypes, t) {
			return true
		}
	}
	return false
}
