package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// specificationRows are the per-snapshot references of the model's specification documents.
func specificationRows(id string, m *fleet.Model) table {
	t := table{"specifications", []string{"snapshot_id", "ordinal", "system_id", "service_id", "interface_id", "kind", "source",
		"path", "version", "spec_version", "media_type", "sha256", "size", "integrity", "repository", "commit_sha"}, nil}
	for i, s := range m.Specifications {
		t.rows = append(t.rows, []any{id, i, s.System, s.Service, s.Interface, s.Kind, s.Source, s.Path, s.Version, s.SpecVersion,
			s.MediaType, s.SHA256, s.Size, s.Integrity, s.Repository, s.Commit})
	}
	return t
}

// writeDocuments stores the documents no earlier snapshot stored (content-addressed: an unchanged
// document is never sent again). ON CONFLICT keeps a concurrent import that stored the same bytes
// first from failing this one.
func writeDocuments(ctx context.Context, tx pgx.Tx, docs []fleet.SpecificationDocument) error {
	if len(docs) == 0 {
		return nil
	}
	shas := make([]string, len(docs))
	for i, d := range docs {
		shas[i] = d.SHA256
	}
	rows, err := tx.Query(ctx, `SELECT sha256 FROM specification_documents WHERE sha256 = ANY($1)`, shas)
	if err != nil {
		return fmt.Errorf("read stored specification documents: %w", err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read stored specification documents: %w", err)
	}
	have := make(map[string]bool, len(stored))
	for _, s := range stored {
		have[s] = true
	}
	var newSHAs []string
	var sizes []int32
	var contents [][]byte
	for _, d := range docs {
		if !have[d.SHA256] {
			newSHAs, sizes, contents = append(newSHAs, d.SHA256), append(sizes, int32(len(d.Content))), append(contents, d.Content) //nolint:gosec // a document is at most 16 MiB
		}
	}
	if len(newSHAs) == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO specification_documents (sha256, size, content)
		SELECT * FROM unnest($1::text[], $2::int[], $3::bytea[]) ON CONFLICT (sha256) DO NOTHING`, newSHAs, sizes, contents)
	if err != nil {
		return fmt.Errorf("write specification documents: %w", err)
	}
	return nil
}

// ListSpecifications returns the specification references of a system in the snapshot
// (ports.SpecificationReader).
func (r *Snapshots) ListSpecifications(ctx context.Context, snapshotID, systemID string) ([]fleet.SpecificationRef, error) {
	rows, err := r.db.Query(ctx, `SELECT system_id, service_id, interface_id, kind, source, path, version, spec_version, media_type,
		sha256, size, integrity, repository, commit_sha FROM specifications WHERE snapshot_id = $1 AND system_id = $2
		ORDER BY ordinal`, snapshotID, systemID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (fleet.SpecificationRef, error) {
		var s fleet.SpecificationRef
		err := row.Scan(&s.System, &s.Service, &s.Interface, &s.Kind, &s.Source, &s.Path, &s.Version, &s.SpecVersion, &s.MediaType,
			&s.SHA256, &s.Size, &s.Integrity, &s.Repository, &s.Commit)
		return s, err
	})
}

// ReadDocument returns the stored bytes with the digest.
func (r *Snapshots) ReadDocument(ctx context.Context, sha256 string) (fleet.SpecificationDocument, bool, error) {
	doc := fleet.SpecificationDocument{SHA256: sha256}
	err := r.db.QueryRow(ctx, `SELECT content FROM specification_documents WHERE sha256 = $1`, sha256).Scan(&doc.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return fleet.SpecificationDocument{}, false, nil
	}
	if err != nil {
		return fleet.SpecificationDocument{}, false, err
	}
	return doc, true, nil
}

// pruneDocuments removes the documents no retained snapshot references any more.
func (r *Snapshots) pruneDocuments(ctx context.Context) error {
	_, err := r.db.Exec(ctx, `DELETE FROM specification_documents d
		WHERE NOT EXISTS (SELECT 1 FROM specifications s WHERE s.sha256 = d.sha256)
		AND NOT EXISTS (SELECT 1 FROM resources r WHERE r.type = 'decision' AND r.doc->>'sha256' = d.sha256)`)
	if err != nil {
		return fmt.Errorf("prune specification documents: %w", err)
	}
	return nil
}
