package usecases_test

import (
	"errors"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// FuzzPageListCursor: any cursor string either pages the collection or is refused with an invalid-parameter
// error naming the cursor (never a panic, never another error); an accepted page respects the limit.
func FuzzPageListCursor(f *testing.F) {
	all := propList([]string{"a", "b", "c", "d", "e"})
	first, _ := usecases.PageList(all, usecases.PageRequest{Limit: 2})
	for _, s := range []string{"", first.NextCursor, "!!", "e30", "eyJzIjoic25hcC0xIiwibyI6MCwiayI6ImEifQ", "eyJzIjoic25hcC0xIiwibyI6OTk5OTk5OTk5OTk5LCJrIjoiYSJ9", "eyJzIjoieCIsIm8iOjIsImsiOiJiIn0"} {
		f.Add(s, 2)
	}
	f.Fuzz(func(t *testing.T, cursor string, limit int) {
		p, err := usecases.NewPageRequest(limit, cursor)
		if err != nil {
			var ip *usecases.InvalidParameterError
			if !errors.As(err, &ip) {
				t.Fatalf("NewPageRequest(%d, %q): %v", limit, cursor, err)
			}
			return
		}
		l, err := usecases.PageList(all, p)
		if err != nil {
			var ip *usecases.InvalidParameterError
			if !errors.As(err, &ip) || ip.Name != "cursor" {
				t.Fatalf("PageList(%+v) = %v, want an invalid cursor", p, err)
			}
			return
		}
		if p.Limit > 0 && len(l.Items) > p.Limit {
			t.Fatalf("page of %d for limit %d", len(l.Items), p.Limit)
		}
	})
}
