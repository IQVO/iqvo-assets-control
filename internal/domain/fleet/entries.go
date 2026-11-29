package fleet

import (
	"fmt"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func str(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func obj(v any) landscape.Doc {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func list(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return nil
}

// strs reads a list of strings, or of objects with an `id` (EventCatalog's pointer shape).
func strs(v any) []string {
	var out []string
	for _, e := range list(v) {
		if s := str(e); s != "" && obj(e) == nil {
			out = append(out, s)
		} else if id := str(obj(e)["id"]); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// pointer is one `{id, version, to|from: [...]}` entry of a catalog sends/receives list.
type pointer struct {
	ID       string
	Version  string
	Channels []string
}

func pointers(v any, channelKey string) []pointer {
	var out []pointer
	for _, e := range list(v) {
		p := obj(e)
		if p == nil {
			if id := str(e); id != "" {
				out = append(out, pointer{ID: id})
			}
			continue
		}
		out = append(out, pointer{ID: str(p["id"]), Version: str(p["version"]), Channels: strs(p[channelKey])})
	}
	return out
}

// catalogEntries returns the current (not versioned) entries of a kind, and the versioned
// copies' versions per entry id.
func (b *builder) catalogEntries(kind string) ([]landscape.CatalogEntry, map[string][]string) {
	var current []landscape.CatalogEntry
	versions := map[string][]string{}
	for _, e := range b.in.Ecosystem.Entries {
		if e.Kind != kind {
			continue
		}
		id := str(e.Front["id"])
		if id == "" {
			continue
		}
		if e.Versioned != "" {
			versions[id] = addString(versions[id], str(e.Front["version"]))
			continue
		}
		current = append(current, e)
	}
	return current, versions
}

// catalogEvidence is the evidence of a fact read from one catalog file.
func (b *builder) catalogEvidence(path string) landscape.Evidence {
	eco := b.in.Ecosystem
	return landscape.Evidence{Repository: eco.Repository, Commit: eco.Commit, Path: path}
}

// ownerRefs resolves owner ids to user or team refs (an unknown id is a user).
func (b *builder) ownerRefs(ids []string) []Ref {
	out := []Ref{}
	for _, id := range ids {
		o := b.owner(id)
		out = addRef(out, Ref{Type: o.Type, ID: o.ID, Name: o.Name})
	}
	return out
}

// owner returns the owner of an id, recording an unknown one as a user named by its id.
func (b *builder) owner(id string) *Owner {
	if o, ok := b.owners[id]; ok {
		return o
	}
	o := &Owner{Type: TypeUser, ID: id, Name: id}
	b.owners[id] = o
	return o
}

func (b *builder) buildOwners() {
	for _, kind := range []string{landscape.EntryUser, landscape.EntryTeam} {
		entries, _ := b.catalogEntries(kind)
		for _, e := range entries {
			f := e.Front
			o := &Owner{Type: kind, ID: str(f["id"]), Name: str(f["name"]), Role: str(f["role"]), Email: str(f["email"]),
				Slack: str(f["slackDirectMessageUrl"])}
			if o.Name == "" {
				o.Name = o.ID
			}
			if o.Slack == "" {
				o.Slack = str(f["slack"])
			}
			b.owners[o.ID] = o
		}
	}
	teams, _ := b.catalogEntries(landscape.EntryTeam)
	for _, e := range teams {
		t := b.owners[str(e.Front["id"])]
		for _, m := range strs(e.Front["members"]) {
			u := b.owner(m)
			t.Members = addRef(t.Members, Ref{Type: u.Type, ID: u.ID, Name: u.Name})
		}
	}
}
