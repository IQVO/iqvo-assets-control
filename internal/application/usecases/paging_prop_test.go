package usecases_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

func propList(ids []string) usecases.List[fleet.Domain] {
	items := make([]fleet.Domain, len(ids))
	for i, id := range ids {
		items[i] = fleet.Domain{ID: id}
	}
	return usecases.List[fleet.Domain]{Snapshot: usecases.SnapshotRef{ID: "snap-1"}, Items: items}
}

func propIDs(l usecases.List[fleet.Domain]) []string {
	out := make([]string, len(l.Items))
	for i, d := range l.Items {
		out[i] = d.ID
	}
	return out
}

// propWalk pages a collection with a limit until the cursor ends, checking each page, and answers every id seen.
func propWalk(rt *rapid.T, all usecases.List[fleet.Domain], limit int) []string {
	var got []string
	cursor := ""
	for pages := 0; ; pages++ {
		if pages > len(all.Items)+1 {
			rt.Fatalf("the walk does not end after %d pages of %d items", pages, len(all.Items))
		}
		p, err := usecases.NewPageRequest(limit, cursor)
		if err != nil {
			rt.Fatal(err)
		}
		l, err := usecases.PageList(all, p)
		if err != nil {
			rt.Fatalf("page %d (cursor %q): %v", pages, cursor, err)
		}
		if len(l.Items) > limit || l.Page == nil || l.Page.Limit != limit {
			rt.Fatalf("page %d holds %d items for limit %d (page %+v)", pages, len(l.Items), limit, l.Page)
		}
		got = append(got, propIDs(l)...)
		if l.NextCursor == "" {
			return got
		}
		if len(got) >= len(all.Items) || len(l.Items) != limit {
			rt.Fatalf("a next cursor after %d of %d items on a page of %d (limit %d)", len(got), len(all.Items), len(l.Items), limit)
		}
		cursor = l.NextCursor
	}
}

// TestPageListWalkReassemblesTheCollectionProp: walking a collection page by page with any limit yields every
// item exactly once, in order, each page at most limit long, the cursor empty exactly on the last page.
func TestPageListWalkReassemblesTheCollectionProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		ids := rapid.SliceOfNDistinct(rapid.StringMatching(`[a-z0-9-]{1,8}`), 0, 60, func(s string) string { return s }).Draw(rt, "ids")
		limit := rapid.IntRange(1, usecases.MaxPageLimit).Draw(rt, "limit")
		got := propWalk(rt, propList(ids), limit)
		if !slices.Equal(got, ids) && len(got)+len(ids) > 0 {
			rt.Fatalf("walk = %v, collection = %v", got, ids)
		}
	})
}

// TestPageListCursorSurvivesInsertionsProp: a cursor resumes after the item it names, wherever that item now
// sits, so items added in front of it never repeat or skip an item.
func TestPageListCursorSurvivesInsertionsProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(2, 40).Draw(rt, "n")
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprintf("item-%03d", i)
		}
		limit := rapid.IntRange(1, n-1).Draw(rt, "limit")
		first, err := usecases.PageList(propList(ids), usecases.PageRequest{Limit: limit})
		if err != nil || first.NextCursor == "" {
			rt.Fatalf("first page: %v, cursor %q", err, first.NextCursor)
		}
		front := rapid.IntRange(0, 5).Draw(rt, "inserted")
		grown := slices.Concat(make([]string, 0, front), ids)
		for i := range front {
			grown = slices.Insert(grown, 0, fmt.Sprintf("new-%d", i))
		}
		rest, err := usecases.PageList(propList(grown), usecases.PageRequest{Limit: n, Cursor: first.NextCursor})
		if err != nil {
			rt.Fatalf("a cursor of a collection that only grew: %v", err)
		}
		if want := ids[limit:]; !slices.Equal(propIDs(rest), want) {
			rt.Fatalf("resumed at %v, want %v", propIDs(rest), want)
		}
	})
}

// TestNewPageRequestProp: a limit is valid exactly in 0..500, a cursor in at most 1024 bytes, a cursor without
// a limit gets the default, and the request is paged exactly when it asks for a limit or a cursor.
func TestNewPageRequestProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		limit := rapid.OneOf(rapid.IntRange(-3, 3), rapid.IntRange(usecases.MaxPageLimit-3, usecases.MaxPageLimit+3),
			rapid.IntRange(-3, usecases.MaxPageLimit+3)).Draw(rt, "limit")
		cursor := strings.Repeat("x", rapid.IntRange(1020, 1030).Draw(rt, "cursorLength"))
		if rapid.Bool().Draw(rt, "emptyCursor") {
			cursor = ""
		}
		p, err := usecases.NewPageRequest(limit, cursor)
		bad := limit < 0 || limit > usecases.MaxPageLimit || len(cursor) > 1024
		var ip *usecases.InvalidParameterError
		if bad != errors.As(err, &ip) {
			rt.Fatalf("NewPageRequest(%d, %d bytes) = %v, want invalid: %v", limit, len(cursor), err, bad)
		}
		if bad {
			return
		}
		want := limit
		if cursor != "" && limit == 0 {
			want = usecases.DefaultPageLimit
		}
		if p.Limit != want || p.Cursor != cursor || p.Paged() != (want > 0 || cursor != "") {
			rt.Fatalf("NewPageRequest(%d, %q) = %+v", limit, cursor, p)
		}
	})
}
