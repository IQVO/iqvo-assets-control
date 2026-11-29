//go:build integration

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	appcfg "github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// seedImport imports the fixture fleet into the database through the write use cases, the way
// cmd/api's worker would (test-only wiring: the MCP binary's one write only queues an import).
func seedImport(t *testing.T, url string) {
	t.Helper()
	ctx := context.Background()
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	pool, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reg, err := appconfig.Parse(appcfg.Applications)
	if err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewSnapshots(pool)
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: repo, Models: repo,
		Fetcher: github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL()}), Registry: reg,
		Bundles: &memory.Bundles{}, Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{}, Log: quiet()})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.RequestImport(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if ran, err := svc.RunNextImport(ctx); err != nil || !ran {
		t.Fatalf("import = %v %v", ran, err)
	}
}

// fingerprints is an md5 of every row of every table of the public schema (the migrations
// bookkeeping included), so an UPDATE that keeps a row count is caught too.
func fingerprints(t *testing.T, url string) map[string]string {
	t.Helper()
	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	if len(tables) < 5 {
		t.Fatalf("public tables = %v, want the whole schema", tables)
	}
	out := make(map[string]string, len(tables))
	for _, table := range tables {
		var sum string
		q := `SELECT md5(coalesce(string_agg(r::text, '|' ORDER BY r::text), '')) FROM "` + table + `" r`
		if err := pool.QueryRow(ctx, q).Scan(&sum); err != nil {
			t.Fatal(err)
		}
		out[table] = sum
	}
	return out
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// waitHealthy polls /healthz until the binary answers.
func waitHealthy(t *testing.T, base string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/healthz", nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("cmd/mcp never became healthy")
}

func goldenToolNames(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../internal/adapters/inbound/mcp/testdata/tool_registry.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, tool := range golden.Tools {
		names = append(names, tool.Name)
	}
	return names
}

// TestTheBinaryServesPostgresBackedReadsAndOneWrite boots the real cmd/mcp (run) against a
// testcontainers PostgreSQL holding one import: tools/list is the golden set, the tools read what
// the import stored, a bad argument is isError, /healthz and the card answer, the pool runs on
// DATABASE_URL, the reads change not one row of any table, and request_snapshot_refresh (ADR 0007)
// adds exactly one pending, attributed snapshot row and nothing else.
func TestTheBinaryServesPostgresBackedReadsAndOneWrite(t *testing.T) {
	url := pgtest.URL(t)
	seedImport(t, url)
	before := fingerprints(t, url)
	addr := freeAddr(t)
	env := map[string]string{"MCP_ADDR": addr, "DATABASE_URL": url + "&application_name=iac-mcp-it", "MCP_SERVER_VERSION": "0.1.0-it",
		"MIGRATIONS_DATABASE_URL": url}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), func(k string) string { return env[k] })
	}()
	base := "http://" + addr
	waitHealthy(t, base)

	session, err := sdk.NewClient(&sdk.Implementation{Name: "it", Version: "0"}, nil).
		Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: base + "/mcp"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertTheSurface(t, session)
	assertTheToolsRead(t, session)
	assertThePoolUsesDatabaseURL(t, url)
	assertNothingChanged(t, before, fingerprints(t, url))
	assertTheRefreshQueuesOneSnapshot(t, session, url)
	_ = session.Close()
	assertTheCard(t, base)

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown = %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("no graceful shutdown")
	}
	after := fingerprints(t, url)
	delete(before, "snapshots")
	delete(after, "snapshots")
	assertNothingChanged(t, before, after)
}

func assertNothingChanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for table, sum := range before {
		if after[table] != sum {
			t.Errorf("the MCP server changed table %s", table)
		}
	}
	if len(after) != len(before) {
		t.Errorf("the MCP server changed the schema: %d tables, want %d", len(after), len(before))
	}
}

