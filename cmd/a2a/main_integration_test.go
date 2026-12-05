//go:build integration

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"

	inbounda2a "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/a2a"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	pgtest.Shutdown()
	os.Exit(code)
}

// TestTheAgentAnswersEverySkillFromImportedPostgresState serves cmd/a2a's REAL composition (buildReads over
// a READ ONLY pool, the inbound adapter, newRouter: run() line for line, on a listener bound first) over a
// testcontainers PostgreSQL that already holds one import written through the real write use cases.
//
// Doc sources: docs/adr/0010-agent-registry.md (AC-A1: the card, its L1 skills, the {skill, data | problem}
// envelope, in-band problems with REST classification, camelCase strict arguments, the read-only charter)
// and cmd/a2a/router.go (/healthz, the card at /.well-known/agent-card.json, handler at / and /a2a).
func TestTheAgentAnswersEverySkillFromImportedPostgresState(t *testing.T) {
	url := pgtest.URL(t)
	seedImport(t, url)
	// The seed is non-empty, so "unchanged" below is not vacuous. This repo has no outbox (AGENTS.md rule 6:
	// no events published), so the read-only charter is checked as a fingerprint of every table instead.
	if n := count(t, url, `SELECT count(*) FROM snapshots WHERE status = 'completed'`); n != 1 {
		t.Fatalf("completed snapshots after the seed = %d, want 1", n)
	}
	if n := count(t, url, `SELECT count(*) FROM resources`); n == 0 {
		t.Fatal("the seed stored no resources")
	}
	before := fingerprints(t, url)

	ctx := context.Background()
	cfg := config{Version: "0.1.0-it", DatabaseURL: url + "&application_name=iac-a2a-it", MigrationsURL: url}
	reads, closeReads, err := buildReads(ctx, cfg)
	if err != nil {
		t.Fatalf("buildReads: %v", err)
	}
	t.Cleanup(closeReads)
	// Bind the listener before building the card, so the card advertises the address it is really served on.
	srv := httptest.NewUnstartedServer(nil)
	cfg.AgentURL = "http://" + srv.Listener.Addr().String() + "/"
	card := inbounda2a.Card(inbounda2a.Config{AgentURL: cfg.AgentURL, Version: cfg.Version})
	srv.Config.Handler = newRouter(inbounda2a.Handler(inbounda2a.NewExecutor(inbounda2a.Deps{Reads: reads})), card)
	srv.Start()
	t.Cleanup(srv.Close)

	servedCard, client := discover(t, srv.URL, srv.URL+"/")
	assertTheCard(t, servedCard, cfg)
	assertFindCapability(t, client)
	assertAssessChangeImpact(t, client)
	assertExplorerSkills(t, client)
	assertRejectionsAreAnswersInBand(t, client)
	assertBothMountsAnswerWithoutCredentials(t, srv.URL)

	if n := count(t, url, `SELECT count(*) FROM pg_stat_activity WHERE application_name = 'iac-a2a-it'`); n == 0 {
		t.Fatal("no connection carries DATABASE_URL's application_name: the read pool is not on DATABASE_URL")
	}
	assertNothingChanged(t, before, fingerprints(t, url))
}

func assertTheCard(t *testing.T, card *a2a.AgentCard, cfg config) {
	t.Helper()
	if card.Name != "iqvo-assets-control" || card.Version != cfg.Version {
		t.Fatalf("card name/version = %q %q, want iqvo-assets-control / SERVICE_VERSION", card.Name, card.Version)
	}
	if card.SecuritySchemes != nil || card.Capabilities.Streaming {
		t.Fatalf("card declares security %v / streaming %v: no auth fleet-wide, message-only agent", card.SecuritySchemes, card.Capabilities.Streaming)
	}
	ids := []string{}
	for _, s := range card.Skills {
		ids = append(ids, s.ID)
		if !reflect.DeepEqual(s.Tags[len(s.Tags)-2:], []string{"read", "authority:L1"}) {
			t.Errorf("skill %s tags = %v, want a read skill at authority:L1 (ADR 0010, 0015: every skill L1)", s.ID, s.Tags)
		}
	}
	want := []string{"find_capability", "assess_change_impact", "explain_element", "trace_connection", "plan_integration", "search_catalog"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("card skills = %v, want exactly %v (ADR 0010 AC-A1, ADR 0015)", ids, want)
	}
}

