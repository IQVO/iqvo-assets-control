package usecases_test

import (
	"errors"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// The service publishes no events (no Kafka in v1, ADR 0001/0003): "no second event" for this service means no
// second snapshot queued and no second bundle stored, which the model checks after every step.

var (
	errSvcDown = errors.New("tarball 502 (model outage)")
	errSvcSave = errors.New("disk full (model outage)")
)

// The service's configuration as the world wires it (DefaultConfig with Retention 2), restated.
const (
	svcRetention  = 2
	svcStaleAfter = 30 * time.Minute
	svcBackoff    = 15 * time.Minute
)

// svcSnap is one snapshot as the model expects the service to hold it.
type svcSnap struct {
	id, key string
	by      snapshot.Initiator
	status  string
	seq     int
	req     time.Time
	started time.Time
	ended   time.Time
	cause   string // text a failed snapshot's reason holds
}

// svcSnapView is what the model compares of a snapshot view.
type svcSnapView struct {
	ID, Status            string
	Requested, Start, End int64
	By                    snapshot.Initiator
	Failed, Stats, Eco    bool
}

func svcNanos(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

func svcNanosOf(t *time.Time) int64 {
	if t == nil {
		return 0
	}
	return svcNanos(*t)
}

func (s *svcSnap) view() svcSnapView {
	return svcSnapView{ID: s.id, Status: s.status, Requested: svcNanos(s.req), Start: svcNanos(s.started), End: svcNanos(s.ended),
		By: s.by, Failed: s.status == "failed", Stats: s.status == "completed", Eco: s.status == "completed"}
}

func svcViewOf(v usecases.SnapshotView, cause string) svcSnapView {
	by := snapshot.Initiator{}
	if v.InitiatedBy != nil {
		by = *v.InitiatedBy
	}
	eco := len(v.Sources) > 0 && v.Sources[0].Kind == snapshot.SourceEcosystem && v.Sources[0].Repository == "IQVO/ecosystem"
	return svcSnapView{ID: v.ID, Status: v.Status, Requested: svcNanos(v.RequestedAt), Start: svcNanosOf(v.StartedAt),
		End: svcNanosOf(v.CompletedAt), By: by, Failed: v.FailureReason != "" && strings.Contains(v.FailureReason, cause),
		Stats: v.Stats != nil, Eco: eco}
}

// svcModel is the import queue as ADR 0003 describes it: snapshots by id in request order, the ids already
// answered, the pushed bundles, and whether the sources or the store are down.
type svcModel struct {
	snaps     map[string]*svcSnap
	seq       int
	seen      map[string]bool
	bundles   []svcBundle
	sha       map[string]string
	down      bool
	saveFails bool
}

func (m *svcModel) add(id, key string, by snapshot.Initiator, now time.Time) *svcSnap {
	m.seq++
	s := &svcSnap{id: id, key: key, by: by, status: "pending", seq: m.seq, req: now}
	m.snaps[id], m.seen[id] = s, true
	return s
}

// ordered lists the snapshots newest request first.
func (m *svcModel) ordered() []*svcSnap {
	out := make([]*svcSnap, 0, len(m.snaps))
	for _, s := range m.snaps {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].seq > out[j].seq })
	return out
}

// oldest is the oldest snapshot in one of the statuses, or nil.
func (m *svcModel) oldest(statuses ...string) *svcSnap {
	var best *svcSnap
	for _, s := range m.snaps {
		if slices.Contains(statuses, s.status) && (best == nil || s.seq < best.seq) {
			best = s
		}
	}
	return best
}

func (m *svcModel) byKey(key string) *svcSnap {
	for _, s := range m.snaps {
		if key != "" && s.key == key {
			return s
		}
	}
	return nil
}

func (m *svcModel) latestCompleted() *svcSnap {
	var best *svcSnap
	for _, s := range m.snaps {
		if s.status == "completed" && (best == nil || s.ended.After(best.ended)) {
			best = s
		}
	}
	return best
}

