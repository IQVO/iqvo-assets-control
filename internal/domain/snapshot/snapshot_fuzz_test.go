package snapshot_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// FuzzNewInitiator: any name and channel never panic; an accepted initiator is trimmed, at most 128 bytes
// per part, free of control characters, and validating it again returns it unchanged.
func FuzzNewInitiator(f *testing.F) {
	for _, s := range [][2]string{{"agent:ops", "mcp"}, {"", "mcp"}, {"  ", ""}, {"a\x00b", "mcp"}, {"ok", "bad\nvia"}, {strings.Repeat("x", 129), ""}} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, name, via string) {
		got, err := snapshot.NewInitiator(name, via)
		if err != nil {
			if !errors.Is(err, snapshot.ErrInvalidInitiator) || !got.IsZero() {
				t.Fatalf("NewInitiator(%q, %q) = %+v, %v", name, via, got, err)
			}
			return
		}
		for _, v := range []string{got.Name, got.Via} {
			if len(v) > 128 || v != strings.TrimSpace(v) || strings.ContainsFunc(v, unicode.IsControl) {
				t.Fatalf("NewInitiator(%q, %q) accepted %+v", name, via, got)
			}
		}
		if again, err := snapshot.NewInitiator(got.Name, got.Via); err != nil || again != got {
			t.Fatalf("not idempotent: %+v -> %+v, %v", got, again, err)
		}
	})
}

// FuzzRequestBy: any id, key and initiator never panic; a pending snapshot carries them verbatim.
func FuzzRequestBy(f *testing.F) {
	f.Add("snap-1", "key", "agent", "mcp")
	f.Add(" ", "", "", "")
	f.Fuzz(func(t *testing.T, id, key, name, via string) {
		by, _ := snapshot.NewInitiator(name, via)
		s, err := snapshot.RequestBy(id, time.Unix(0, 0), key, by)
		if err != nil {
			if !errors.Is(err, snapshot.ErrMissingID) || strings.TrimSpace(id) != "" {
				t.Fatalf("RequestBy(%q) = %v", id, err)
			}
			return
		}
		if s.ID() != id || s.IdempotencyKey() != key || s.InitiatedBy() != by || s.Status() != snapshot.Pending {
			t.Fatalf("RequestBy(%q, %q) = %+v", id, key, s.State())
		}
	})
}
