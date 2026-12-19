package snapshot_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

var propT0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// TestRequestRejectsBlankIDProp: only an id with a non-space character opens a snapshot; the id is kept
// verbatim and the request time is stored in UTC.
func TestRequestRejectsBlankIDProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		id := rapid.StringMatching(`[ \t\n]{0,3}[a-z0-9-]{0,6}[ \t]{0,2}`).Draw(rt, "id")
		at := propT0.In(time.FixedZone("z", rapid.IntRange(-12, 12).Draw(rt, "zone")*3600))
		s, err := snapshot.Request(id, at, "")
		blank := len(strings.TrimSpace(id)) == 0
		if blank != errors.Is(err, snapshot.ErrMissingID) {
			rt.Fatalf("Request(%q): err %v, blank %v", id, err, blank)
		}
		if err == nil && (s.ID() != id || s.Status() != snapshot.Pending || !s.RequestedAt().Equal(at) || s.RequestedAt().Location() != time.UTC) {
			rt.Fatalf("Request(%q) = %+v", id, s.State())
		}
	})
}

// initiatorWantsError restates the rule: an empty (trimmed) name is the unattributed zero value and needs no
// check; otherwise name and channel must each be at most 128 bytes without a control character.
func initiatorWantsError(name, via string) bool {
	name, via = strings.TrimSpace(name), strings.TrimSpace(via)
	bad := func(v string) bool { return len(v) > 128 || strings.ContainsFunc(v, unicode.IsControl) }
	return name != "" && (bad(name) || bad(via))
}

// TestNewInitiatorProp: an initiator is accepted exactly when its trimmed name is empty (the unattributed
// zero value) or both parts are at most 128 bytes without a control character; an accepted one is trimmed
// and re-validating it changes nothing.
func TestNewInitiatorProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		name := rapid.OneOf(rapid.StringMatching(`[ a-z:-]{0,12}`), rapid.String(), rapid.StringMatching(`.{120,140}`), rapid.StringMatching(`[a-z]{126,131}`)).Draw(rt, "name")
		via := rapid.OneOf(rapid.SampledFrom([]string{"", "mcp", " mcp "}), rapid.String(), rapid.StringMatching(`[a-z]{126,131}`)).Draw(rt, "via")
		got, err := snapshot.NewInitiator(name, via)
		if wantErr := initiatorWantsError(name, via); wantErr != (err != nil) {
			rt.Fatalf("NewInitiator(%q, %q): err %v, want an error: %v", name, via, err, wantErr)
		}
		if err != nil {
			if !errors.Is(err, snapshot.ErrInvalidInitiator) || !got.IsZero() {
				rt.Fatalf("NewInitiator(%q, %q) = %+v, %v", name, via, got, err)
			}
			return
		}
		if (strings.TrimSpace(name) == "") != got.IsZero() || got.Name != strings.TrimSpace(got.Name) || got.Via != strings.TrimSpace(got.Via) {
			rt.Fatalf("NewInitiator(%q, %q) = %+v: not the zero value for a blank name, or not trimmed", name, via, got)
		}
		if again, err := snapshot.NewInitiator(got.Name, got.Via); err != nil || again != got {
			rt.Fatalf("NewInitiator is not idempotent: %+v -> %+v, %v", got, again, err)
		}
	})
}
