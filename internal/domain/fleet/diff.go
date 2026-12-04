package fleet

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"
)

// Changes lists the ids added, removed and changed in one collection.
type Changes struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}

// RelationshipChanges lists the relationships added and removed (matched by id).
type RelationshipChanges struct {
	Added   []Relationship `json:"added"`
	Removed []Relationship `json:"removed"`
}

// FindingChanges lists the findings opened and resolved (matched by id).
type FindingChanges struct {
	Opened   []Finding `json:"opened"`
	Resolved []Finding `json:"resolved"`
}

// Diff is what changed from one model to another.
type Diff struct {
	Domains       Changes             `json:"domains"`
	Systems       Changes             `json:"systems"`
	Services      Changes             `json:"services"`
	Messages      Changes             `json:"messages"`
	Channels      Changes             `json:"channels"`
	Flows         Changes             `json:"flows"`
	Journeys      Changes             `json:"journeys"`
	Relationships RelationshipChanges `json:"relationships"`
	Findings      FindingChanges      `json:"findings"`
}

// fingerprint hashes a resource's content; a change in any field changes it.
func fingerprint(v any) string {
	b, _ := json.Marshal(v) // the model holds only JSON-safe values
	sum := sha256.Sum256(b)
	return string(sum[:])
}

func collect[T any](items []T, id func(*T) string) map[string]string {
	out := make(map[string]string, len(items))
	for i := range items {
		out[id(&items[i])] = fingerprint(items[i])
	}
	return out
}

func compare(before, after map[string]string) Changes {
	c := Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}
	for id, fp := range after {
		if old, ok := before[id]; !ok {
			c.Added = append(c.Added, id)
		} else if old != fp {
			c.Changed = append(c.Changed, id)
		}
	}
	for id := range before {
		if _, ok := after[id]; !ok {
			c.Removed = append(c.Removed, id)
		}
	}
	slices.Sort(c.Added)
	slices.Sort(c.Removed)
	slices.Sort(c.Changed)
	return c
}

// DiffOf compares two models.
func DiffOf(from, to *Model) Diff {
	d := Diff{
		Domains:  compare(collect(from.Domains, func(x *Domain) string { return x.ID }), collect(to.Domains, func(x *Domain) string { return x.ID })),
		Systems:  compare(collect(from.Systems, func(x *System) string { return x.ID }), collect(to.Systems, func(x *System) string { return x.ID })),
		Services: compare(collect(from.Services, func(x *Service) string { return x.ID }), collect(to.Services, func(x *Service) string { return x.ID })),
		Messages: compare(collect(from.Messages, func(x *Message) string { return x.ID }), collect(to.Messages, func(x *Message) string { return x.ID })),
		Channels: compare(collect(from.Channels, func(x *Channel) string { return x.ID }), collect(to.Channels, func(x *Channel) string { return x.ID })),
		Flows:    compare(collect(from.Flows, func(x *Flow) string { return x.ID }), collect(to.Flows, func(x *Flow) string { return x.ID })),
		Journeys: compare(collect(from.Journeys, func(x *Journey) string { return x.ID }), collect(to.Journeys, func(x *Journey) string { return x.ID })),
		Relationships: RelationshipChanges{Added: missing(to.Relationships, from.Relationships, func(r *Relationship) string { return r.ID }),
			Removed: missing(from.Relationships, to.Relationships, func(r *Relationship) string { return r.ID })},
		Findings: FindingChanges{Opened: missing(to.Findings, from.Findings, func(f *Finding) string { return f.ID }),
			Resolved: missing(from.Findings, to.Findings, func(f *Finding) string { return f.ID })},
	}
	return d
}

// missing is every item of a whose id b lacks.
func missing[T any](a, b []T, id func(*T) string) []T {
	have := map[string]bool{}
	for i := range b {
		have[id(&b[i])] = true
	}
	out := []T{}
	for i := range a {
		if !have[id(&a[i])] {
			out = append(out, a[i])
		}
	}
	return out
}

// SearchHit is one search result.
type SearchHit struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	DomainID string `json:"domainId"`
	SystemID string `json:"systemId,omitempty"`
}

// Search matches q (case-insensitively) in the ids and names of domains, systems, services,
// messages, channels, flows and journeys; an exact id or name match ranks first.
func (ix *Index) Search(q string) []SearchHit {
	q = strings.ToLower(strings.TrimSpace(q))
	type scored struct {
		hit   SearchHit
		score int
	}
	var hits []scored
	for key, r := range ix.refs {
		if key != r.Key() || r.Type == TypeActor || r.Type == TypeEntity {
			continue
		}
		id, name := strings.ToLower(r.ID), strings.ToLower(r.Name)
		if !strings.Contains(id, q) && !strings.Contains(name, q) {
			continue
		}
		score := 2
		if id == q || name == q {
			score = 0
		} else if strings.HasPrefix(id, q) || strings.HasPrefix(name, q) {
			score = 1
		}
		domain, system := ix.owningDomainAndSystem(r)
		hits = append(hits, scored{SearchHit{Type: r.Type, ID: r.ID, Label: r.Name, DomainID: domain, SystemID: system}, score})
	}
	slices.SortFunc(hits, func(a, b scored) int {
		return cmp.Or(cmp.Compare(a.score, b.score), cmp.Compare(typeOrder[a.hit.Type], typeOrder[b.hit.Type]),
			strings.Compare(a.hit.ID, b.hit.ID))
	})
	out := make([]SearchHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.hit)
	}
	return out
}