// prune keeps the newest svcRetention completed snapshots and drops completed and failed ones that ended
// before the oldest of them.
func (m *svcModel) prune() int {
	var ends []time.Time
	for _, s := range m.snaps {
		if s.status == "completed" {
			ends = append(ends, s.ended)
		}
	}
	if len(ends) <= svcRetention {
		return 0
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i].After(ends[j]) })
	cut, removed := ends[svcRetention-1], 0
	for id, s := range m.snaps {
		if (s.status == "completed" || s.status == "failed") && s.ended.Before(cut) {
			delete(m.snaps, id)
			removed++
		}
	}
	return removed
}

// svcHarness drives the service (and the MCP requester over the same queue) and compares every answer with
// svcModel.
type svcHarness struct {
	w   *world
	req *usecases.SnapshotRequester
	m   svcModel
	cov *modelCoverage
}

func (h *svcHarness) predictRequest(key string) (string, *svcSnap, bool) {
	if s := h.m.byKey(key); s != nil {
		return "replay", s, true
	}
	if s := h.m.oldest("pending", "importing"); s != nil {
		return "join", s, false
	}
	return "new", nil, false
}

// request is POST /v1/snapshots (unattributed) or request_snapshot_refresh over MCP (attributed).
func (h *svcHarness) request(t *rapid.T) {
	h.doRequest(t, rapid.SampledFrom([]string{"", "k1", "k2"}).Draw(t, "key"), rapid.Bool().Draw(t, "viaMCP"))
}

// cycle is the happy path the schedule and the worker run most of the time: an unkeyed REST request, then a
// worker run (same postconditions as request and run). It makes deep states (retention pruning) common.
func (h *svcHarness) cycle(t *rapid.T) {
	h.doRequest(t, "", false)
	h.run(t)
}

func (h *svcHarness) doRequest(t *rapid.T, key string, viaMCP bool) {
	via, by := "rest", snapshot.Initiator{}
	var v usecases.SnapshotView
	var replayed bool
	var err error
	label, want, wantReplayed := h.predictRequest(key)
	if viaMCP {
		via, by = "mcp", snapshot.Initiator{Name: "ops-agent", Via: snapshot.ViaMCP}
		v, replayed, err = h.req.RequestImportInitiatedBy(ctx, key, by)
	} else {
		v, replayed, err = h.w.svc.RequestImport(ctx, key)
	}
	if err != nil {
		t.Fatalf("%s request %q: %v", via, key, err)
	}
	if want == nil {
		if h.m.seen[v.ID] {
			t.Fatalf("%s request %q answered %s, an id already used", via, key, v.ID)
		}
		want = h.m.add(v.ID, key, by, h.w.clock.Now())
	}
	if replayed != wantReplayed || !reflect.DeepEqual(svcViewOf(v, want.cause), want.view()) {
		t.Fatalf("%s request %q (%s): got %+v replayed %v, want %+v replayed %v", via, key, label, v, replayed, want.view(), wantReplayed)
	}
	h.cov.outcome(via + ":" + label)
}

func (h *svcHarness) predictSchedule(interval time.Duration, now time.Time) string {
	if interval <= 0 {
		return "off"
	}
	if h.m.oldest("pending", "importing") != nil {
		return "active"
	}
	if lc := h.m.latestCompleted(); lc != nil && now.Sub(lc.ended) < interval {
		return "fresh"
	}
	if all := h.m.ordered(); len(all) > 0 && all[0].status == "failed" && now.Sub(all[0].ended) < svcBackoff {
		return "backoff"
	}
	return "new"
}

func (h *svcHarness) schedule(t *rapid.T) {
	interval := rapid.SampledFrom([]time.Duration{0, 10 * time.Minute, time.Hour}).Draw(t, "interval")
	now := h.w.clock.Now()
	label := h.predictSchedule(interval, now)
	queued, err := h.w.svc.ScheduleImport(ctx, interval)
	if err != nil || queued != (label == "new") {
		t.Fatalf("ScheduleImport(%v) = %v, %v; the model says %s", interval, queued, err, label)
	}
	if queued {
		h.m.add(h.newID(t), "", snapshot.Initiator{}, now)
	}
	h.cov.outcome("schedule:" + label)
}

