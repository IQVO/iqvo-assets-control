//go:build integration

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	appcfg "github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

// deadDB is a Postgres DSN nothing listens on: the boot migrations fail at once.
const deadDB = "postgres://iac@127.0.0.1:1/iac?sslmode=disable&connect_timeout=1"

// envelope is a TEST-LOCAL copy of the documented answer contract (ADR 0010, AC-A1): {skill, data | problem}.
type envelope struct {
	Skill string `json:"skill"`
	Data  struct {
		Capability *struct {
			Snapshot string `json:"snapshot"`
			Query    string `json:"query"`
			Total    int    `json:"total"`
			Matches  []struct {
				ID        string `json:"id"`
				Kind      string `json:"kind"`
				Authority string `json:"authority"`
				System    string `json:"system"`
				Release   string `json:"release"`
				Endpoint  string `json:"endpoint"`
			} `json:"matches"`
		} `json:"capability"`
		Impact *struct {
			Snapshot string `json:"snapshot"`
			Target   string `json:"target"`
			Depth    int    `json:"depth"`
			Affected []struct {
				Type         string   `json:"type"`
				ID           string   `json:"id"`
				Distance     int      `json:"distance"`
				Technologies []string `json:"technologies"`
				Path         []string `json:"path"`
			} `json:"affected"`
		} `json:"impact"`
		Briefing *struct {
			Subject    struct{ ID string } `json:"subject"`
			Summary    string              `json:"summary"`
			Downstream []any               `json:"downstream"`
		} `json:"briefing"`
		Paths *struct {
			Connected bool `json:"connected"`
			Paths     []struct {
				Length int `json:"length"`
			} `json:"paths"`
			Summary string `json:"summary"`
		} `json:"paths"`
		Integration *struct {
			Existing        map[string]any `json:"existing"`
			Recommendations []string       `json:"recommendations"`
			Summary         string         `json:"summary"`
		} `json:"integration"`
		Search *struct {
			Total int   `json:"total"`
			Hits  []any `json:"hits"`
		} `json:"search"`
	} `json:"data"`
	Problem *struct {
		Type   string `json:"type"`
		Status int    `json:"status"`
	} `json:"problem"`
}

const problemBase = "https://errors.iqvo-assets-control.iqvo.dev/"

// seedImport imports the fixture fleet into the database through the real write use cases, the way
// cmd/api's worker would (test-only wiring: the A2A binary itself never writes).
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

// count runs a single-int query on a fresh connection.
func count(t *testing.T, url, query string) int {
	t.Helper()
	pool, err := postgres.NewPool(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var n int
	if err := pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// fingerprints is an md5 of every row of every table of the public schema (the migrations bookkeeping
// included), so an UPDATE that keeps a row count is caught too.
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

func assertNothingChanged(t *testing.T, before, after map[string]string) {
	t.Helper()
	for table, sum := range before {
		if after[table] != sum {
			t.Errorf("the read-only A2A agent changed table %s", table)
		}
	}
	if len(after) != len(before) {
		t.Errorf("the read-only A2A agent changed the schema: %d tables, want %d", len(after), len(before))
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// waitHealthy polls /healthz until the binary answers. The probe must NOT go through get(): that helper
// t.Fatal()s on a dial error, so the first poll before run() has bound its listener would fail the test
// instead of retrying (connection refused is the expected answer while the binary is still booting).
func waitHealthy(t *testing.T, base string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/healthz", nil)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("cmd/a2a never became healthy")
}

// discover is what a calling agent does: fetch the card the agent serves at the well-known path and
// build the client from it, rewriting the advertised URL to the test server when asked (rewrite != "").
func discover(t *testing.T, base, rewrite string) (*a2a.AgentCard, *a2aclient.Client) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, base+a2asrv.WellKnownAgentCardPath, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var card a2a.AgentCard
	if err := json.NewDecoder(resp.Body).Decode(&card); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET agent card = %d (%v)", resp.StatusCode, err)
	}
	if rewrite != "" {
		for _, iface := range card.SupportedInterfaces {
			iface.URL = rewrite
		}
	}
	client, err := a2aclient.NewFromCard(context.Background(), &card)
	if err != nil {
		t.Fatal(err)
	}
	return &card, client
}

// ask sends one skill call as a data part and returns the decoded envelope and the one-line text part.
func ask(t *testing.T, client *a2aclient.Client, skill string, args map[string]any) (envelope, string) {
	t.Helper()
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewDataPart(map[string]any{"skill": skill, "arguments": args}))
	resp, err := client.SendMessage(context.Background(), &a2a.SendMessageRequest{Message: msg})
	if err != nil {
		t.Fatalf("%s: %v", skill, err)
	}
	reply, ok := resp.(*a2a.Message)
	if !ok || len(reply.Parts) < 2 {
		t.Fatalf("%s: reply = %T, want a message with a data and a text part", skill, resp)
	}
	data, ok := reply.Parts[0].Content.(a2a.Data)
	if !ok {
		t.Fatalf("%s: first reply part is %T, want data", skill, reply.Parts[0].Content)
	}
	raw, _ := json.Marshal(data.Value)
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("%s: not the skill envelope: %v (%s)", skill, err, raw)
	}
	text, _ := reply.Parts[1].Content.(a2a.Text)
	return env, string(text)
}

func wantProblem(t *testing.T, env envelope, status int, slug string) {
	t.Helper()
	if env.Problem == nil || env.Problem.Status != status || env.Problem.Type != problemBase+slug {
		t.Fatalf("problem = %+v (data %+v), want %d %s", env.Problem, env.Data, status, slug)
	}
}
