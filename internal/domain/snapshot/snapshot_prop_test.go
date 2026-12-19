package snapshot_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

var propT0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// snapshotHarness fires random lifecycle commands (with plausible and implausible clocks, sources and
// reasons) at one snapshot and compares every outcome with the documented lifecycle
// pending -> importing -> completed | failed (ADR 0003): a refused command changes nothing, an
// accepted one makes exactly the documented move, and a completed or failed snapshot never changes.
type snapshotHarness struct {
	s    *snapshot.Snapshot
	want snapshot.Status
	req  time.Time
}

func (h *snapshotHarness) now(t *rapid.T) time.Time {
	d := time.Duration(rapid.IntRange(-3, 20).Draw(t, "offsetSeconds")) * time.Second
	zone := time.FixedZone("z", rapid.IntRange(-12, 12).Draw(t, "zoneHours")*3600)
	return h.req.Add(d).In(zone)
}

// refused checks a command that must be refused: the error is the expected one and nothing moved.
func (h *snapshotHarness) refused(t *rapid.T, name string, before snapshot.State, err, want error) {
	if !errors.Is(err, want) {
		t.Fatalf("%s from %s: error %v, want %v", name, before.Status, err, want)
	}
	if after := h.s.State(); !reflect.DeepEqual(before, after) {
		t.Fatalf("%s refused (%v) but changed the snapshot: %+v -> %+v", name, err, before, after)
	}
}

func (h *snapshotHarness) start(t *rapid.T) {
	now, before := h.now(t), h.s.State()
	err := h.s.Start(now)
	switch {
	case before.Status != snapshot.Pending:
		h.refused(t, "Start", before, err, snapshot.ErrInvalidTransition)
	case now.Before(before.RequestedAt):
		h.refused(t, "Start", before, err, snapshot.ErrClockSkew)
	default:
		if err != nil || h.s.Status() != snapshot.Importing || !h.s.StartedAt().Equal(now) {
			t.Fatalf("Start of a pending snapshot at %v: err %v, state %+v", now, err, h.s.State())
		}
		h.want = snapshot.Importing
	}
}

func (h *snapshotHarness) complete(t *rapid.T) {
	now, before := h.now(t), h.s.State()
	srcs := rapid.SampledFrom([][]snapshot.Source{
		{{Kind: snapshot.SourceEcosystem, Repository: "IQVO/ecosystem", Commit: "c1"}, {Kind: snapshot.SourceHelmChart, Repository: "IQVO/x"}},
		{{Kind: snapshot.SourceEcosystem}},                          // no repository: not an ecosystem read
		{{Kind: snapshot.SourceSystemBundle, Repository: "IQVO/x"}}, // no ecosystem source
		nil,
	}).Draw(t, "sources")
	stats := snapshot.Stats{Systems: rapid.IntRange(0, 50).Draw(t, "systems"), Findings: rapid.IntRange(0, 50).Draw(t, "findings")}
	err := h.s.Complete(now, srcs, stats)
	hasEco := len(srcs) > 0 && srcs[0].Kind == snapshot.SourceEcosystem && srcs[0].Repository != ""
	switch {
	case before.Status != snapshot.Importing:
		h.refused(t, "Complete", before, err, snapshot.ErrInvalidTransition)
	case !hasEco:
		h.refused(t, "Complete", before, err, snapshot.ErrNoSources)
	case now.Before(before.StartedAt):
		h.refused(t, "Complete", before, err, snapshot.ErrClockSkew)
	default:
		if err != nil || h.s.Status() != snapshot.Completed || !h.s.CompletedAt().Equal(now) ||
			h.s.Stats() == nil || *h.s.Stats() != stats || !reflect.DeepEqual(h.s.Sources(), srcs) {
			t.Fatalf("Complete at %v: err %v, state %+v", now, err, h.s.State())
		}
		// the snapshot keeps its own copy of the sources: a caller editing its slice changes nothing
		srcs[0].Commit = "mutated"
		if h.s.Sources()[0].Commit == "mutated" {
			t.Fatalf("Complete kept the caller's slice")
		}
		h.want = snapshot.Completed
	}
}

func (h *snapshotHarness) fail(t *rapid.T) {
	now, before := h.now(t), h.s.State()
	reason := rapid.SampledFrom([]string{"github is down", "", "  \t", " x "}).Draw(t, "reason")
	err := h.s.Fail(now, reason)
	open := before.Status == snapshot.Pending || before.Status == snapshot.Importing
	switch {
	case !open:
		h.refused(t, "Fail", before, err, snapshot.ErrInvalidTransition)
	case reason == "" || reason == "  \t":
		h.refused(t, "Fail", before, err, snapshot.ErrNoReason)
	case now.Before(before.RequestedAt):
		h.refused(t, "Fail", before, err, snapshot.ErrClockSkew)
	default:
		if err != nil || h.s.Status() != snapshot.Failed || h.s.FailureReason() != reason || !h.s.CompletedAt().Equal(now) {
			t.Fatalf("Fail(%q) at %v: err %v, state %+v", reason, now, err, h.s.State())
		}
		h.want = snapshot.Failed
	}
}

// check holds after every step: the status is the model's, the stamps are UTC and ordered, the stats and
// sources belong to a completed snapshot only, and the persisted form rebuilds the same snapshot.
func (h *snapshotHarness) check(t *rapid.T) {
	st := h.s.State()
	if st.Status != h.want {
		t.Fatalf("status %s, the lifecycle says %s", st.Status, h.want)
	}
	h.checkStamps(t, st)
	if st.Status == snapshot.Completed && (st.Stats == nil || len(st.Sources) == 0 || st.FailureReason != "") {
		t.Fatalf("completed snapshot without stats/sources, or with a failure reason: %+v", st)
	}
	if st.Status != snapshot.Completed && (st.Stats != nil || len(st.Sources) != 0) {
		t.Fatalf("a %s snapshot holds stats or sources: %+v", st.Status, st)
	}
	if st.Status == snapshot.Failed && st.FailureReason == "" {
		t.Fatalf("failed snapshot without a reason")
	}
	if re := snapshot.Rehydrate(st).State(); !reflect.DeepEqual(re, st) {
		t.Fatalf("Rehydrate(State()) changed the state: %+v -> %+v", st, re)
	}
}

func (h *snapshotHarness) checkStamps(t *rapid.T, st snapshot.State) {
	for _, ts := range []time.Time{st.RequestedAt, st.StartedAt, st.CompletedAt} {
		if !ts.IsZero() && ts.Location() != time.UTC {
			t.Fatalf("a timestamp is not UTC: %v", ts)
		}
	}
	if !st.StartedAt.IsZero() && st.StartedAt.Before(st.RequestedAt) {
		t.Fatalf("started %v before requested %v", st.StartedAt, st.RequestedAt)
	}
	if !st.CompletedAt.IsZero() && st.CompletedAt.Before(st.RequestedAt) {
		t.Fatalf("ended %v before requested %v", st.CompletedAt, st.RequestedAt)
	}
}

// TestSnapshotLifecycleProp: random Start/Complete/Fail sequences follow the lifecycle, refusals
// change nothing, and a completed or failed snapshot is terminal.
func TestSnapshotLifecycleProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s, err := snapshot.Request("snap-1", propT0, rapid.SampledFrom([]string{"", "key-1"}).Draw(rt, "key"))
		if err != nil {
			rt.Fatal(err)
		}
		h := &snapshotHarness{s: s, want: snapshot.Pending, req: propT0}
		rt.Repeat(map[string]func(*rapid.T){"start": h.start, "complete": h.complete, "fail": h.fail, "": h.check})
	})
}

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
