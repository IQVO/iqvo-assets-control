package fleet

import (
	"reflect"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// diffEdit draws, for every item of a collection, whether the next model keeps it, drops it or renames it, adds
// up to two new items and shuffles the result; it answers the new collection and the Changes the edit made,
// computed from the edit itself (never from DiffOf's helpers).
func diffEdit[T any](t *rapid.T, label string, items []T, id func(*T) string, rename func(*T), mk func(string) T) ([]T, Changes) {
	want := Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}
	var out []T
	for i := range items {
		x := items[i]
		switch rapid.IntRange(0, 2).Draw(t, label+"Edit") {
		case 1:
			want.Removed = append(want.Removed, id(&x))
			continue
		case 2:
			rename(&x)
			want.Changed = append(want.Changed, id(&x))
		}
		out = append(out, x)
	}
	for i := range rapid.IntRange(0, 2).Draw(t, label+"Added") {
		x := mk(label + "-new-" + string(rune('a'+i)))
		want.Added = append(want.Added, id(&x))
		out = append(out, x)
	}
	perm := rapid.Permutation(out).Draw(t, label+"Order")
	slices.Sort(want.Added)
	slices.Sort(want.Removed)
	slices.Sort(want.Changed)
	return perm, want
}

// diffKeep drops some relationships or findings and adds one; it answers the new list and the ids added (in
// the new list's order) and removed (in the old list's order).
func diffKeep[T any](t *rapid.T, label string, items []T, id func(*T) string, mk func(string) T) (out []T, added, removed []string) {
	added, removed = []string{}, []string{}
	for i := range items {
		if rapid.Bool().Draw(t, label+"Drop") {
			removed = append(removed, id(&items[i]))
			continue
		}
		out = append(out, items[i])
	}
	if rapid.Bool().Draw(t, label+"Add") {
		x := mk(label + "-new")
		out = append(out, x)
		added = append(added, id(&x))
	}
	return out, added, removed
}

func diffIDs[T any](items []T, id func(*T) string) []string {
	out := []string{}
	for i := range items {
		out = append(out, id(&items[i]))
	}
	return out
}

func diffRename[T any](name func(*T) *string) func(*T) {
	return func(x *T) { *name(x) += " (renamed)" }
}

// diffPropCase is one edited model and the Diff the edit predicts.
type diffPropCase struct {
	from, to Model
	want     Diff
	relAdded []string
	relGone  []string
	fndAdded []string
	fndGone  []string
}

func drawDiffCase(t *rapid.T) diffPropCase {
	c := diffPropCase{from: fixture(), to: fixture()}
	f := &c.from
	c.to.Domains, c.want.Domains = diffEdit(t, "domain", f.Domains, func(x *Domain) string { return x.ID },
		diffRename(func(x *Domain) *string { return &x.Name }), func(id string) Domain { return Domain{ID: id} })
	c.to.Systems, c.want.Systems = diffEdit(t, "system", f.Systems, func(x *System) string { return x.ID },
		diffRename(func(x *System) *string { return &x.Name }), func(id string) System { return System{ID: id} })
	c.to.Services, c.want.Services = diffEdit(t, "service", f.Services, func(x *Service) string { return x.ID },
		diffRename(func(x *Service) *string { return &x.Name }), func(id string) Service { return Service{ID: id} })
	c.to.Messages, c.want.Messages = diffEdit(t, "message", f.Messages, func(x *Message) string { return x.ID },
		diffRename(func(x *Message) *string { return &x.Name }), func(id string) Message { return Message{ID: id} })
	c.to.Channels, c.want.Channels = diffEdit(t, "channel", f.Channels, func(x *Channel) string { return x.ID },
		diffRename(func(x *Channel) *string { return &x.Name }), func(id string) Channel { return Channel{ID: id} })
	c.to.Flows, c.want.Flows = diffEdit(t, "flow", f.Flows, func(x *Flow) string { return x.ID },
		diffRename(func(x *Flow) *string { return &x.Name }), func(id string) Flow { return Flow{ID: id} })
	c.to.Journeys, c.want.Journeys = diffEdit(t, "journey", f.Journeys, func(x *Journey) string { return x.ID },
		diffRename(func(x *Journey) *string { return &x.Name }), func(id string) Journey { return Journey{ID: id} })
	c.to.Relationships, c.relAdded, c.relGone = diffKeep(t, "rsh", f.Relationships, func(x *Relationship) string { return x.ID },
		func(id string) Relationship { return Relationship{ID: id} })
	c.to.Findings, c.fndAdded, c.fndGone = diffKeep(t, "fnd", f.Findings, func(x *Finding) string { return x.ID },
		func(id string) Finding { return Finding{ID: id} })
	return c
}

func diffChangesOf(d *Diff) []Changes {
	return []Changes{d.Domains, d.Systems, d.Services, d.Messages, d.Channels, d.Flows, d.Journeys}
}

func swapped(c Changes) Changes {
	return Changes{Added: c.Removed, Removed: c.Added, Changed: c.Changed}
}

// TestDiffOfPredictsTheEditProp: removing, renaming and adding items of every collection (in any order) gives
// exactly those ids as removed, changed and added; dropped and added relationships and findings come back as
// removed/resolved and added/opened; diffing the other way swaps added and removed and keeps changed; a model
// diffed with itself (any order) changes nothing.
func TestDiffOfPredictsTheEditProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		c := drawDiffCase(rt)
		d := DiffOf(&c.from, &c.to)
		if got, want := diffChangesOf(&d), diffChangesOf(&c.want); !reflect.DeepEqual(got, want) {
			rt.Fatalf("DiffOf changes:\n got %v\nwant %v", got, want)
		}
		rel := Diff{Relationships: d.Relationships, Findings: d.Findings}
		gotIDs := [][]string{diffIDs(rel.Relationships.Added, func(x *Relationship) string { return x.ID }),
			diffIDs(rel.Relationships.Removed, func(x *Relationship) string { return x.ID }),
			diffIDs(rel.Findings.Opened, func(x *Finding) string { return x.ID }),
			diffIDs(rel.Findings.Resolved, func(x *Finding) string { return x.ID })}
		if want := [][]string{c.relAdded, c.relGone, c.fndAdded, c.fndGone}; !reflect.DeepEqual(gotIDs, want) {
			rt.Fatalf("relationships/findings: got %v, want %v", gotIDs, want)
		}
		back := DiffOf(&c.to, &c.from)
		for i, ch := range diffChangesOf(&back) {
			if want := swapped(diffChangesOf(&d)[i]); !reflect.DeepEqual(ch, want) {
				rt.Fatalf("collection %d backwards: got %v, want %v", i, ch, want)
			}
		}
		if !reflect.DeepEqual(back.Relationships.Added, d.Relationships.Removed) || !reflect.DeepEqual(back.Findings.Opened, d.Findings.Resolved) {
			rt.Fatalf("backwards relationships/findings are not the swap")
		}
		if self := DiffOf(&c.to, &c.to); !reflect.DeepEqual(diffChangesOf(&self), diffChangesOf(&Diff{
			Domains: emptyChanges(), Systems: emptyChanges(), Services: emptyChanges(), Messages: emptyChanges(),
			Channels: emptyChanges(), Flows: emptyChanges(), Journeys: emptyChanges()})) || len(self.Relationships.Added)+len(self.Findings.Opened) != 0 {
			rt.Fatalf("a model diffed with itself changed: %+v", self)
		}
	})
}

func emptyChanges() Changes {
	return Changes{Added: []string{}, Removed: []string{}, Changed: []string{}}
}
