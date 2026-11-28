package landscape

import (
	"sort"
	"strings"
)

// ApplicationChanges lists application ids added, removed and changed between two snapshots.
type ApplicationChanges struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}

// EventTypeChanges lists CloudEvents types added and removed.
type EventTypeChanges struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

// RelationChanges lists relations added and removed (matched by their stable id).
type RelationChanges struct {
	Added   []Relation `json:"added"`
	Removed []Relation `json:"removed"`
}

// FindingChanges lists findings opened and resolved (matched by their stable id).
type FindingChanges struct {
	Opened   []Finding `json:"opened"`
	Resolved []Finding `json:"resolved"`
}

// Changes is what changed from one landscape to another.
type Changes struct {
	Applications ApplicationChanges `json:"applications"`
	EventTypes   EventTypeChanges   `json:"eventTypes"`
	Relations    RelationChanges    `json:"relations"`
	Findings     FindingChanges     `json:"findings"`
}

// Diff compares two landscapes: from is the baseline, to the newer one.
func Diff(from, to *Landscape) Changes {
	c := Changes{
		Applications: ApplicationChanges{Added: []string{}, Removed: []string{}, Changed: []string{}},
		EventTypes:   EventTypeChanges{Added: []string{}, Removed: []string{}},
		Relations:    RelationChanges{Added: []Relation{}, Removed: []Relation{}},
		Findings:     FindingChanges{Opened: []Finding{}, Resolved: []Finding{}},
	}
	before := map[string]string{}
	for i := range from.Applications {
		before[from.Applications[i].ID] = fingerprint(&from.Applications[i])
	}
	after := map[string]bool{}
	for i := range to.Applications {
		a := &to.Applications[i]
		after[a.ID] = true
		fp, ok := before[a.ID]
		switch {
		case !ok:
			c.Applications.Added = append(c.Applications.Added, a.ID)
		case fp != fingerprint(a):
			c.Applications.Changed = append(c.Applications.Changed, a.ID)
		}
	}
	for id := range before {
		if !after[id] {
			c.Applications.Removed = append(c.Applications.Removed, id)
		}
	}
	sort.Strings(c.Applications.Removed)
	c.EventTypes.Added, c.EventTypes.Removed = diffKeys(eventKeys(from), eventKeys(to))
	c.Relations.Added, c.Relations.Removed = diffByID(from.Relations, to.Relations, func(r Relation) string { return r.ID })
	c.Findings.Opened, c.Findings.Resolved = diffByID(from.Findings, to.Findings, func(f Finding) string { return f.ID })
	return c
}

func eventKeys(l *Landscape) map[string]bool {
	out := map[string]bool{}
	for _, e := range l.EventTypes {
		out[e.Type] = true
	}
	return out
}

func diffKeys(before, after map[string]bool) (added, removed []string) {
	added, removed = []string{}, []string{}
	for k := range after {
		if !before[k] {
			added = append(added, k)
		}
	}
	for k := range before {
		if !after[k] {
			removed = append(removed, k)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func diffByID[T any](before, after []T, id func(T) string) (added, removed []T) {
	added, removed = []T{}, []T{}
	had := map[string]bool{}
	for _, b := range before {
		had[id(b)] = true
	}
	has := map[string]bool{}
	for _, a := range after {
		has[id(a)] = true
		if !had[id(a)] {
			added = append(added, a)
		}
	}
	for _, b := range before {
		if !has[id(b)] {
			removed = append(removed, b)
		}
	}
	return added, removed
}

// fingerprint is every fact of an application a reader would call a change.
func fingerprint(a *Application) string {
	parts := []string{a.Name, a.Kind, a.DomainID, a.Classification, a.Tier, a.Purpose, a.Description,
		a.Standard.Level, a.Standard.BundleVersion, strings.Join(a.Tags, ","), strings.Join(a.Owners, ","),
		strings.Join(a.Publishes, ",")}
	for _, as := range a.Assets {
		parts = append(parts, as.ID, as.Version, as.SpecVersion, as.Exposure)
		for _, op := range as.Operations {
			parts = append(parts, op.ID, op.Kind, op.Method, op.Path, op.Channel, strings.Join(op.EventTypes, ","), op.Effect)
		}
	}
	return strings.Join(parts, "\x1f")
}
