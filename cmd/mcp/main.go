// Command mcp is iqvo-assets-control's MCP server: it wires the Postgres snapshot repository, over a
// READ ONLY pool, into the usecases.Reader (the SAME reads the REST API serves), and the import queue,
// over a read-write pool of its own, into the usecases.SnapshotRequester (the SAME use case as POST
// /v1/snapshots), hands both to the inbound MCP adapter and serves MCP over Streamable HTTP only (no
// stdio, no SSE), stateless, at /mcp (and /), with /healthz and the server card at
// /.well-known/mcp-server-card. It is a second, independent deployable beside cmd/api.
//
// ONE WRITE (ADR 0007): request_snapshot_refresh queues an import through the import queue
// (buildRefresh). No import worker, GitHub fetcher, bundle store or other write use case is wired
// here, and every other statement runs in a READ ONLY transaction (postgres.NewReadOnlyPool).
// There is NO auth of any kind (fleet decision 2026-09-11): access control is the in-cluster
// ClusterIP boundary.
//
// Environment (exactly what the chart renders, charts/iqvo-assets-control/tests/render_test.sh):
//
//	MCP_ADDR                 listen address (default :8090)
//	MCP_SERVER_VERSION       REQUIRED. serverInfo.version and the server card's version (MC-5)
//	LOG_LEVEL, ENVIRONMENT, SERVICE_VERSION, OTEL_EXPORTER_OTLP_ENDPOINT, OTEL_SERVICE_NAME  telemetry (ADR 0017)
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
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/httpobs"
	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/telemetry"
	"github.com/IQVO/iqvo-assets-control/internal/application/errdesc"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// serviceName is the default OTEL_SERVICE_NAME of this binary.
const serviceName = "iqvo-assets-control-mcp"

// observed puts the standard observability chain in front of newRouter's routes.
func observed(router http.Handler, name string, log *slog.Logger) http.Handler {
	return httpobs.WrapServeMux(router, []string{"GET /healthz", "GET " + inboundmcp.CardPath, "/mcp", "/"}, name, log)
}

// shutdownTimeout bounds the HTTP drain (the chart's grace period covers the preStop sleep plus it).
const shutdownTimeout = 20 * time.Second

type config struct {
	Addr, Version, DatabaseURL, MigrationsURL string
}

// loadConfig reads the environment. MCP_SERVER_VERSION and DATABASE_URL are required: the card
// never carries a made-up version (MC-5) and the binary never falls back to an in-memory store.
func loadConfig(getenv func(string) string) (config, error) {
	c := config{Addr: strings.TrimSpace(getenv("MCP_ADDR")), Version: strings.TrimSpace(getenv("MCP_SERVER_VERSION")),
		DatabaseURL: getenv("DATABASE_URL"), MigrationsURL: getenv("MIGRATIONS_DATABASE_URL")}
	if c.Addr == "" {
		c.Addr = ":8090"
	}
	if c.MigrationsURL == "" {
		c.MigrationsURL = c.DatabaseURL
	}
	var problems []error
	if c.Version == "" {
		problems = append(problems, errors.New("MCP_SERVER_VERSION is required: the server card and serverInfo carry the chart version (MC-5)"))
	}
	if c.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required: the MCP server reads iqvo-assets-control's PostgreSQL"))
	}
	return c, errors.Join(problems...)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := boot(ctx, os.Stdout, os.Getenv)
	stop()
	os.Exit(code)
}

// boot runs the process and returns its exit code: a boot error is ONE JSON log line naming every
// bad variable, and exit code 1.
func boot(ctx context.Context, w io.Writer, getenv func(string) string) int {
	log := slog.New(telemetry.WithTraceContext(slog.NewJSONHandler(w,
		&slog.HandlerOptions{Level: telemetry.LogLevel(getenv("LOG_LEVEL")), ReplaceAttr: errdesc.ReplaceAttr})))
	slog.SetDefault(log)
	if err := run(ctx, log, getenv); err != nil {
		log.Error("iqvo-assets-control mcp stopped", "error", err)
		return 1
	}
	return 0
}

// run serves until ctx ends. It binds the listener BEFORE the migrations and the pool, so a busy
// address is the boot error at once, and closes it again when building the reads fails.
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
	version := strings.TrimSpace(getenv("SERVICE_VERSION"))
	if version == "" {
		version = cfg.Version
	}
	// Before the pools: otelpgx binds to the global providers when a pool is built.
	shutdownTelemetry, err := telemetry.Setup(context.Background(), name, version, getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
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
	refresh, closeRefresh, err := buildRefresh(ctx, cfg)
	if err != nil {
		_ = ln.Close()
		return err
	}
	defer closeRefresh()
	server := inboundmcp.NewServer(inboundmcp.Deps{Reads: reads, Refresh: refresh, Version: cfg.Version})
	srv := &http.Server{Handler: observed(newRouter(inboundmcp.Handler(server), cfg.Version), name, log), ReadHeaderTimeout: 10 * time.Second}
	log.Info("iqvo-assets-control mcp listening (Streamable HTTP)", "addr", ln.Addr().String(), "version", cfg.Version)
	return serve(ctx, srv, ln)
}

// buildReads runs the idempotent migrations on the direct DSN (this binary may boot before
// cmd/api) and wires the Reader over the snapshot repository on a READ ONLY pool on DATABASE_URL.
// READ-ONLY wiring: no fetcher, registry or bundle store is constructed.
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
