package snapshot

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

var eco = []Source{{Kind: SourceEcosystem, Repository: "IQVO/ecosystem", Ref: "develop", Commit: "abc"}}

func TestLifecycle(t *testing.T) {
	s, err := Request("s1", t0.In(time.FixedZone("x", 3600)), "key")
	check(t, err == nil, "request: %v", err)
	check(t, s.ID() == "s1" && s.Status() == Pending && s.IdempotencyKey() == "key", "pending = %+v", s.State())
	check(t, s.RequestedAt().Equal(t0) && s.RequestedAt().Location() == time.UTC, "requested at UTC: %v", s.RequestedAt())
	check(t, s.StartedAt().IsZero() && s.CompletedAt().IsZero() && s.Stats() == nil, "nothing happened yet: %+v", s.State())
	check(t, s.Sources() == nil && s.FailureReason() == "", "no sources, no reason: %+v", s.State())
	err = s.Start(t0.Add(time.Second))
	check(t, err == nil && s.Status() == Importing && s.StartedAt().Equal(t0.Add(time.Second)), "start: %v %+v", err, s.State())
	stats := Stats{Domains: 1, Systems: 2, Services: 3, Messages: 4, Channels: 5, Flows: 6, Entities: 7, Owners: 8, Relationships: 9, Findings: 10}
	err = s.Complete(t0.Add(2*time.Second), eco, stats)
	check(t, err == nil && s.Status() == Completed && s.CompletedAt().Equal(t0.Add(2*time.Second)), "complete: %v %+v", err, s.State())
	check(t, *s.Stats() == stats && reflect.DeepEqual(s.Sources(), eco), "completed = %+v", s.State())
	check(t, errors.Is(s.Fail(t0.Add(3*time.Second), "late"), ErrInvalidTransition), "a completed snapshot never fails")
	check(t, errors.Is(s.Start(t0.Add(3*time.Second)), ErrInvalidTransition), "a completed snapshot never restarts")
	check(t, errors.Is(s.Complete(t0.Add(3*time.Second), eco, stats), ErrInvalidTransition), "a completed snapshot never recompletes")
}

func check(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Fatalf(format, args...)
	}
}

func TestRequestNeedsAnID(t *testing.T) {
	for _, id := range []string{"", "  "} {
		if _, err := Request(id, t0, ""); !errors.Is(err, ErrMissingID) {
			t.Fatalf("Request(%q) err = %v", id, err)
		}
	}
}

func TestCompleteInvariants(t *testing.T) {
	started := func() *Snapshot {
		s, _ := Request("s", t0, "")
		_ = s.Start(t0.Add(time.Minute))
		return s
	}
	s := started()
	if err := s.Complete(t0.Add(2*time.Minute), nil, Stats{}); !errors.Is(err, ErrNoSources) {
		t.Fatalf("no sources: %v", err)
	}
	if err := s.Complete(t0.Add(2*time.Minute), []Source{{Kind: SourcePinnedContracts, Repository: "IQVO/x"}}, Stats{}); !errors.Is(err, ErrNoSources) {
		t.Fatalf("no ecosystem source: %v", err)
	}
	if err := s.Complete(t0.Add(2*time.Minute), []Source{{Kind: SourceEcosystem}}, Stats{}); !errors.Is(err, ErrNoSources) {
		t.Fatalf("an ecosystem source without repository: %v", err)
	}
	if err := s.Complete(t0, eco, Stats{}); !errors.Is(err, ErrClockSkew) {
		t.Fatalf("completed before started: %v", err)
	}
	if err := s.Complete(t0.Add(time.Minute), eco, Stats{}); err != nil {
		t.Fatalf("completing at the start instant is fine: %v", err)
	}
	pending, _ := Request("p", t0, "")
	if err := pending.Complete(t0, eco, Stats{}); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("a pending snapshot cannot complete: %v", err)
	}
	if err := pending.Start(t0.Add(-time.Second)); !errors.Is(err, ErrClockSkew) {
		t.Fatalf("started before requested: %v", err)
	}
	if err := pending.Start(t0); err != nil {
		t.Fatalf("starting at the request instant is fine: %v", err)
	}
}

func TestFail(t *testing.T) {
	pending, _ := Request("p", t0, "")
	if err := pending.Fail(t0, " "); !errors.Is(err, ErrNoReason) {
		t.Fatalf("no reason: %v", err)
	}
	if err := pending.Fail(t0.Add(-time.Second), "x"); !errors.Is(err, ErrClockSkew) {
		t.Fatalf("failed before requested: %v", err)
	}
	if err := pending.Fail(t0, "boom"); err != nil || pending.Status() != Failed || pending.FailureReason() != "boom" || !pending.CompletedAt().Equal(t0) {
		t.Fatalf("pending fail: %v %+v", err, pending.State())
	}
	if err := pending.Fail(t0, "again"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("a failed snapshot never changes: %v", err)
	}
	importing, _ := Request("i", t0, "")
	_ = importing.Start(t0)
	if err := importing.Fail(t0.Add(time.Hour), "timeout"); err != nil || importing.Status() != Failed {
		t.Fatalf("importing fail: %v", err)
	}
}

func TestStateRoundTrip(t *testing.T) {
	s, _ := Request("s", t0, "k")
	_ = s.Start(t0)
	_ = s.Complete(t0.Add(time.Second), eco, Stats{Domains: 3})
	st := s.State()
	back := Rehydrate(st)
	if !reflect.DeepEqual(back.State(), st) {
		t.Fatalf("round trip = %+v, want %+v", back.State(), st)
	}
	st.Sources[0].Commit = "mutated"
	if s.Sources()[0].Commit != "abc" {
		t.Fatal("State returns a copy of the sources")
	}
	src := s.Sources()
	src[0].Commit = "mutated"
	if s.Sources()[0].Commit != "abc" {
		t.Fatal("Sources returns a copy")
	}
	in := []Source{{Kind: SourceEcosystem, Repository: "r"}}
	c, _ := Request("c", t0, "")
	_ = c.Start(t0)
	_ = c.Complete(t0, in, Stats{})
	in[0].Repository = "mutated"
	if c.Sources()[0].Repository != "r" {
		t.Fatal("Complete copies the sources")
	}
}