// assertExplorerSkills: the four explorer skills of ADR 0015 answer from the imported Postgres state, each
// with its read model as data and its summary as the text part.
func assertExplorerSkills(t *testing.T, client *a2aclient.Client) {
	t.Helper()
	env, text := ask(t, client, "explain_element", map[string]any{"target": "system:product-master"})
	if b := env.Data.Briefing; env.Problem != nil || b == nil || b.Subject.ID != "product-master" || b.Summary == "" || text != b.Summary ||
		len(b.Downstream) == 0 {
		t.Fatalf("explain_element = %+v %q", env, text)
	}
	env, text = ask(t, client, "trace_connection", map[string]any{"from": "system:pick-face-replenishment", "to": "system:product-master"})
	if p := env.Data.Paths; env.Problem != nil || p == nil || !p.Connected || len(p.Paths) == 0 || p.Paths[0].Length != 2 || text != p.Summary {
		t.Fatalf("trace_connection = %+v %q", env, text)
	}
	env, text = ask(t, client, "plan_integration", map[string]any{"provider": "product-master", "consumer": "slotting-optimization"})
	if o := env.Data.Integration; env.Problem != nil || o == nil || o.Existing == nil || len(o.Recommendations) == 0 || text != o.Summary {
		t.Fatalf("plan_integration = %+v %q", env, text)
	}
	env, _ = ask(t, client, "search_catalog", map[string]any{"q": "product", "type": "system", "limit": 3})
	if s := env.Data.Search; env.Problem != nil || s == nil || s.Total == 0 || len(s.Hits) == 0 || len(s.Hits) > 3 {
		t.Fatalf("search_catalog = %+v", env)
	}
}

func assertFindCapability(t *testing.T, client *a2aclient.Client) {
	t.Helper()
	// The card's own example question: who can publish a capacity plan, at what authority, behind which address.
	env, text := ask(t, client, "find_capability", map[string]any{"q": "which agent can publish a capacity plan"})
	c := env.Data.Capability
	if env.Problem != nil || env.Skill != "find_capability" || c == nil || c.Total == 0 || len(c.Matches) == 0 || c.Snapshot == "" {
		t.Fatalf("find_capability envelope = %+v", env)
	}
	top := c.Matches[0]
	got := map[string]string{"id": top.ID, "authority": top.Authority, "system": top.System, "kind": top.Kind, "release": top.Release, "endpoint": top.Endpoint}
	want := map[string]string{"id": "warehouse-planning:mcp-tool:publish_capacity_plan", "authority": "L3", "system": "warehouse-planning",
		"kind": "mcp-tool", "release": "2.0.5", "endpoint": "http://localhost:8010/api/mcp/warehouse-planning"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("best match = %v, want %v (id <system>:<kind>:<name>, declared authority, declared endpoint)", got, want)
	}
	if !strings.Contains(text, "warehouse-planning:mcp-tool:publish_capacity_plan (L3)") {
		t.Fatalf("summary = %q, want the best match and its authority", text)
	}
	assertFindCapabilityFilters(t, client)
}

