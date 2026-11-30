package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// newTestServer serves the real MCP server behind the real router; listing tools needs no reads.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(newRouter(inboundmcp.Handler(inboundmcp.NewServer(inboundmcp.Deps{Version: "1.2.3"})), "1.2.3"))
	t.Cleanup(srv.Close)
	return srv
}

// get answers the status, the Content-Type and the body of a GET.
func get(t *testing.T, url string) (status int, contentType, body string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(raw)
}

func TestHealthzIsOpen(t *testing.T) {
	status, contentType, body := get(t, newTestServer(t).URL+"/healthz")
	if status != http.StatusOK || body != `{"status":"ok"}` || contentType != "application/json" {
		t.Fatalf("GET /healthz = %d %q %q", status, contentType, body)
	}
}

func TestTheServerCardCarriesTheServerVersion(t *testing.T) {
	status, contentType, body := get(t, newTestServer(t).URL+"/.well-known/mcp-server-card")
	var card map[string]any
	if status != http.StatusOK || contentType != "application/json" || json.Unmarshal([]byte(body), &card) != nil ||
		card["name"] != "com.iqvo.platform/iqvo-assets-control" || card["version"] != "1.2.3" {
		t.Fatalf("GET card = %d %q %s", status, contentType, body)
	}
}

// Both mount points speak Streamable HTTP without credentials, and every tool but the one refresh
// (ADR 0007) is read-only.
func TestRootAndMCPPathsServeTheTools(t *testing.T) {
	srv := newTestServer(t)
	for _, path := range []string{"/", "/mcp"} {
		session, err := sdk.NewClient(&sdk.Implementation{Name: "t", Version: "0"}, nil).
			Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: srv.URL + path}, nil)
		if err != nil {
			t.Fatalf("connect %s: %v", path, err)
		}
		if v := session.InitializeResult().ServerInfo.Version; v != "1.2.3" {
			t.Errorf("%s: serverInfo.version = %q, want MCP_SERVER_VERSION", path, v)
		}
		tools, err := session.ListTools(context.Background(), nil)
		if err != nil || len(tools.Tools) != 24 {
			t.Fatalf("%s: tools = %d (%v), want 24", path, len(tools.Tools), err)
		}
		for _, tool := range tools.Tools {
			if tool.Name != "request_snapshot_refresh" && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
				t.Errorf("%s: tool %s is not read-only", path, tool.Name)
			}
		}
		_ = session.Close()
	}
}

// No key is read: a request with or without an Authorization header behaves the same.
func TestNoAuthIsRequired(t *testing.T) {
	srv := newTestServer(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
	for _, auth := range []string{"", "Bearer nonsense"} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+"/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("initialize with Authorization=%q = %d", auth, resp.StatusCode)
		}
	}
}

func TestAMissingVersionOrDatabaseURLIsAnErrorNamingIt(t *testing.T) {
	_, err := loadConfig(env(map[string]string{}))
	for _, v := range []string{"MCP_SERVER_VERSION", "DATABASE_URL"} {
		if err == nil || !strings.Contains(err.Error(), v) {
			t.Errorf("the boot error does not name %s: %v", v, err)
		}
	}
	for missing, set := range map[string]map[string]string{
		"MCP_SERVER_VERSION": {"DATABASE_URL": "postgres://db", "MCP_SERVER_VERSION": "  "},
		"DATABASE_URL":       {"MCP_SERVER_VERSION": "0.1.0"},
	} {
		_, err := loadConfig(env(set))
		if err == nil || !strings.Contains(err.Error(), missing) || strings.Count(err.Error(), "is required") != 1 {
			t.Errorf("missing only %s: %v", missing, err)
		}
	}
}

func TestConfigDefaultsAndOverrides(t *testing.T) {
	c, err := loadConfig(env(map[string]string{"DATABASE_URL": "postgres://db", "MCP_SERVER_VERSION": " 0.1.0 "}))
	if err != nil || c != (config{Addr: ":8090", Version: "0.1.0", DatabaseURL: "postgres://db", MigrationsURL: "postgres://db"}) {
		t.Fatalf("defaults = %+v (%v)", c, err)
	}
	c, err = loadConfig(env(map[string]string{"DATABASE_URL": "postgres://pooled", "MCP_SERVER_VERSION": "2.0.0", "MCP_ADDR": ":9",
		"MIGRATIONS_DATABASE_URL": "postgres://direct"}))
	if err != nil || c != (config{Addr: ":9", Version: "2.0.0", DatabaseURL: "postgres://pooled", MigrationsURL: "postgres://direct"}) {
		t.Fatalf("overrides = %+v (%v)", c, err)
	}
}

// A boot error is ONE JSON line naming every missing variable, and exit code 1.
func TestABootErrorIsOneJSONLineAndExitCodeOne(t *testing.T) {
	var buf bytes.Buffer
	if code := boot(context.Background(), &buf, env(map[string]string{})); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var rec map[string]any
	if len(lines) != 1 || json.Unmarshal([]byte(lines[0]), &rec) != nil {
		t.Fatalf("boot output = %q, want one JSON line", buf.String())
	}
	msg, _ := rec["error"].(string)
	if rec["level"] != "ERROR" || !strings.Contains(msg, "MCP_SERVER_VERSION") || !strings.Contains(msg, "DATABASE_URL") {
		t.Fatalf("boot error record = %v", rec)
	}
}

// deadDB is a Postgres DSN nothing listens on: the boot migrations fail at once.
const deadDB = "postgres://iac@127.0.0.1:1/iac?sslmode=disable&connect_timeout=1"

func bootEnv(addr string) func(string) string {
	return env(map[string]string{"MCP_ADDR": addr, "DATABASE_URL": deadDB, "MCP_SERVER_VERSION": "0.1.0"})
}

// The listener is bound BEFORE buildReads, so a busy address is the boot error (named, at once)
// rather than surfacing only after the migrations and the pool were set up.
func TestABusyAddressIsTheBootErrorBeforeAnyRead(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	err = run(context.Background(), quiet(), bootEnv(busy.Addr().String()))
	if !errors.Is(err, syscall.EADDRINUSE) || strings.Contains(err.Error(), "migrations") {
		t.Fatalf("boot on a busy address = %v, want the bind error before any read is wired", err)
	}
}

// When buildReads fails after the bind, the listener is closed (the port is free again).
func TestAFailedBuildReadsClosesTheListener(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	_ = probe.Close()
	if err := run(context.Background(), quiet(), bootEnv(addr)); err == nil || !strings.Contains(err.Error(), "migrations") {
		t.Fatalf("boot against a dead database = %v, want the migrations error", err)
	}
	again, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("the listener on %s was left open after the failed boot: %v", addr, err)
	}
	_ = again.Close()
}

// serve drains and returns nil when its context ends, and returns a serve error as is.
func TestServeStopsCleanlyOnCancel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, &http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second}, ln)
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve after cancel = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop")
	}
	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	_ = closed.Close()
	if err := serve(context.Background(), &http.Server{ReadHeaderTimeout: time.Second}, closed); err == nil {
		t.Fatal("serving a closed listener must fail")
	}
}
