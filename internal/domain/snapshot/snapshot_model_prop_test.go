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

// snapModel is the Snapshot lifecycle as ADR 0003 states it, kept apart from the aggregate's code: the
// status enum, the three stamps (stored as UTC instants), what a completed import read and why a failed one
// failed. pending -> importing -> completed | failed; pending -> failed; completed and failed never change.
type snapModel struct {
	id, key   string
	by        snapshot.Initiator
	status    snapshot.Status
	requested time.Time
	started   time.Time
	ended     time.Time
	reason    string
	sources   []snapshot.Source
	stats     *snapshot.Stats
}

// snapView is everything a snapshot shows through its getters.
type snapView struct {
	ID, Key       string
	By            snapshot.Initiator
	Status        snapshot.Status
	RequestedAt   time.Time
	StartedAt     time.Time
	CompletedAt   time.Time
	FailureReason string
	Sources       []snapshot.Source
	Stats         *snapshot.Stats
}

func (m *snapModel) view() snapView {
	return snapView{ID: m.id, Key: m.key, By: m.by, Status: m.status, RequestedAt: m.requested, StartedAt: m.started,
		CompletedAt: m.ended, FailureReason: m.reason, Sources: m.sources, Stats: m.stats}
}

func snapViewOf(s *snapshot.Snapshot) snapView {
	return snapView{ID: s.ID(), Key: s.IdempotencyKey(), By: s.InitiatedBy(), Status: s.Status(), RequestedAt: s.RequestedAt(),
		StartedAt: s.StartedAt(), CompletedAt: s.CompletedAt(), FailureReason: s.FailureReason(), Sources: s.Sources(), Stats: s.Stats()}
}

// snapHarness drives one snapshot (and, through request, the next one) with every command of the aggregate,
// legal and illegal, and compares each answer with snapModel.
type snapHarness struct {
	s   *snapshot.Snapshot
	m   snapModel
	cov *modelCoverage
}

var (
	snapDeltas = []time.Duration{-2 * time.Second, -time.Nanosecond, 0, time.Nanosecond, 3 * time.Second}
	snapIDs    = []string{"snap-1", "snap-2", " s-3 ", "", " ", "\t\n"}
	snapKeys   = []string{"", "key-1"}
	snapBy     = []snapshot.Initiator{{}, {Name: "ops-agent", Via: snapshot.ViaMCP}}
	snapPool   = []snapshot.Source{
		{Kind: snapshot.SourceEcosystem, Repository: "IQVO/ecosystem", Ref: "develop", Commit: "c1"},
		{Kind: snapshot.SourceEcosystem},                                            // no repository: not an ecosystem read
		{Kind: snapshot.SourceSystemBundle, Repository: "IQVO/x", Version: "1.0.0"}, // not the ecosystem
		{Kind: snapshot.SourceHelmChart, Repository: "IQVO/x", Path: "charts/x"},
	}
	snapReasons = []string{"github is down", " x ", "", " \t", "\n", "\u00a0"}
)

// at draws an instant at a boundary of the model's clock: just before, at or just after the request (or the
// start, once there is one), in any zone.
func (h *snapHarness) at(t *rapid.T) time.Time {
	base := h.m.requested
	if !h.m.started.IsZero() && rapid.Bool().Draw(t, "fromStart") {
		base = h.m.started
	}
	d := rapid.SampledFrom(snapDeltas).Draw(t, "delta")
	return base.Add(d).In(time.FixedZone("z", rapid.IntRange(-12, 12).Draw(t, "zoneHours")*3600))
}

// expect checks the error a command returned against the model's prediction, applies the model update when it
// predicts acceptance, records the outcome and compares every getter with the model (so a refused command
// provably changed nothing).
func (h *snapHarness) expect(t *rapid.T, label string, got, want error, apply func()) {
	switch {
	case want != nil && !errors.Is(got, want):
		t.Fatalf("%s: error %v, the model predicts %v", label, got, want)
	case want == nil && got != nil:
		t.Fatalf("%s: refused with %v, the model accepts it", label, got)
	case want == nil:
		apply()
	}
	h.cov.outcome(label)
	h.observe(t)
}