// assertTheRefreshQueuesOneSnapshot: the one write adds exactly one pending snapshot row, attributed,
// and a replay of its key adds none.
func assertTheRefreshQueuesOneSnapshot(t *testing.T, session *sdk.ClientSession, url string) {
	t.Helper()
	got, res := callTool(t, session, "request_snapshot_refresh", `{"idempotency_key":"it-refresh-1","initiated_by":"agent:it"}`)
	snap, _ := got["snapshot"].(map[string]any)
	if res.IsError || snap["status"] != "pending" || got["replayed"] != false {
		t.Fatalf("request_snapshot_refresh = %v %v", got, res.Content)
	}
	if _, res = callTool(t, session, "request_snapshot_refresh", `{"idempotency_key":"it-refresh-1"}`); res.IsError {
		t.Fatalf("replay = %v", res.Content)
	}
	pool, err := postgres.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var rows int
	var by, via string
	q := `SELECT count(*) OVER (), coalesce(initiated_by, ''), coalesce(initiated_via, '') FROM snapshots WHERE status = 'pending'`
	if err := pool.QueryRow(context.Background(), q).Scan(&rows, &by, &via); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || by != "agent:it" || via != "mcp" {
		t.Fatalf("pending snapshots = %d by %q via %q, want one by agent:it via mcp", rows, by, via)
	}
}

func assertTheSurface(t *testing.T, session *sdk.ClientSession) {
	t.Helper()
	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	sort.Strings(names)
	if want := goldenToolNames(t); strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("tools/list = %v, want the golden %v", names, want)
	}
	if v := session.InitializeResult().ServerInfo.Version; v != "0.1.0-it" {
		t.Fatalf("serverInfo.version = %q, want MCP_SERVER_VERSION", v)
	}
}

func callTool(t *testing.T, session *sdk.ClientSession, name, args string) (map[string]any, *sdk.CallToolResult) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var out map[string]any
	raw, _ := json.Marshal(res.StructuredContent)
	_ = json.Unmarshal(raw, &out)
	return out, res
}

func assertTheToolsRead(t *testing.T, session *sdk.ClientSession) {
	t.Helper()
	got, res := callTool(t, session, "get_system", `{"id":"warehouse-planning"}`)
	if res.IsError || got["id"] != "warehouse-planning" {
		t.Fatalf("get_system = %v", res.Content)
	}
	if std, _ := got["standard"].(map[string]any); std["level"] != "bundle" || std["bundleVersion"] != "2.0.5" {
		t.Fatalf("warehouse-planning standard = %v", got["standard"])
	}
	got, res = callTool(t, session, "find_consumers", `{"message_id":"com.warehouse.wms.product-master.product.ProductClassified"}`)
	if consumers, _ := got["consumers"].([]any); res.IsError || len(consumers) == 0 {
		t.Fatalf("find_consumers = %v %v", got, res.Content)
	}
	got, res = callTool(t, session, "get_impact", `{"target":"system:product-master","depth":2}`)
	if affected, _ := got["affected"].([]any); res.IsError || len(affected) != 2 {
		t.Fatalf("get_impact = %v %v", got, res.Content)
	}
	if _, res = callTool(t, session, "get_system", `{"id":""}`); !res.IsError {
		t.Fatal("a blank id must be an isError result")
	}
	if _, res = callTool(t, session, "get_system", `{"id":"nope"}`); !res.IsError {
		t.Fatal("an unknown system must be an isError result")
	}
}

// assertThePoolUsesDatabaseURL: the read pool's connections carry DATABASE_URL's application_name
// (the migrations ran on MIGRATIONS_DATABASE_URL, which has none).
func assertThePoolUsesDatabaseURL(t *testing.T, url string) {
	t.Helper()
	pool, err := postgres.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE application_name = 'iac-mcp-it'`).Scan(&n); err != nil || n == 0 {
		t.Fatalf("connections of the read pool = %d (%v), want the DATABASE_URL pool", n, err)
	}
}

func assertTheCard(t *testing.T, base string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/.well-known/mcp-server-card", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var card map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil || card["version"] != "0.1.0-it" {
		t.Fatalf("card = %v (%v)", card, err)
	}
}

// TestMigrationsRunOnTheirOwnURL: a bogus MIGRATIONS_DATABASE_URL fails the boot with the migrations
// error even though DATABASE_URL is healthy (a swap of the two would boot).
func TestMigrationsRunOnTheirOwnURL(t *testing.T) {
	env := map[string]string{"MCP_ADDR": freeAddr(t), "DATABASE_URL": pgtest.URL(t), "MCP_SERVER_VERSION": "0.1.0",
		"MIGRATIONS_DATABASE_URL": deadDB}
	err := run(context.Background(), quiet(), func(k string) string { return env[k] })
	if err == nil || !strings.Contains(err.Error(), "migrations") {
		t.Fatalf("boot with a dead migrations URL = %v, want the migrations error", err)
	}
}
