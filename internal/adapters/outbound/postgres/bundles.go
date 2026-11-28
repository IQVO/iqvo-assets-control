package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Bundles implements ports.BundleStore.
type Bundles struct{ pool *pgxpool.Pool }

// NewBundles builds the store.
func NewBundles(pool *pgxpool.Pool) *Bundles { return &Bundles{pool: pool} }

const bundleCols = `application, version, sha256, files, received_at, COALESCE(idempotency_key, '')`

func scanBundle(row rowScanner) (bundle.Pushed, error) {
	var b bundle.Pushed
	var files []byte
	if err := row.Scan(&b.Application, &b.Version, &b.SHA256, &files, &b.ReceivedAt, &b.IdempotencyKey); err != nil {
		return b, err
	}
	b.ReceivedAt = b.ReceivedAt.UTC()
	return b, json.Unmarshal(files, &b.Files)
}

// Save stores a pushed bundle; when its application and version exist it stores nothing and
// returns the stored one.
func (s *Bundles) Save(ctx context.Context, b bundle.Pushed) (bundle.Pushed, bool, error) {
	files, err := json.Marshal(b.Files)
	if err != nil {
		return bundle.Pushed{}, false, err
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO pushed_bundles (application, version, sha256, files, received_at, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (application, version) DO NOTHING`,
		b.Application, b.Version, b.SHA256, json.RawMessage(files), b.ReceivedAt, nullString(b.IdempotencyKey))
	if err != nil {
		return bundle.Pushed{}, false, err
	}
	if tag.RowsAffected() == 1 {
		return b, false, nil
	}
	stored, err := scanBundle(s.pool.QueryRow(ctx, `SELECT `+bundleCols+` FROM pushed_bundles WHERE application = $1 AND version = $2`,
		b.Application, b.Version))
	return stored, true, err
}

// FindByIdempotencyKey returns the bundle pushed with key.
func (s *Bundles) FindByIdempotencyKey(ctx context.Context, key string) (bundle.Pushed, bool, error) {
	b, err := scanBundle(s.pool.QueryRow(ctx, `SELECT `+bundleCols+` FROM pushed_bundles WHERE idempotency_key = $1`, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return bundle.Pushed{}, false, nil
	}
	return b, err == nil, err
}

// Latest returns the newest pushed version of every application. Versions are compared as
// SemVer in Go, never as text.
func (s *Bundles) Latest(ctx context.Context) ([]bundle.Pushed, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+bundleCols+` FROM pushed_bundles ORDER BY application`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bundle.Pushed
	for rows.Next() {
		b, err := scanBundle(rows)
		if err != nil {
			return nil, err
		}
		if n := len(out); n > 0 && out[n-1].Application == b.Application {
			if bundleNewer(b, out[n-1]) {
				out[n-1] = b
			}
			continue
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func bundleNewer(a, b bundle.Pushed) bool {
	return landscape.CompareVersions(a.Version, b.Version) > 0
}
