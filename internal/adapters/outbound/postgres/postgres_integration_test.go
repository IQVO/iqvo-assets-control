//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

var (
	ctx = context.Background()
	t0  = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Second)
	return c.now
}

type ids struct {
	mu sync.Mutex
	n  int
}

func (i *ids) NewID() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.n++
	return fmt.Sprintf("20261128T120000Z-%08x", i.n)
}

func service(t *testing.T, repo interface {
	ports.SnapshotRepository
	ports.ModelReader
}, bundles ports.BundleStore, fake *fakegithub.Server,
) *usecases.Service {
	t.Helper()
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	journeys, err := appconfig.ParseJourneys(os.DirFS(fakegithub.JourneysDir()))
	if err != nil {
		t.Fatal(err)
	}
	reg = reg.WithJourneys(journeys)
	gh := github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL()})
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: repo, Models: repo,
		Fetcher: gh, Decisions: gh, Registry: reg, Bundles: bundles,
		Decoder: github.Decoder{}, Clock: &clock{now: t0}, IDs: &ids{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func importOnce(t *testing.T, svc *usecases.Service) string {
	t.Helper()
	v, _, err := svc.RequestImport(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if ran, err := svc.RunNextImport(ctx); err != nil || !ran {
		t.Fatalf("run = %v %v", ran, err)
	}
	return v.ID
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestImportRoundTripsThroughPostgres imports the fixture fleet (real ecosystem catalog and spec
// copies, a real System Assets bundle, real pinned.json files) once into PostgreSQL and once into
// the memory double: the fleet model PostgreSQL loads back equals the one the import built.
func TestImportRoundTripsThroughPostgres(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	pool := pgtest.Pool(t)
	repo := postgres.NewSnapshots(pool)
	pg := service(t, repo, postgres.NewBundles(pool), fake)
	mem := memory.NewStore()
	ref := service(t, mem, &memory.Bundles{}, fake)

	id := importOnce(t, pg)
	if importOnce(t, ref) != id {
		t.Fatal("both services mint the same ids")
	}
	got, err := repo.Load(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := mem.Load(ctx, id)
	sizes := []int{len(got.Systems), len(got.Services), len(got.Messages), len(got.Channels), len(got.Flows), len(got.Owners),
		len(got.Entities), len(got.Relationships), len(got.Findings)}
	if len(got.Systems) < 40 || slices.Contains(sizes, 0) {
		t.Fatalf("model sizes (systems, services, messages, channels, flows, owners, entities, relationships, findings) = %v", sizes)
	}
	// ADR 0010: the 13 tools and 2 skills of the fixture's warehouse-planning bundle survive the round trip
	if len(got.AgentSurfaces) != 15 || got.AgentSurfaces[0].Authority == "" {
		t.Fatalf("agent surfaces = %d, want the 15 of warehouse-planning, each with an authority", len(got.AgentSurfaces))
	}
	// ADR 0012: the fixture journey survives the round trip, its hand-offs and its flows' back refs too
	if len(got.Journeys) != 1 || got.Journeys[0].Health.Proven != 1 {
		t.Fatalf("journeys = %+v", got.Journeys)
	}
	if g, w := asJSON(t, got), asJSON(t, want); g != w {
		_ = os.WriteFile(filepath.Join(os.TempDir(), "iac-got.json"), []byte(g), 0o600)
		_ = os.WriteFile(filepath.Join(os.TempDir(), "iac-want.json"), []byte(w), 0o600)
		t.Fatalf("the model loaded from PostgreSQL differs from the one built (%d vs %d bytes)", len(g), len(w))
	}
	s, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	m, _ := mem.Get(ctx, id)
	if !reflect.DeepEqual(s.State(), m.State()) {
		t.Fatalf("snapshot state = %+v\nwant %+v", s.State(), m.State())
	}
	// the REST views read the same answers from both stores
	for _, read := range []func(*usecases.Service) (any, error){
		func(svc *usecases.Service) (any, error) {
			return svc.ListSystems(ctx, "", usecases.SystemFilter{})
		},
		func(svc *usecases.Service) (any, error) { return svc.GetSystem(ctx, "", "warehouse-planning") },
		func(svc *usecases.Service) (any, error) {
			return svc.ListMessages(ctx, "", usecases.MessageFilter{})
		},
		func(svc *usecases.Service) (any, error) {
			return svc.Graph(ctx, "", usecases.GraphParams{Lens: "message-flow"})
		},
		func(svc *usecases.Service) (any, error) {
			return svc.Resources(ctx, "", "system", "product-master")
		},
	} {
		a, errA := read(pg)
		b, errB := read(ref)
		if errA != nil || errB != nil || asJSON(t, a) != asJSON(t, b) {
			t.Fatalf("views differ: %v %v", errA, errB)
		}
	}
}

func TestQueueClaimsEachImportOnce(t *testing.T) {
	pool := pgtest.Pool(t)
	repo := postgres.NewSnapshots(pool)
	enqueueTwo(t, repo)
	found, err := repo.FindByIdempotencyKey(ctx, "k1")
	if err != nil || found.ID() != "s1" {
		t.Fatalf("by key = %v %v", found, err)
	}
	if got, err := repo.FindByIdempotencyKey(ctx, "nope"); got != nil || err != nil {
		t.Fatalf("unknown key = %v %v", got, err)
	}
	if a, err := repo.Active(ctx); err != nil || a.ID() != "s0" {
		t.Fatalf("active = %v %v", a, err)
	}
	claimConcurrently(t, repo)
	if got, err := repo.ClaimNext(ctx, func(*snapshot.Snapshot) error { return nil }); got != nil || err != nil {
		t.Fatalf("empty queue = %v %v", got, err)
	}
	failStale(t, repo)
	unknown, errU := repo.Get(ctx, "nope")
	none, errN := repo.LatestCompleted(ctx)
	if unknown != nil || errU != nil || none != nil || errN != nil {
		t.Fatalf("unknown = %v %v, nothing completed = %v %v", unknown, errU, none, errN)
	}
}

// enqueueTwo queues s0 (key k0) and s1 (key k1); a third request reusing k0 is refused.
func enqueueTwo(t *testing.T, repo *postgres.Snapshots) {
	t.Helper()
	for i := range 2 {
		s, _ := snapshot.Request(fmt.Sprintf("s%d", i), t0.Add(time.Duration(i)*time.Minute), fmt.Sprintf("k%d", i))
		if err := repo.Enqueue(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	dup, _ := snapshot.Request("s9", t0, "k0")
	if err := repo.Enqueue(ctx, dup); err == nil {
		t.Fatal("an idempotency key is unique")
	}
}

// claimConcurrently has two workers claim at once: each gets a different import.
func claimConcurrently(t *testing.T, repo *postgres.Snapshots) {
	t.Helper()
	claimed := make(chan string, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := repo.ClaimNext(ctx, func(s *snapshot.Snapshot) error {
				time.Sleep(200 * time.Millisecond) // hold the row lock
				return s.Start(t0.Add(time.Hour))
			})
			if err != nil {
				claimed <- "error: " + err.Error()
				return
			}
			claimed <- s.ID()
		}()
	}
	wg.Wait()
	close(claimed)
	got := map[string]bool{}
	for id := range claimed {
		got[id] = true
	}
	if !reflect.DeepEqual(got, map[string]bool{"s0": true, "s1": true}) {
		t.Fatalf("claimed = %v", got)
	}
}

// failStale fails the oldest of the two abandoned imports.
func failStale(t *testing.T, repo *postgres.Snapshots) {
	t.Helper()
	stale, err := repo.StaleImporting(ctx, t0.Add(2*time.Hour))
	if err != nil || len(stale) != 2 {
		t.Fatalf("stale = %v %v", stale, err)
	}
	s := stale[0]
	if err := s.Fail(t0.Add(2*time.Hour), "abandoned"); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveFailed(ctx, s); err != nil {
		t.Fatal(err)
	}
	back, _ := repo.Get(ctx, s.ID())
	if back.Status() != snapshot.Failed || back.FailureReason() != "abandoned" {
		t.Fatalf("failed = %+v", back.State())
	}
}

func complete(t *testing.T, repo *postgres.Snapshots, id string, at time.Time) {
	t.Helper()
	s, _ := snapshot.Request(id, at, "")
	if err := repo.Enqueue(ctx, s); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ClaimNext(ctx, func(s *snapshot.Snapshot) error { return s.Start(at) }); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(at); err != nil {
		t.Fatal(err)
	}
	m := &fleet.Model{Domains: []fleet.Domain{{ID: "wms", Name: "WMS", Subdomains: []fleet.Ref{}, Owners: []fleet.Ref{}}},
		Systems: []fleet.System{{ID: "a", Name: "A", Scope: fleet.ScopeInternal, Domain: fleet.Ref{Type: fleet.TypeDomain, ID: "wms", Name: "WMS"}}},
		// written the way a snapshot from before journeys was (ADR 0012): no journey, a flow without the field
		Flows: []fleet.Flow{{ID: "f", Name: "F", Source: "derived"}},
		Relationships: []fleet.Relationship{{ID: "rsh-1", Type: fleet.RelContains, From: fleet.Ref{Type: fleet.TypeDomain, ID: "wms"},
			To: fleet.Ref{Type: fleet.TypeSystem, ID: "a"}, Provenance: []string{fleet.ProvenanceCatalog}}},
		Findings: []fleet.Finding{{ID: "fnd-1", Code: fleet.UnownedResource, Severity: fleet.SeverityInfo,
			Subject: fleet.Ref{Type: fleet.TypeSystem, ID: "a"}, System: &fleet.Ref{Type: fleet.TypeSystem, ID: "a"}}}}
	if err := s.Complete(at.Add(time.Second), []snapshot.Source{{Kind: snapshot.SourceEcosystem, Repository: "IQVO/ecosystem", Ref: "develop",
		Commit: "c"}}, snapshot.Stats{Domains: 1, Systems: 1, Relationships: 1, Findings: 1}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveCompleted(ctx, s, m); err != nil {
		t.Fatal(err)
	}
}

func checkOrder(t *testing.T, repo *postgres.Snapshots) {
	t.Helper()
	latest, err := repo.LatestCompleted(ctx)
	if err != nil || latest.ID() != "c3" {
		t.Fatalf("latest = %v %v", latest, err)
	}
	prev, err := repo.PreviousCompleted(ctx, "c3")
	if err != nil || prev.ID() != "c2" {
		t.Fatalf("previous = %v %v", prev, err)
	}
	if got, err := repo.PreviousCompleted(ctx, "c0"); got != nil || err != nil {
		t.Fatalf("before the first = %v %v", got, err)
	}
}

func TestRetentionKeepsTheNewestCompleted(t *testing.T) {
	pool := pgtest.Pool(t)
	repo := postgres.NewSnapshots(pool)
	for i := range 4 {
		complete(t, repo, fmt.Sprintf("c%d", i), t0.Add(time.Duration(i)*time.Hour))
	}
	checkOrder(t, repo)
	n, err := repo.Prune(ctx, 2)
	if err != nil || n != 2 {
		t.Fatalf("pruned = %d %v", n, err)
	}
	list, _ := repo.List(ctx)
	if len(list) != 2 || list[0].ID() != "c3" || list[1].ID() != "c2" || len(list[0].Sources()) != 1 {
		t.Fatalf("list = %v", list)
	}
	if got, err := repo.Load(ctx, "c0"); got != nil || err != nil {
		t.Fatalf("a pruned model = %v %v", got, err)
	}
	for _, table := range []string{"resources", "relationships", "findings", "snapshot_sources"} {
		var orphans int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE snapshot_id NOT IN (SELECT id FROM snapshots)`).Scan(&orphans); err != nil || orphans != 0 {
			t.Fatalf("orphan %s rows = %d %v", table, orphans, err)
		}
	}
}

func TestBundlesAreImmutableAndTheHighestVersionWins(t *testing.T) {
	pool := pgtest.Pool(t)
	store := postgres.NewBundles(pool)
	files := map[string]string{"application.yaml": "a: 1", "system-assets.yaml": "assets: []"}
	push := func(app, version, key string, f map[string]string) (bundle.Pushed, bool) {
		b, err := bundle.New(app, version, f, t0, key)
		if err != nil {
			t.Fatal(err)
		}
		stored, existed, err := store.Save(ctx, b)
		if err != nil {
			t.Fatal(err)
		}
		return stored, existed
	}
	first, existed := push("a", "1.0.0", "k1", files)
	if existed {
		t.Fatal("new")
	}
	again, existed := push("a", "1.0.0", "", map[string]string{"application.yaml": "other", "system-assets.yaml": "x"})
	if !existed || again.SHA256 != first.SHA256 {
		t.Fatalf("a stored version is never replaced: %v %+v", existed, again)
	}
	push("a", "1.10.0", "", files)
	push("a", "1.9.0", "", files)
	push("a", "2.0.0-rc.1", "", files)
	push("b", "0.1.0", "", files)
	got, ok, err := store.FindByIdempotencyKey(ctx, "k1")
	if err != nil || !ok || got.Version != "1.0.0" || !reflect.DeepEqual(got.Files, files) {
		t.Fatalf("by key = %+v %v %v", got, ok, err)
	}
	if _, ok, _ := store.FindByIdempotencyKey(ctx, "nope"); ok {
		t.Fatal("unknown key found")
	}
	latest, err := store.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	versions := map[string]string{}
	for _, b := range latest {
		versions[b.Application] = b.Version
	}
	if !reflect.DeepEqual(versions, map[string]string{"a": "2.0.0-rc.1", "b": "0.1.0"}) {
		t.Fatalf("latest = %v", versions)
	}
}

// A snapshot stored before journeys existed (ADR 0012) loads with no journey and every flow's
// journeys empty, never null.
func TestASnapshotWithoutJourneysLoadsEmptyLists(t *testing.T) {
	pool := pgtest.Pool(t)
	repo := postgres.NewSnapshots(pool)
	complete(t, repo, "old", t0)
	m, err := repo.Load(ctx, "old")
	if err != nil {
		t.Fatal(err)
	}
	if m.Journeys == nil || len(m.Journeys) != 0 || len(m.Flows) != 1 || m.Flows[0].Journeys == nil {
		t.Fatalf("journeys = %#v, flows = %+v", m.Journeys, m.Flows)
	}
}
