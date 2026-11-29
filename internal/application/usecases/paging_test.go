package usecases_test

import (
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

func invalidParam(t *testing.T, label string, err error, name string) {
	t.Helper()
	var ip *usecases.InvalidParameterError
	if !errors.As(err, &ip) || ip.Name != name {
		t.Fatalf("%s: want invalid %s, got %v", label, name, err)
	}
}

func TestNewPageRequest(t *testing.T) {
	for _, c := range []struct {
		limit  int
		cursor string
		want   usecases.PageRequest
		paged  bool
	}{
		{0, "", usecases.PageRequest{}, false},
		{1, "", usecases.PageRequest{Limit: 1}, true},
		{500, "c", usecases.PageRequest{Limit: 500, Cursor: "c"}, true},
		{0, "c", usecases.PageRequest{Limit: usecases.DefaultPageLimit, Cursor: "c"}, true},
	} {
		got, err := usecases.NewPageRequest(c.limit, c.cursor)
		same(t, "page request", []any{err, got, got.Paged()}, []any{nil, c.want, c.paged})
	}
	for _, limit := range []int{-1, 501} {
		_, err := usecases.NewPageRequest(limit, "")
		invalidParam(t, "limit", err, "limit")
	}
	_, err := usecases.NewPageRequest(10, strings.Repeat("x", 1025))
	invalidParam(t, "long cursor", err, "cursor")
	if _, err := usecases.NewPageRequest(10, strings.Repeat("x", 1024)); err != nil {
		t.Fatalf("a 1024-character cursor is accepted: %v", err)
	}
	same(t, "max", usecases.MaxPageLimit, 500)
}

func pageReq(t *testing.T, limit int, cursor string) usecases.PageRequest {
	t.Helper()
	p, err := usecases.NewPageRequest(limit, cursor)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPageListWalksInOrder(t *testing.T) {
	w := newWorld()
	w.imported()
	all, _ := w.svc.ListMessages(ctx, "", usecases.MessageFilter{})
	whole, err := usecases.PageList(all, usecases.PageRequest{})
	same(t, "unpaged", []any{err, len(whole.Items), whole.NextCursor, whole.Page == nil}, []any{nil, len(all.Items), "", true})
	var got []string
	cursor := ""
	for pages := 1; ; pages++ {
		l, err := usecases.PageList(all, pageReq(t, 3, cursor))
		if err != nil {
			t.Fatal(err)
		}
		same(t, "page limit", l.Page.Limit, 3)
		got = append(got, idsOf(l.Items, func(m fleet.Message) string { return m.ID })...)
		if l.NextCursor == "" {
			same(t, "pages", pages, 2)
			break
		}
		cursor = l.NextCursor
	}
	same(t, "walk", got, idsOf(all.Items, func(m fleet.Message) string { return m.ID }))
	exact, _ := usecases.PageList(all, pageReq(t, len(all.Items), ""))
	same(t, "exact page", []any{len(exact.Items), exact.NextCursor}, []any{len(all.Items), ""})
}

func TestCursorsAreCheckedAndResume(t *testing.T) {
	w := newWorld()
	first := w.imported()
	all, _ := w.svc.ListMessages(ctx, first, usecases.MessageFilter{})
	p1, _ := usecases.PageList(all, pageReq(t, 1, ""))
	// the item before the cursor moved: the cursor resumes after it wherever it now is
	moved := all
	moved.Items = append([]fleet.Message{all.Items[2]}, slices.Delete(slices.Clone(all.Items), 2, 3)...)
	l, err := usecases.PageList(moved, pageReq(t, 1, p1.NextCursor))
	same(t, "resumed after the moved item", []any{err, l.Items[0].ID}, []any{nil, moved.Items[2].ID})
	// its item is gone
	gone := all
	gone.Items = all.Items[1:]
	_, err = usecases.PageList(gone, pageReq(t, 1, p1.NextCursor))
	invalidParam(t, "gone", err, "cursor")
	// another snapshot
	second := w.imported()
	other, _ := w.svc.ListMessages(ctx, second, usecases.MessageFilter{})
	_, err = usecases.PageList(other, pageReq(t, 1, p1.NextCursor))
	invalidParam(t, "other snapshot", err, "cursor")
	if !strings.Contains(err.Error(), "pass snapshot="+first) {
		t.Fatalf("the error says which snapshot: %v", err)
	}
	for _, bad := range []string{"%%", base64.RawURLEncoding.EncodeToString([]byte("not json")),
		base64.RawURLEncoding.EncodeToString([]byte(`{"s":"x","o":0,"k":"y"}`))} {
		_, err = usecases.PageList(all, pageReq(t, 1, bad))
		invalidParam(t, bad, err, "cursor")
	}
}

func TestPageResourcesAndSnapshots(t *testing.T) {
	w := newWorld()
	first := w.imported()
	second := w.imported()
	v, _ := w.svc.Resources(ctx, "", "system", "alpha")
	p, err := usecases.PageResources(v, pageReq(t, 1, ""))
	same(t, "first row", []any{err, len(p.Items), p.NextCursor != "", p.Page.Limit}, []any{nil, 1, true, 1})
	p2, err := usecases.PageResources(v, pageReq(t, 1, p.NextCursor))
	same(t, "second row", []any{err, p2.Items[0]}, []any{nil, v.Items[1]})
	_, err = usecases.PageResources(v, pageReq(t, 1, "%%"))
	invalidParam(t, "rows", err, "cursor")
	whole, _ := usecases.PageResources(v, usecases.PageRequest{})
	same(t, "unpaged rows", []any{len(whole.Items), whole.Page == nil}, []any{len(v.Items), true})

	history, _ := w.svc.ListSnapshots(ctx)
	s1, err := usecases.PageSnapshots(history, pageReq(t, 1, ""))
	same(t, "newest", []any{err, s1.Items[0].ID, s1.NextCursor != ""}, []any{nil, second, true})
	s2, err := usecases.PageSnapshots(history, pageReq(t, 1, s1.NextCursor))
	same(t, "older", []any{err, s2.Items[0].ID, s2.NextCursor}, []any{nil, first, ""})
	_, err = usecases.PageSnapshots(history, pageReq(t, 1, "%%"))
	invalidParam(t, "history", err, "cursor")
	all, _ := usecases.PageSnapshots(history, usecases.PageRequest{})
	same(t, "unpaged history", []any{len(all.Items), all.Page == nil}, []any{2, true})
}

// Every list item type pages by its own key.
func TestEveryListTypePages(t *testing.T) {
	w := newWorld()
	w.imported()
	walkAll := func(label string, n int, page func(cursor string) (int, string, error)) {
		t.Helper()
		seen, cursor := 0, ""
		for {
			got, next, err := page(cursor)
			if err != nil {
				t.Fatalf("%s: %v", label, err)
			}
			seen += got
			if next == "" {
				break
			}
			cursor = next
		}
		same(t, label, seen, n)
	}
	d, _ := w.svc.ListDomains(ctx, "")
	walkAll("domains", len(d.Items), pager(t, d))
	s, _ := w.svc.ListSystems(ctx, "", usecases.SystemFilter{})
	walkAll("systems", len(s.Items), pager(t, s))
	sv, _ := w.svc.ListServices(ctx, "", usecases.ServiceFilter{})
	walkAll("services", len(sv.Items), pager(t, sv))
	c, _ := w.svc.ListChannels(ctx, "")
	walkAll("channels", len(c.Items), pager(t, c))
	e, _ := w.svc.ListEntities(ctx, "")
	walkAll("entities", len(e.Items), pager(t, e))
	o, _ := w.svc.ListOwners(ctx, "")
	walkAll("owners", len(o.Items), pager(t, o))
	f, _ := w.svc.ListFindings(ctx, "", usecases.FindingFilter{})
	walkAll("findings", len(f.Items), pager(t, f))
	fl, _ := w.svc.ListFlows(ctx, "")
	fl.Items = append(fl.Items, fleet.Flow{ID: "f2"})
	walkAll("flows", len(fl.Items), pager(t, fl))
	refs := usecases.List[fleet.Ref]{Snapshot: d.Snapshot, Items: []fleet.Ref{{Type: "service", ID: "a"}, {Type: "service", ID: "b"}}}
	walkAll("refs", 2, pager(t, refs))
	vs := usecases.List[usecases.MessageVersion]{Snapshot: d.Snapshot, Items: []usecases.MessageVersion{{Version: "1"}, {Version: "2"}}}
	walkAll("versions", 2, pager(t, vs))
	hits := usecases.List[fleet.SearchHit]{Snapshot: d.Snapshot, Items: []fleet.SearchHit{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	walkAll("items without a key page by offset", 3, pager(t, hits))
}

// A cursor resumes at its offset when the item there still has its key, even when that key repeats
// earlier in the list; at the end of the list it answers an empty last page.
func TestACursorResumesAtItsOffset(t *testing.T) {
	ref := usecases.SnapshotRef{ID: "s1"}
	hits := usecases.List[fleet.SearchHit]{Snapshot: ref, Items: []fleet.SearchHit{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	at := func(offset int) string {
		return base64.RawURLEncoding.EncodeToString([]byte(`{"s":"s1","o":` + strconv.Itoa(offset) + `,"k":""}`))
	}
	l, err := usecases.PageList(hits, pageReq(t, 5, at(2)))
	same(t, "from offset 2", []any{err, idsOf(l.Items, func(h fleet.SearchHit) string { return h.ID })}, []any{nil, []string{"c"}})
	l, err = usecases.PageList(hits, pageReq(t, 5, at(3)))
	same(t, "from the end", []any{err, len(l.Items), l.NextCursor}, []any{nil, 0, ""})
	l, err = usecases.PageList(hits, pageReq(t, 5, at(9)))
	same(t, "past the end resumes after the first keyless item", []any{err, len(l.Items)}, []any{nil, 2})
}

func pager[T any](t *testing.T, l usecases.List[T]) func(string) (int, string, error) {
	return func(cursor string) (int, string, error) {
		p, err := usecases.PageList(l, pageReq(t, 1, cursor))
		return len(p.Items), p.NextCursor, err
	}
}