// newID is the one listed snapshot the model does not know yet (the id the schedule minted).
func (h *svcHarness) newID(t *rapid.T) string {
	all, err := h.w.svc.ListSnapshots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var fresh []string
	for _, v := range all {
		if h.m.snaps[v.ID] == nil {
			fresh = append(fresh, v.ID)
		}
	}
	if len(fresh) != 1 || h.m.seen[fresh[0]] {
		t.Fatalf("the schedule queued %v, want exactly one fresh snapshot", fresh)
	}
	return fresh[0]
}

func (h *svcHarness) run(t *rapid.T) {
	h.w.clock.Advance(time.Second)
	now := h.w.clock.Now()
	claimed, err := h.w.svc.RunNextImport(ctx)
	p := h.m.oldest("pending")
	if p == nil {
		if claimed || err != nil {
			t.Fatalf("RunNextImport with nothing pending = %v, %v", claimed, err)
		}
		h.cov.outcome("run:empty")
		return
	}
	if !claimed {
		t.Fatalf("RunNextImport did not claim %s", p.id)
	}
	p.started, p.ended = now, now
	h.cov.outcome("run:" + h.ended(t, p, err))
}

// ended applies the end of a claimed import to the model and checks the error the run answered.
func (h *svcHarness) ended(t *rapid.T, p *svcSnap, err error) string {
	cause, label := errSvcDown, "down"
	switch {
	case h.m.down:
	case h.m.saveFails:
		cause, label = errSvcSave, "savefail"
	default:
		if err != nil {
			t.Fatalf("RunNextImport of %s: %v", p.id, err)
		}
		p.status = "completed"
		if h.m.prune() > 0 {
			return "pruned"
		}
		return "completed"
	}
	if !errors.Is(err, cause) {
		t.Fatalf("RunNextImport of %s: error %v, want %v", p.id, err, cause)
	}
	p.status, p.cause = "failed", cause.Error()
	return label
}

// crash is a worker that claimed the oldest pending import and died before ending it (one draw in three, so
// the queue is not blocked most of the time).
func (h *svcHarness) crash(t *rapid.T) {
	if rapid.IntRange(0, 2).Draw(t, "crashes") != 0 {
		return
	}
	now := h.w.clock.Now()
	sn, err := h.w.store.ClaimNext(ctx, func(s *snapshot.Snapshot) error { return s.Start(now) })
	p := h.m.oldest("pending")
	if err != nil || (sn == nil) != (p == nil) || (p != nil && sn.ID() != p.id) {
		t.Fatalf("ClaimNext = %v, %v; the model's oldest pending is %+v", sn, err, p)
	}
	if p == nil {
		h.cov.outcome("crash:empty")
		return
	}
	p.status, p.started = "importing", now
	h.cov.outcome("crash:claimed")
}

func (h *svcHarness) failStale(t *rapid.T) {
	now := h.w.clock.Now()
	n, err := h.w.svc.FailStale(ctx)
	want := 0
	for _, s := range h.m.snaps {
		if s.status == "importing" && s.started.Before(now.Add(-svcStaleAfter)) {
			s.status, s.ended, s.cause = "failed", now, "abandoned"
			want++
		}
	}
	if err != nil || n != want {
		t.Fatalf("FailStale = %d, %v; the model fails %d", n, err, want)
	}
	h.cov.outcome(map[bool]string{true: "stale:failed", false: "stale:none"}[want > 0])
}

func (h *svcHarness) advance(t *rapid.T) {
	d := rapid.SampledFrom([]time.Duration{0, time.Second, time.Minute, 14 * time.Minute, svcBackoff, 16 * time.Minute,
		svcStaleAfter + time.Second}).Draw(t, "advance")
	h.w.clock.Advance(d)
}