// observe compares every getter with the model.
func (h *snapHarness) observe(t *rapid.T) {
	if got, want := snapViewOf(h.s), h.m.view(); !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot differs from the model:\n got %+v\nwant %+v", got, want)
	}
}

func snapBlank(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return !unicode.IsSpace(r) }) < 0
}

// request opens a new snapshot (a blank id is refused and the current one stays the harness's subject).
func (h *snapHarness) request(t *rapid.T) {
	id := rapid.SampledFrom(snapIDs).Draw(t, "id")
	key := rapid.SampledFrom(snapKeys).Draw(t, "key")
	by := rapid.SampledFrom(snapBy).Draw(t, "by")
	at := h.m.requested.Add(time.Duration(rapid.IntRange(0, 90).Draw(t, "later")) * time.Second).
		In(time.FixedZone("z", rapid.IntRange(-12, 12).Draw(t, "zoneHours")*3600))
	s, err := snapshot.RequestBy(id, at, key, by)
	if snapBlank(id) {
		if !errors.Is(err, snapshot.ErrMissingID) || s != nil {
			t.Fatalf("RequestBy(%q) = %v, %v; want ErrMissingID and no snapshot", id, s, err)
		}
		h.cov.outcome("request:blank")
		h.observe(t)
		return
	}
	if err != nil {
		t.Fatalf("RequestBy(%q): %v", id, err)
	}
	h.s, h.m = s, snapModel{id: id, key: key, by: by, status: snapshot.Pending, requested: at.UTC()}
	h.cov.outcome("request:ok")
	h.observe(t)
}

func (h *snapHarness) predictStart(now time.Time) (string, error) {
	switch {
	case h.m.status != snapshot.Pending:
		return "invalid", snapshot.ErrInvalidTransition
	case now.Before(h.m.requested):
		return "skew", snapshot.ErrClockSkew
	}
	return "ok", nil
}

func (h *snapHarness) start(t *rapid.T) {
	now := h.at(t)
	label, want := h.predictStart(now)
	err := h.s.Start(now)
	h.expect(t, "start:"+label, err, want, func() { h.m.status, h.m.started = snapshot.Importing, now.UTC() })
}

func snapHasEcosystem(srcs []snapshot.Source) bool {
	for _, s := range srcs {
		if s.Kind == "ecosystem" && len(s.Repository) > 0 {
			return true
		}
	}
	return false
}

func (h *snapHarness) predictComplete(now time.Time, srcs []snapshot.Source) (string, error) {
	switch {
	case h.m.status != snapshot.Importing:
		return "invalid", snapshot.ErrInvalidTransition
	case !snapHasEcosystem(srcs):
		return "nosources", snapshot.ErrNoSources
	case now.Before(h.m.started):
		return "skew", snapshot.ErrClockSkew
	}
	return "ok", nil
}

func (h *snapHarness) complete(t *rapid.T) {
	now := h.at(t)
	srcs := rapid.SliceOfN(rapid.SampledFrom(snapPool), 0, 3).Draw(t, "sources")
	if len(srcs) == 0 && rapid.Bool().Draw(t, "nilSources") {
		srcs = nil
	}
	stats := snapshot.Stats{Systems: rapid.IntRange(0, 50).Draw(t, "systems"), Messages: rapid.IntRange(0, 9).Draw(t, "messages"),
		Findings: rapid.IntRange(0, 50).Draw(t, "findings")}
	label, want := h.predictComplete(now, srcs)
	err := h.s.Complete(now, srcs, stats)
	h.expect(t, "complete:"+label, err, want, func() {
		kept := stats
		h.m.status, h.m.ended, h.m.sources, h.m.stats = snapshot.Completed, now.UTC(), append([]snapshot.Source{}, srcs...), &kept
	})
	if len(srcs) > 0 { // the snapshot keeps its own copy: a caller editing its slice afterwards changes nothing
		srcs[0].Commit = "edited-by-caller"
		h.observe(t)
	}
}