// assertFindCapabilityFilters: kind, maxAuthority and limit are optional; total counts every match; no match
// is an empty answer (ADR 0010 AC-M1 and the card's skill description).
func assertFindCapabilityFilters(t *testing.T, client *a2aclient.Client) {
	t.Helper()
	env, _ := ask(t, client, "find_capability", map[string]any{"q": "capacity plan", "kind": "a2a-skill"})
	if env.Problem != nil || len(env.Data.Capability.Matches) != 2 {
		t.Fatalf("kind a2a-skill = %+v", env)
	}
	env, _ = ask(t, client, "find_capability", map[string]any{"q": "capacity plan", "maxAuthority": "L1"})
	if env.Problem != nil || len(env.Data.Capability.Matches) == 0 {
		t.Fatalf("maxAuthority L1 = %+v", env)
	}
	for _, m := range env.Data.Capability.Matches {
		if m.Authority != "L1" {
			t.Fatalf("maxAuthority L1 leaked %s at %s", m.ID, m.Authority)
		}
	}
	env, _ = ask(t, client, "find_capability", map[string]any{"q": "capacity plan", "limit": 3})
	if c := env.Data.Capability; len(c.Matches) != 3 || c.Total <= 3 {
		t.Fatalf("limit 3 = %d matches of total %d: total counts every match", len(c.Matches), c.Total)
	}
	env, text := ask(t, client, "find_capability", map[string]any{"q": "teleport pallets"})
	if c := env.Data.Capability; env.Problem != nil || c == nil || c.Total != 0 || c.Matches == nil || !strings.Contains(text, "no agent surface matches") {
		t.Fatalf("no match must be an empty answer, not a problem: %+v %q", env, text)
	}
}

func assertAssessChangeImpact(t *testing.T, client *a2aclient.Client) {
	t.Helper()
	// The card's own example: target system:product-master, depth 3.
	env, text := ask(t, client, "assess_change_impact", map[string]any{"target": "system:product-master", "depth": 3})
	im := env.Data.Impact
	if env.Problem != nil || env.Skill != "assess_change_impact" || im == nil || im.Target != "system:product-master" || im.Depth != 3 || im.Snapshot == "" {
		t.Fatalf("assess_change_impact envelope = %+v", env)
	}
	got := map[string]int{}
	for _, a := range im.Affected {
		got[a.ID] = a.Distance
		if a.Type != "system" || len(a.Technologies) == 0 || len(a.Path) == 0 {
			t.Fatalf("affected %+v lacks its type, technologies or path (distance, path and proof)", a)
		}
	}
	if !reflect.DeepEqual(got, map[string]int{"slotting-optimization": 1, "pick-face-replenishment": 2}) {
		t.Fatalf("affected = %v, want slotting-optimization at 1 and pick-face-replenishment at 2", got)
	}
	if !strings.Contains(text, "system:product-master: 2 system(s) depend on it, 1 directly") {
		t.Fatalf("summary = %q", text)
	}
	env, _ = ask(t, client, "assess_change_impact", map[string]any{"target": "system:product-master", "depth": 1})
	if a := env.Data.Impact.Affected; len(a) != 1 || a[0].ID != "slotting-optimization" {
		t.Fatalf("depth 1 = %+v, want only the direct dependent", a)
	}
}

// assertRejectionsAreAnswersInBand: ADR 0010 AC-A1, a rejection is a problem answered in the envelope with
// the REST classification; arguments are camelCase and strict; the MCP write is not a skill.
func assertRejectionsAreAnswersInBand(t *testing.T, client *a2aclient.Client) {
	t.Helper()
	for _, tc := range []struct {
		name   string
		skill  string
		args   map[string]any
		status int
		slug   string
	}{
		{"find: no question", "find_capability", map[string]any{}, 400, "invalid-argument"},
		{"find: bad kind", "find_capability", map[string]any{"q": "plan", "kind": "tool"}, 400, "invalid-parameter"},
		{"find: bad limit", "find_capability", map[string]any{"q": "plan", "limit": 101}, 400, "invalid-parameter"},
		{"find: unknown snapshot", "find_capability", map[string]any{"q": "plan", "snapshot": "nope"}, 404, "snapshot-not-found"},
		{"find: snake_case refused", "find_capability", map[string]any{"q": "plan", "max_authority": "L1"}, 400, "invalid-argument"},
		{"impact: no target", "assess_change_impact", map[string]any{}, 400, "invalid-argument"},
		{"impact: malformed target", "assess_change_impact", map[string]any{"target": "product-master"}, 400, "invalid-parameter"},
		{"impact: unknown target", "assess_change_impact", map[string]any{"target": "system:no-such-system"}, 404, "system-not-found"},
		{"impact: depth too deep", "assess_change_impact", map[string]any{"target": "system:product-master", "depth": 9}, 400, "invalid-parameter"},
		{"the MCP write is not a skill", "request_snapshot_refresh", map[string]any{"idempotency_key": "k"}, 400, "unknown-skill"},
		{"unknown skill", "launch_rocket", map[string]any{}, 400, "unknown-skill"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _ := ask(t, client, tc.skill, tc.args)
			wantProblem(t, env, tc.status, tc.slug)
		})
	}
}

