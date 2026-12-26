// Command a2a is iqvo-assets-control's A2A agent (ADR 0010): it wires the Postgres snapshot repository,
// over a READ ONLY pool, into the usecases.Reader (the SAME reads the REST API and the MCP server serve),
// hands it to the inbound A2A adapter and serves Agent2Agent JSON-RPC over HTTP, stateless, at / and
// /a2a, with /healthz and the Agent Card at /.well-known/agent-card.json. It is a third, independent
// deployable beside cmd/api and cmd/mcp.
//
// READ-ONLY CHARTER: this agent answers; it changes nothing. No write use case, no import queue, no
// publisher, no import worker, GitHub fetcher or bundle store is wired here (the MCP surface's one write,
// request_snapshot_refresh, is not a skill), and every statement runs in a READ ONLY transaction
// (postgres.NewReadOnlyPool). There is NO auth of any kind (fleet decision 2026-09-11): access control is
// the in-cluster ClusterIP boundary.
//
// Environment (exactly what the chart renders, charts/iqvo-assets-control/tests/render_test.sh):
//
//	A2A_ADDR                 listen address (default :8093)
//	A2A_AGENT_URL            REQUIRED. Absolute http(s) URL of this agent's JSON-RPC endpoint, advertised on the card
//	SERVICE_VERSION          REQUIRED. the card's version (the chart's appVersion; never a made-up one)
//	LOG_LEVEL, ENVIRONMENT, OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_SERVICE_NAME  telemetry (ADR 0017)
//	DATABASE_URL             REQUIRED. the Postgres DSN cmd/api writes (may go through PgBouncer)
//	MIGRATIONS_DATABASE_URL  direct DSN for the boot migrations (default DATABASE_URL)
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/httpobs"
	inbounda2a "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/a2a"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/telemetry"
	"github.com/IQVO/iqvo-assets-control/internal/application/errdesc"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// serviceName is the default OTEL_SERVICE_NAME of this binary.
const serviceName = "iqvo-assets-control-a2a"

// observed puts the standard observability chain in front of newRouter's routes.
func observed(router http.Handler, name string, log *slog.Logger) http.Handler {
	return httpobs.WrapServeMux(router, []string{"GET /healthz", a2asrv.WellKnownAgentCardPath, "/a2a", "/"}, name, log)
}

// shutdownTimeout bounds the HTTP drain (the chart's grace period covers the preStop sleep plus it).
const shutdownTimeout = 20 * time.Second

type config struct {
	Addr, AgentURL, Version, DatabaseURL, MigrationsURL string
}

// loadConfig reads the environment. A2A_AGENT_URL, SERVICE_VERSION and DATABASE_URL are required: the
// card never carries a made-up address or version and the binary never falls back to an in-memory store.
// Every problem is reported at once, each naming its variable.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{Addr: strings.TrimSpace(getenv("A2A_ADDR")), AgentURL: strings.TrimSpace(getenv("A2A_AGENT_URL")),
		Version: strings.TrimSpace(getenv("SERVICE_VERSION")), DatabaseURL: getenv("DATABASE_URL"), MigrationsURL: getenv("MIGRATIONS_DATABASE_URL")}
	if c.Addr == "" {
		c.Addr = ":8093"
	}
	if c.MigrationsURL == "" {
		c.MigrationsURL = c.DatabaseURL
	}
	var problems []error
	if err := checkAgentURL(c.AgentURL); err != nil {
		problems = append(problems, err)
	}
	if c.Version == "" {
		problems = append(problems, errors.New("SERVICE_VERSION is required: the Agent Card carries the chart version"))
	}
	if c.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required: the A2A agent reads iqvo-assets-control's PostgreSQL"))
	}
	return c, errors.Join(problems...)
}

// checkAgentURL validates A2A_AGENT_URL: an absolute http(s) URL. The card is the discovery contract, so a
// relative or schemeless URL is a misconfiguration every client would hit and is refused at boot.
func checkAgentURL(raw string) error {
	if raw == "" {
		return errors.New("A2A_AGENT_URL is required: the Agent Card must advertise the absolute URL of this agent's JSON-RPC endpoint, " +
			"e.g. http://<release>-a2a.<ns>.svc.cluster.local:8093/")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("A2A_AGENT_URL=%q is not an absolute http(s) URL: the Agent Card must advertise the endpoint clients dial", raw)
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := boot(ctx, os.Stdout, os.Getenv)
	stop()
	os.Exit(code)
}

// boot runs the process and returns its exit code: a boot error is ONE JSON log line naming every bad
// variable, and exit code 1.
func boot(ctx context.Context, w io.Writer, getenv func(string) string) int {
	log := slog.New(telemetry.WithTraceContext(slog.NewJSONHandler(w,
		&slog.HandlerOptions{Level: telemetry.LogLevel(getenv("LOG_LEVEL")), ReplaceAttr: errdesc.ReplaceAttr})))
	slog.SetDefault(log)
	if err := run(ctx, log, getenv); err != nil {
		log.Error("iqvo-assets-control a2a stopped", "error", err)
		return 1
	}
	return 0
}

// run serves until ctx ends. It validates the configuration and binds the listener BEFORE the migrations
// and the pool, so a bad variable or a busy address is the boot error at once.
func run(ctx context.Context, log *slog.Logger, getenv func(string) string) error {
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(getenv("OTEL_SERVICE_NAME"))
	if name == "" {
		name = serviceName
	}
	// Before the pool: otelpgx binds to the global providers when it is built.
	shutdownTelemetry, err := telemetry.Setup(context.Background(), name, cfg.Version, getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if err != nil {
		_ = ln.Close()
		return err
	}
	defer telemetry.Flush(shutdownTelemetry)
	reads, closeReads, err := buildReads(ctx, cfg)
	if err != nil {
		_ = ln.Close()
		return err
	}
	defer closeReads()
	card := inbounda2a.Card(inbounda2a.Config{AgentURL: cfg.AgentURL, Version: cfg.Version})
	handler := inbounda2a.Handler(inbounda2a.NewExecutor(inbounda2a.Deps{Reads: reads}))
	srv := &http.Server{Handler: observed(newRouter(handler, card), name, log), ReadHeaderTimeout: 10 * time.Second}
	log.Info("iqvo-assets-control a2a listening (JSON-RPC over HTTP)", "addr", ln.Addr().String(), "version", cfg.Version)
	return serve(ctx, srv, ln)
}

// buildReads runs the idempotent migrations on the direct DSN (this binary may boot before cmd/api) and
// wires the Reader over the snapshot repository on a READ ONLY pool on DATABASE_URL. READ-ONLY wiring: no
// fetcher, registry, bundle store or import queue is constructed.
func buildReads(ctx context.Context, cfg config) (*usecases.Reader, func(), error) {
	if err := postgres.RunMigrations(cfg.MigrationsURL); err != nil {
		return nil, nil, fmt.Errorf("migrations: %w", err)
	}
	pool, err := postgres.NewReadOnlyPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: %w", err)
	}
	repo := postgres.NewSnapshots(pool)
	r, err := usecases.NewReader(repo, repo)
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	return r, pool.Close, nil
}

// serve runs srv on ln until ctx ends, then drains it.
func serve(ctx context.Context, srv *http.Server, ln net.Listener) error {
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	drain, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(drain)
}
