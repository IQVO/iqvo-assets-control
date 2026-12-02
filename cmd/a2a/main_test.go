package main

import (
	"context"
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

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"

	inbounda2a "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/a2a"
)

const testAgentURL = "http://iqvo-assets-control-a2a.warehouse-systems.svc.cluster.local:8093/"

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func goodEnv() map[string]string {
	return map[string]string{"A2A_AGENT_URL": testAgentURL, "SERVICE_VERSION": "0.1.5", "DATABASE_URL": "postgres://db"}
}

// newTestServer serves the real A2A adapter behind the real router; a skill that reads nothing needs no reads.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	card := inbounda2a.Card(inbounda2a.Config{AgentURL: testAgentURL, Version: "1.2.3"})
	srv := httptest.NewServer(newRouter(inbounda2a.Handler(inbounda2a.NewExecutor(inbounda2a.Deps{})), card))
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url string, header map[string]string) (status int, contentType, body string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(raw)
}

func TestHealthzIsOpen(t *testing.T) {
	status, contentType, body := get(t, newTestServer(t).URL+"/healthz", nil)
	if status != http.StatusOK || body != `{"status":"ok"}` || contentType != "application/json" {
		t.Fatalf("GET /healthz = %d %q %q", status, contentType, body)
	}
}

func TestTheCardIsServedAtTheWellKnownPath(t *testing.T) {
	status, _, body := get(t, newTestServer(t).URL+"/.well-known/agent-card.json", nil)
	if status != http.StatusOK {
		t.Fatalf("GET card = %d", status)
	}
	for _, want := range []string{`"name":"iqvo-assets-control"`, testAgentURL, `"find_capability"`, `"assess_change_impact"`, `"version":"1.2.3"`, `authority:L1`} {
		if !strings.Contains(body, want) {
			t.Errorf("agent card lacks %s: %s", want, body)
		}
	}
	if strings.Contains(body, "securitySchemes") {
		t.Errorf("the card declares security schemes: %s", body)
	}
}

// Both mount points reach the JSON-RPC handler: an unknown skill is answered in-band before any read runs,
// so a JSON-RPC result proves the request reached the SDK handler at this mount point.
func TestBothMountsReachTheJSONRPCHandlerWithoutCredentials(t *testing.T) {
	srv := newTestServer(t)
	for _, path := range []string{"/", "/a2a"} {
		client, err := a2aclient.NewFromCard(context.Background(), inbounda2a.Card(inbounda2a.Config{AgentURL: srv.URL + path, Version: "t"}))
		if err != nil {
			t.Fatal(err)
		}
		part := a2a.NewTextPart(`{"skill":"launch_rocket","arguments":{}}`)
		resp, err := client.SendMessage(context.Background(), &a2a.SendMessageRequest{Message: a2a.NewMessage(a2a.MessageRoleUser, part)})
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		msg, ok := resp.(*a2a.Message)
		if !ok || len(msg.Parts) < 2 {
			t.Fatalf("POST %s: reply = %T", path, resp)
		}
		text, _ := msg.Parts[1].Content.(a2a.Text)
		if !strings.Contains(string(text), "Unknown skill (400)") {
			t.Fatalf("POST %s: reply %q lacks the in-band unknown-skill problem", path, text)
		}
	}
}

// No key is read: a request with or without an Authorization header behaves the same.
func TestNoAuthIsRequired(t *testing.T) {
	srv := newTestServer(t)
	for _, auth := range []string{"", "Bearer nonsense"} {
		header := map[string]string{}
		if auth != "" {
			header["Authorization"] = auth
		}
		if status, _, _ := get(t, srv.URL+"/.well-known/agent-card.json", header); status != http.StatusOK {
			t.Fatalf("card with Authorization=%q = %d, want 200", auth, status)
		}
	}
}

func TestEachMissingOrRejectedValueIsABootErrorNamingIt(t *testing.T) {
	for _, tc := range []struct{ variable, value, want string }{
		{"A2A_AGENT_URL", "", "A2A_AGENT_URL is required"},
		{"A2A_AGENT_URL", "   ", "A2A_AGENT_URL is required"},
		{"A2A_AGENT_URL", "/a2a", `A2A_AGENT_URL="/a2a" is not an absolute http(s) URL`},
		{"A2A_AGENT_URL", "iqvo-assets-control-a2a:8093", "is not an absolute http(s) URL"},
		{"A2A_AGENT_URL", "ftp://host/", "is not an absolute http(s) URL"},
		{"A2A_AGENT_URL", "http:///a2a", "is not an absolute http(s) URL"},
		{"SERVICE_VERSION", "  ", "SERVICE_VERSION is required"},
		{"DATABASE_URL", "", "DATABASE_URL is required"},
	} {
		e := goodEnv()
		e[tc.variable] = tc.value
		_, err := loadConfig(env(e))
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), tc.variable) {
			t.Errorf("%s=%q: %v, want a boot error naming it with %q", tc.variable, tc.value, err, tc.want)
		}
	}
}