func (h *snapHarness) predictFail(now time.Time, reason string) (string, error) {
	switch {
	case h.m.status != snapshot.Pending && h.m.status != snapshot.Importing:
		return "invalid", snapshot.ErrInvalidTransition
	case snapBlank(reason):
		return "noreason", snapshot.ErrNoReason
	case now.Before(h.m.requested): // compared with the request, not the start: PBT.md observation O6
		return "skew", snapshot.ErrClockSkew
	}
	return "ok-" + string(h.m.status), nil
}

func (h *snapHarness) fail(t *rapid.T) {
	now := h.at(t)
	reason := rapid.SampledFrom(snapReasons).Draw(t, "reason")
	label, want := h.predictFail(now, reason)
	err := h.s.Fail(now, reason)
	h.expect(t, "fail:"+label, err, want, func() { h.m.status, h.m.ended, h.m.reason = snapshot.Failed, now.UTC(), reason })
}

// check is the invariant after every step: the getters match the model, the persisted form rebuilds the same
// snapshot (Rehydrate(State()) == x, both ways), the getters hand out copies, and the stamps are ordered.
func (h *snapHarness) check(t *rapid.T) {
	h.observe(t)
	st := h.s.State()
	re := snapshot.Rehydrate(st)
	if got := snapViewOf(re); !reflect.DeepEqual(got, h.m.view()) {
		t.Fatalf("Rehydrate(State()) differs from the snapshot:\n got %+v\nwant %+v", got, h.m.view())
	}
	if again := re.State(); !reflect.DeepEqual(again, st) {
		t.Fatalf("State() of the rehydrated snapshot changed: %+v -> %+v", st, again)
	}
	if srcs := h.s.Sources(); len(srcs) > 0 {
		srcs[0].Repository = "edited-by-reader"
		st.Sources[0].Repository = "edited-by-repository"
		h.observe(t)
	}
	if !h.m.started.IsZero() && h.m.started.Before(h.m.requested) {
		t.Fatalf("model started %v before requested %v", h.m.started, h.m.requested)
	}
	if !h.m.ended.IsZero() && h.m.ended.Before(h.m.requested) {
		t.Fatalf("model ended %v before requested %v", h.m.ended, h.m.requested)
	}
}

func runSnapshotModel(t *testing.T, cov *modelCoverage) {
	rapid.Check(t, func(rt *rapid.T) {
		s, err := snapshot.Request("snap-0", propT0, "")
		if err != nil {
			rt.Fatal(err)
		}
		h := &snapHarness{s: s, m: snapModel{id: "snap-0", status: snapshot.Pending, requested: propT0}, cov: cov}
		cov.repeat(rt, map[string]func(*rapid.T){"request": h.request, "start": h.start, "complete": h.complete, "fail": h.fail,
			"observe": h.observe}, h.check, func() string { return string(h.m.status) })
	})
}

// TestSnapshotModelProp: random Request/Start/Complete/Fail sequences, legal and illegal, with clocks at every
// boundary, agree with snapModel: each accepted command makes exactly the documented move, each refused one
// answers the documented error (errors.Is) and changes nothing, completed and failed are terminal, and
// Rehydrate(State()) rebuilds the same snapshot after every step.
func TestSnapshotModelProp(t *testing.T) { runSnapshotModel(t, nil) }

// TestSnapshotModelPropCoverage: the generator reaches every state and every outcome of every command
// (stable at rapid's default 100 checks, which gremlins runs).
func TestSnapshotModelPropCoverage(t *testing.T) {
	cov := newModelCoverage()
	runSnapshotModel(t, cov)
	cov.require(t, []string{"importing", "completed", "failed"}, []string{
		"request:ok", "request:blank",
		"start:ok", "start:invalid", "start:skew",
		"complete:ok", "complete:invalid", "complete:nosources", "complete:skew",
		"fail:ok-pending", "fail:ok-importing", "fail:invalid", "fail:noreason", "fail:skew",
	})
}