// assertBothMountsAnswerWithoutCredentials: the handler answers at / and /a2a (router.go), with no auth of
// any kind (fleet decision 2026-09-11): a bogus Authorization header changes nothing.
func assertBothMountsAnswerWithoutCredentials(t *testing.T, base string) {
	t.Helper()
	for _, path := range []string{"/", "/a2a"} {
		_, client := discover(t, base, base+path)
		env, _ := ask(t, client, "find_capability", map[string]any{"q": "capacity plan"})
		if env.Problem != nil || env.Data.Capability == nil || env.Data.Capability.Total == 0 {
			t.Fatalf("POST %s = %+v", path, env)
		}
	}
	if status, _, _ := get(t, base+"/.well-known/agent-card.json", map[string]string{"Authorization": "Bearer nonsense"}); status != http.StatusOK {
		t.Fatalf("card with a bogus Authorization header = %d, want 200", status)
	}
	if status, _, body := get(t, base+"/healthz", nil); status != http.StatusOK || body != `{"status":"ok"}` {
		t.Fatalf("GET /healthz = %d %q", status, body)
	}
}

// TestRunBootsFromItsDocumentedEnvironment boots the real run() from the environment the header of main.go
// documents (A2A_ADDR, A2A_AGENT_URL, SERVICE_VERSION, DATABASE_URL, MIGRATIONS_DATABASE_URL) on an
// EMPTY database (the schema dropped: "this binary may boot before cmd/api", so its boot migrations must
// create it): the card advertises A2A_AGENT_URL and SERVICE_VERSION, a registry with no completed snapshot
// answers snapshot-not-found in band, and cancelling the context drains the server and returns nil.
func TestRunBootsFromItsDocumentedEnvironment(t *testing.T) {
	url := pgtest.URL(t)
	pool, err := postgres.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	pool.Close()

	addr := freeAddr(t)
	e := map[string]string{"A2A_ADDR": addr, "A2A_AGENT_URL": "http://" + addr + "/a2a", "SERVICE_VERSION": "0.1.0-it",
		"DATABASE_URL": url, "MIGRATIONS_DATABASE_URL": url}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, quiet(), env(e)) }()
	base := "http://" + addr
	waitHealthy(t, base)

	card, client := discover(t, base, "")
	if card.Version != "0.1.0-it" || len(card.SupportedInterfaces) != 1 || card.SupportedInterfaces[0].URL != e["A2A_AGENT_URL"] {
		t.Fatalf("card = version %q interfaces %+v, want SERVICE_VERSION and A2A_AGENT_URL", card.Version, card.SupportedInterfaces)
	}
	if n := count(t, url, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = 'snapshots'`); n != 1 {
		t.Fatal("the boot migrations did not create the schema")
	}
	env, _ := ask(t, client, "find_capability", map[string]any{"q": "capacity plan"})
	wantProblem(t, env, 404, "snapshot-not-found")

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown = %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("no graceful shutdown")
	}
}

// TestMigrationsRunOnTheirOwnURL: a dead MIGRATIONS_DATABASE_URL fails the boot with the migrations error
// even though DATABASE_URL is healthy (main.go: "direct DSN for the boot migrations").
func TestMigrationsRunOnTheirOwnURL(t *testing.T) {
	e := map[string]string{"A2A_ADDR": freeAddr(t), "A2A_AGENT_URL": testAgentURL, "SERVICE_VERSION": "0.1.0",
		"DATABASE_URL": pgtest.URL(t), "MIGRATIONS_DATABASE_URL": deadDB}
	if err := run(context.Background(), quiet(), env(e)); err == nil || !strings.Contains(err.Error(), "migrations") {
		t.Fatalf("boot with a dead migrations URL = %v, want the migrations error", err)
	}
}