func TestEveryProblemIsReportedAtOnce(t *testing.T) {
	_, err := loadConfig(env(map[string]string{}))
	for _, v := range []string{"A2A_AGENT_URL", "SERVICE_VERSION", "DATABASE_URL"} {
		if err == nil || !strings.Contains(err.Error(), v) {
			t.Errorf("the boot error does not name %s: %v", v, err)
		}
	}
}

func TestConfigDefaultsAndOverrides(t *testing.T) {
	c, err := loadConfig(env(map[string]string{"DATABASE_URL": "postgres://db", "SERVICE_VERSION": " 0.1.5 ", "A2A_AGENT_URL": " https://gw.example/api/a2a/iqvo-assets-control/ "}))
	want := config{Addr: ":8093", AgentURL: "https://gw.example/api/a2a/iqvo-assets-control/", Version: "0.1.5", DatabaseURL: "postgres://db", MigrationsURL: "postgres://db"}
	if err != nil || c != want {
		t.Fatalf("defaults = %+v (%v), want %+v", c, err, want)
	}
	e := goodEnv()
	e["A2A_ADDR"], e["DATABASE_URL"], e["MIGRATIONS_DATABASE_URL"] = ":9", "postgres://pooled", "postgres://direct"
	c, err = loadConfig(env(e))
	if err != nil || c.Addr != ":9" || c.DatabaseURL != "postgres://pooled" || c.MigrationsURL != "postgres://direct" {
		t.Fatalf("overrides = %+v (%v)", c, err)
	}
}

// boot fails fast on a bad configuration: one JSON log line naming the variable, exit code 1, before the
// listener binds or any database is dialled.
func TestBootFailsFastBeforeBindingTheListener(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	e := goodEnv()
	e["A2A_ADDR"], e["A2A_AGENT_URL"] = addr, ""
	var out strings.Builder
	start := time.Now()
	if code := boot(context.Background(), &out, env(e)); code != 1 || !strings.Contains(out.String(), "A2A_AGENT_URL is required") || strings.Count(out.String(), "\n") != 1 {
		t.Fatalf("boot = %d %q, want 1 and one line naming A2A_AGENT_URL", code, out.String())
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("a configuration error must not wait on any dependency")
	}
	if c, derr := (&net.Dialer{Timeout: 200 * time.Millisecond}).DialContext(t.Context(), "tcp", addr); derr == nil {
		_ = c.Close()
		t.Fatal("the listener was bound although the configuration is invalid")
	}
}

// A busy address is the boot error at once, before the migrations and the pool.
func TestABusyAddressIsABootError(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	e := goodEnv()
	e["A2A_ADDR"] = l.Addr().String()
	if err := run(context.Background(), quiet(), env(e)); err == nil || !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("run on a busy address = %v, want EADDRINUSE", err)
	}
}

// An unreachable database stops the boot with the migrations' error and frees the listener.
func TestAnUnreachableDatabaseStopsTheBoot(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	e := goodEnv()
	e["A2A_ADDR"], e["DATABASE_URL"] = addr, "postgres://u@127.0.0.1:1/db?sslmode=disable&connect_timeout=1"
	err = run(context.Background(), quiet(), env(e))
	if err == nil || !strings.Contains(err.Error(), "migrations") {
		t.Fatalf("run = %v, want the migrations error", err)
	}
	ln, lerr := (&net.ListenConfig{}).Listen(t.Context(), "tcp", addr)
	if lerr != nil {
		t.Fatalf("the listener leaked after a failed boot: %v", lerr)
	}
	_ = ln.Close()
}

func TestServeDrainsOnContextEnd(t *testing.T) {
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, &http.Server{Handler: newRouter(http.NotFoundHandler(), inbounda2a.Card(inbounda2a.Config{AgentURL: testAgentURL, Version: "t"}))}, ln)
	}()
	if status, _, _ := get(t, "http://"+ln.Addr().String()+"/healthz", nil); status != http.StatusOK {
		t.Fatalf("healthz = %d", status)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not drain")
	}
}
