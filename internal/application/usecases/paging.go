package usecases

import (
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Cursor pagination (ADR 0006): opt-in on every list and sub-collection. Without a limit and a
// cursor a list answers the whole collection, exactly as v1 always did; with them it answers one
// page of at most limit items in the snapshot's stable order, plus an opaque cursor to the next.
const (
	// MaxPageLimit is the largest page a client may ask for.
	MaxPageLimit = 500
	// DefaultPageLimit is the page size of a request that carries a cursor but no limit.
	DefaultPageLimit = 100
)

// PageRequest asks for one page. The zero value asks for the whole collection.
type PageRequest struct {
	Limit  int
	Cursor string
}

// Paged reports whether the request asks for a page at all.
func (p PageRequest) Paged() bool { return p.Limit > 0 || p.Cursor != "" }

// NewPageRequest validates a page request: limit 0 is "not given" (the whole collection, or
// DefaultPageLimit with a cursor), otherwise it must be 1..MaxPageLimit.
func NewPageRequest(limit int, cursor string) (PageRequest, error) {
	if limit < 0 || limit > MaxPageLimit {
		return PageRequest{}, &InvalidParameterError{Name: "limit", Reason: "must be between 1 and " + strconv.Itoa(MaxPageLimit)}
	}
	if len(cursor) > 1024 {
		return PageRequest{}, invalidCursor("is longer than 1024 characters")
	}
	if cursor != "" && limit == 0 {
		limit = DefaultPageLimit
	}
	return PageRequest{Limit: limit, Cursor: cursor}, nil
}

// PageInfo describes the page a list answers. The REST adapter fills Self and Next with links;
// the MCP adapter leaves them empty (an agent passes nextCursor back).
type PageInfo struct {
	Self  string `json:"self,omitempty"`
	Limit int    `json:"limit"`
	Next  string `json:"next,omitempty"`
}

// cursor is the decoded form of an opaque cursor: the snapshot it pages, the offset of the next
// item and the key of the item before it (so a cursor of another collection or filter is refused).
type cursor struct {
	Snapshot string `json:"s"`
	Offset   int    `json:"o"`
	Key      string `json:"k"`
}

func invalidCursor(reason string) error {
	return &InvalidParameterError{Name: "cursor", Reason: reason}
}

func encodeCursor(c cursor) string {
	b, _ := json.Marshal(c) // a struct of strings and an int: Marshal cannot fail
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursor{}, invalidCursor("is not a cursor this API issued")
	}
	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.Offset < 1 {
		return cursor{}, invalidCursor("is not a cursor this API issued")
	}
	return c, nil
}

// paginate cuts one page out of items (the snapshot's stable order). It answers the page and the
// cursor of the next one ("" on the last page).
func paginate[T any](items []T, snapshotID string, p PageRequest) ([]T, string, error) {
	if !p.Paged() {
		return items, "", nil
	}
	start := 0
	if p.Cursor != "" {
		c, err := decodeCursor(p.Cursor)
		if err != nil {
			return nil, "", err
		}
		if c.Snapshot != snapshotID {
			return nil, "", invalidCursor("belongs to snapshot " + strconv.Quote(c.Snapshot) + "; pass snapshot=" + c.Snapshot)
		}
		if start, err = resume(items, c); err != nil {
			return nil, "", err
		}
	}
	end := min(start+p.Limit, len(items))
	page := items[start:end]
	if end == len(items) {
		return page, "", nil
	}
	return page, encodeCursor(cursor{Snapshot: snapshotID, Offset: end, Key: keyOf(&items[end-1])}), nil
}

// resume finds where a cursor continues: after the item it names, at its offset when that item is
// still there (the usual case), else wherever that item now sits.
func resume[T any](items []T, c cursor) (int, error) {
	if c.Offset <= len(items) && keyOf(&items[c.Offset-1]) == c.Key {
		return c.Offset, nil
	}
	for i := range items {
		if keyOf(&items[i]) == c.Key {
			return i + 1, nil
		}
	}
	return 0, invalidCursor("does not belong to this collection (or its item is gone): start again without a cursor")
}

// idOf is the id of an item keyed by its id alone.
func idOf(v any) (string, bool) {
	switch x := v.(type) {
	case *fleet.Domain:
		return x.ID, true
	case *fleet.System:
		return x.ID, true
	case *fleet.Service:
		return x.ID, true
	case *fleet.Message:
		return x.ID, true
	case *fleet.Channel:
		return x.ID, true
	case *fleet.Flow:
		return x.ID, true
	case *fleet.Entity:
		return x.ID, true
	case *fleet.Owner:
		return x.ID, true
	case *fleet.Finding:
		return x.ID, true
	case *SnapshotView:
		return x.ID, true
	}
	return idOfRegistryResource(v)
}

// idOfRegistryResource is idOf for the resources the registry adds to the EventCatalog model:
// containers, agent surfaces, decision records, journeys and interfaces.
func idOfRegistryResource(v any) (string, bool) {
	switch x := v.(type) {
	case *fleet.Container:
		return x.ID, true
	case *fleet.AgentSurface:
		return x.ID, true
	case *fleet.Decision:
		return x.ID, true
	case *fleet.Journey:
		return x.ID, true
	case *fleet.Interface:
		return x.ID, true
	}
	return "", false
}

// keyOf is the stable key of a list item: its id (the row's relationship and resource for a
// Resources row).
func keyOf(v any) string {
	if id, ok := idOf(v); ok {
		return id
	}
	switch x := v.(type) {
	case *fleet.Ref:
		return x.Key()
	case *fleet.ResourcesRow:
		return x.RelationshipID + "|" + x.Direction + "|" + x.Resource.Key()
	case *MessageVersion:
		return x.Version
	}
	return ""
}

// PageList answers one page of a snapshot-scoped list (the list itself when p asks for none).
func PageList[T any](l List[T], p PageRequest) (List[T], error) {
	items, next, err := paginate(l.Items, l.Snapshot.ID, p)
	if err != nil {
		return List[T]{}, err
	}
	l.Items = items
	if p.Paged() {
		l.NextCursor, l.Page = next, &PageInfo{Limit: p.Limit}
	}
	return l, nil
}

// PageResources answers one page of a Resources table.
func PageResources(v ResourcesView, p PageRequest) (ResourcesView, error) {
	items, next, err := paginate(v.Items, v.Snapshot.ID, p)
	if err != nil {
		return ResourcesView{}, err
	}
	v.Items = items
	if p.Paged() {
		v.NextCursor, v.Page = next, &PageInfo{Limit: p.Limit}
	}
	return v, nil
}

// PageSnapshots answers one page of the snapshot history (its cursors name no snapshot: the
// history itself is not snapshot-scoped).
func PageSnapshots(items []SnapshotView, p PageRequest) (SnapshotList, error) {
	page, next, err := paginate(items, "", p)
	if err != nil {
		return SnapshotList{}, err
	}
	out := SnapshotList{Items: page}
	if p.Paged() {
		out.NextCursor, out.Page = next, &PageInfo{Limit: p.Limit}
	}
	return out, nil
}
