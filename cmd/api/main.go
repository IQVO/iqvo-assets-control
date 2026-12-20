// Command api serves the iqvo-assets-control REST API (apis/openapi.yaml) and runs the import
// worker (ADR 0003): it claims queued imports, enqueues periodic ones (IMPORT_INTERVAL) and fails
// imports a crashed replica abandoned.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	appcfg "github.com/IQVO/iqvo-assets-control/config"
	inhttp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/http"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/helm"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx, log, os.Getenv)
	stop()
	if err != nil {
		log.Error("iqvo-assets-control api stopped", "error", err)
		os.Exit(1)
	}
}

// run serves until ctx ends (SIGINT/SIGTERM in main), then shuts the server and the worker down.
func run(parent context.Context, log *slog.Logger, getenv func(string) string) error {
	cfg, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(parent)
	defer stop()
	if err := postgres.RunMigrations(cfg.MigrationsURL); err != nil {
		return err
	}
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc, err := wire(cfg, pool, log)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: inhttp.NewHandler(svc, pool.Ping, log), ReadHeaderTimeout: 10 * time.Second}
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		runWorker(ctx, svc, cfg, log)
	}()
	serveErr := make(chan error, 1)
	go func() {
		log.Info("iqvo-assets-control api listening", "addr", cfg.HTTPAddr, "importInterval", cfg.ImportInterval.String())
		serveErr <- srv.ListenAndServe()
	}()
	select {
	case err := <-serveErr:
		stop()
		<-workerDone
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdown)
	<-workerDone
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

func wire(cfg config, pool *pgxpool.Pool, log *slog.Logger) (*usecases.Service, error) {
	registry, err := appconfig.Parse(appcfg.Applications)
	if err != nil {
		return nil, err
	}
	journeys, err := fs.Sub(appcfg.Journeys, "journeys")
	if err != nil {
		return nil, err
	}
	parsed, err := appconfig.ParseJourneys(journeys) // an invalid journey refuses the boot (ADR 0012)
	if err != nil {
		return nil, err
	}
	registry = registry.WithJourneys(parsed)
	repo := postgres.NewSnapshots(pool)
	fetcher := github.New(github.Config{APIBaseURL: cfg.GitHubAPIURL, RawBaseURL: cfg.GitHubRawURL, Token: cfg.GitHubToken,
		Org: cfg.GitHubOrg, EcosystemRepository: cfg.EcosystemRepository, EcosystemRef: cfg.EcosystemRef,
		PlatformRepository: cfg.PlatformRepository, PlatformRef: cfg.PlatformRef})
	sc := usecases.DefaultConfig()
	sc.Retention = cfg.Retention
	return usecases.New(sc, usecases.Deps{Snapshots: repo, Models: repo, Fetcher: fetcher, Charts: fetcher, Decisions: fetcher,
		Renderer: helm.Renderer{}, Registry: registry,
		Bundles: postgres.NewBundles(pool), Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{}, Log: log})
}

// runWorker drives the import queue until ctx ends: every poll it fails abandoned imports,
// schedules a periodic import when one is due and runs every queued import.
func runWorker(ctx context.Context, svc *usecases.Service, cfg config, log *slog.Logger) {
	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()
	for {
		tick(ctx, svc, cfg, log)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func tick(ctx context.Context, svc *usecases.Service, cfg config, log *slog.Logger) {
	if n, err := svc.FailStale(ctx); err != nil {
		log.Warn("fail stale imports", "error", err)
	} else if n > 0 {
		log.Warn("failed abandoned imports", "count", n)
	}
	if queued, err := svc.ScheduleImport(ctx, cfg.ImportInterval); err != nil {
		log.Warn("schedule import", "error", err)
	} else if queued {
		log.Info("import scheduled")
	}
	for ctx.Err() == nil {
		claimed, err := svc.RunNextImport(ctx)
		if err != nil {
			log.Error("import failed", "error", err)
		}
		if !claimed {
			return
		}
	}
}