func (h *svcHarness) outage(t *rapid.T) {
	h.m.down, h.m.saveFails = rapid.IntRange(0, 2).Draw(t, "sourcesDown") == 0, rapid.IntRange(0, 2).Draw(t, "storeDown") == 0
	h.w.fetch.ecoErr, h.w.store.saveErr = nil, nil
	if h.m.down {
		h.w.fetch.ecoErr = errSvcDown
	}
	if h.m.saveFails {
		h.w.store.saveErr = errSvcSave
	}
}

// check is the invariant: the listed snapshots are exactly the model's, newest request first, each in the
// state the model expects; at most one import is pending or importing; the newest pushed bundle of every
// application is the model's.
func (h *svcHarness) check(t *rapid.T) {
	all, err := h.w.svc.ListSnapshots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := h.m.ordered()
	if len(all) != len(want) {
		t.Fatalf("%d snapshots listed, the model holds %d", len(all), len(want))
	}
	active := 0
	for i, s := range want {
		if got := svcViewOf(all[i], s.cause); !reflect.DeepEqual(got, s.view()) {
			t.Fatalf("snapshot #%d: got %+v, want %+v", i, got, s.view())
		}
		if s.status == "pending" || s.status == "importing" {
			active++
		}
	}
	if active > 1 {
		t.Fatalf("%d imports in flight", active)
	}
	h.checkBundles(t)
}

func (h *svcHarness) state() string {
	if s := h.m.oldest("pending", "importing"); s != nil {
		return s.status
	}
	return "idle"
}

func runServiceModel(t *testing.T, cov *modelCoverage) {
	rapid.Check(t, func(rt *rapid.T) {
		w := newWorld()
		req, err := usecases.NewSnapshotRequester(w.store, w.clock, &ids{n: 10000})
		if err != nil {
			rt.Fatal(err)
		}
		h := &svcHarness{w: w, req: req, cov: cov, m: svcModel{snaps: map[string]*svcSnap{}, seen: map[string]bool{}, sha: map[string]string{}}}
		cov.repeat(rt, map[string]func(*rapid.T){"request": h.request, "schedule": h.schedule, "run": h.run, "cycle": h.cycle, "crash": h.crash,
			"failStale": h.failStale, "advance": h.advance, "outage": h.outage, "push": h.push}, h.check, h.state)
	})
}

// TestImportServiceModelProp: random requests (REST and MCP, with and without idempotency keys), scheduled
// imports, worker runs and crashes, stale sweeps, outages, clock moves and bundle pushes over the in-memory
// adapters agree with svcModel: a used key replays the same snapshot and queues nothing, a request while an
// import is in flight joins it, the schedule honours its interval and the failure back-off, every claimed import
// ends completed or failed with the outage as its cause, retention prunes what ADR 0003 says, and a pushed
// bundle's key replays the same receipt and stores nothing new.
func TestImportServiceModelProp(t *testing.T) { runServiceModel(t, nil) }

// TestImportServiceModelPropCoverage: the generator reaches every outcome of every command and every queue
// state; it pools three rapid.Check runs (at rapid's default 100 checks, which gremlins uses) into one count.
func TestImportServiceModelPropCoverage(t *testing.T) {
	cov := newModelCoverage()
	for range 3 {
		runServiceModel(t, cov)
	}
	cov.require(t, []string{"idle", "pending", "importing"}, []string{
		"rest:new", "rest:replay", "rest:join", "mcp:new", "mcp:replay", "mcp:join",
		"schedule:off", "schedule:active", "schedule:fresh", "schedule:backoff", "schedule:new",
		"run:empty", "run:completed", "run:pruned", "run:down", "run:savefail",
		"crash:empty", "crash:claimed", "stale:none", "stale:failed",
		"push:new", "push:replay", "push:reused", "push:exists", "push:same",
	})
}
