package main

import (
	"context"
	"fmt"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// buildRefresh wires this binary's ONE write path (ADR 0007): the import queue
// (postgres.NewImportQueue) on its own read-write pool, which nothing else uses, under the same use
// case as POST /v1/snapshots. The pool is the only read-write pool of cmd/mcp; every other
// statement runs on buildReads' READ ONLY pool (internal/architecture/mcp_single_write_fitness_test.go).
func buildRefresh(ctx context.Context, cfg config) (*usecases.SnapshotRequester, func(), error) {
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, fmt.Errorf("postgres (import queue): %w", err)
	}
	r, err := usecases.NewSnapshotRequester(postgres.NewImportQueue(pool), system.Clock{}, system.IDs{})
	if err != nil {
		pool.Close()
		return nil, nil, err
	}
	return r, pool.Close, nil
}
