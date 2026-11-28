package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// SaveCompleted writes the completed snapshot, its sources, its whole landscape and its findings
// in ONE transaction (COPY for every table). The snapshot must still be importing in the
// database, so a snapshot failed as stale meanwhile is never resurrected.
func (r *Snapshots) SaveCompleted(ctx context.Context, s *snapshot.Snapshot, l *landscape.Landscape) error {
	st := s.State()
	stats, err := json.Marshal(st.Stats)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE snapshots SET status = $2, completed_at = $3, stats = $4
		WHERE id = $1 AND status = 'importing'`, st.ID, string(st.Status), nullTime(st.CompletedAt), json.RawMessage(stats))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("snapshot %s is no longer importing", st.ID)
	}
	tables, err := landscapeRows(st, l)
	if err != nil {
		return err
	}
	for _, t := range tables {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{t.name}, t.cols, pgx.CopyFromRows(t.rows)); err != nil {
			return fmt.Errorf("write %s: %w", t.name, err)
		}
	}
	return tx.Commit(ctx)
}

type table struct {
	name string
	cols []string
	rows [][]any
}

func landscapeRows(st snapshot.State, l *landscape.Landscape) ([]table, error) {
	id := st.ID
	sources := table{"snapshot_sources", []string{"snapshot_id", "ordinal", "kind", "repository", "ref", "commit_sha", "path", "version"}, nil}
	for i, s := range st.Sources {
		sources.rows = append(sources.rows, []any{id, i, s.Kind, s.Repository, s.Ref, s.Commit, s.Path, s.Version})
	}
	domains := table{"domains", []string{"snapshot_id", "id", "name", "summary", "description", "type_org"}, nil}
	for _, d := range l.Domains {
		domains.rows = append(domains.rows, []any{id, d.ID, d.Name, d.Summary, d.Description, d.TypeOrg})
	}
	apps, assets, ops := applicationRows(id, l)
	events, err := eventRows(id, l)
	if err != nil {
		return nil, err
	}
	rels, evidence, err := relationRows(id, l)
	if err != nil {
		return nil, err
	}
	findings, err := findingRows(id, l)
	if err != nil {
		return nil, err
	}
	return []table{sources, domains, apps, assets, ops, events, rels, evidence, findings}, nil
}

func strs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func applicationRows(id string, l *landscape.Landscape) (table, table, table) {
	apps := table{"applications", []string{"snapshot_id", "id", "name", "kind", "domain_id", "classification", "tier", "purpose",
		"description", "repository", "tags", "owners", "publishes", "standard_level", "bundle_version"}, nil}
	assets := table{"assets", []string{"snapshot_id", "id", "application_id", "ordinal", "kind", "version", "spec_version",
		"exposure", "documents"}, nil}
	ops := table{"operations", []string{"snapshot_id", "application_id", "asset_id", "ordinal", "id", "kind", "summary",
		"method", "path", "channel", "event_types", "effect", "authority"}, nil}
	for i := range l.Applications {
		a := &l.Applications[i]
		apps.rows = append(apps.rows, []any{id, a.ID, a.Name, a.Kind, a.DomainID, a.Classification, a.Tier, a.Purpose,
			a.Description, a.Repository, strs(a.Tags), strs(a.Owners), strs(a.Publishes), a.Standard.Level, a.Standard.BundleVersion})
		for j, as := range a.Assets {
			assets.rows = append(assets.rows, []any{id, as.ID, a.ID, j, as.Kind, as.Version, as.SpecVersion, as.Exposure, strs(as.Documents)})
			for k, op := range as.Operations {
				ops.rows = append(ops.rows, []any{id, a.ID, as.ID, k, op.ID, op.Kind, op.Summary, op.Method, op.Path, op.Channel,
					strs(op.EventTypes), op.Effect, op.Authority})
			}
		}
	}
	return apps, assets, ops
}

func jsonOrNil(v any, empty bool) (any, error) {
	if empty {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

func eventRows(id string, l *landscape.Landscape) (table, error) {
	t := table{"event_types", []string{"snapshot_id", "type", "name", "entity", "domain_id", "producer_id", "channel", "channels",
		"stream", "consumer_ids", "no_consumer_reason", "summary", "version", "description", "schema"}, nil}
	for i := range l.EventTypes {
		e := &l.EventTypes[i]
		schema, err := jsonOrNil(e.Schema, e.Schema == nil)
		if err != nil {
			return t, fmt.Errorf("encode the schema of %s: %w", e.Type, err)
		}
		t.rows = append(t.rows, []any{id, e.Type, e.Name, e.Entity, e.DomainID, e.ProducerID, e.Channel, strs(e.Channels),
			e.Stream, strs(e.ConsumerIDs), e.NoConsumerReason, e.Summary, e.Version, e.Description, schema})
	}
	return t, nil
}

func relationRows(id string, l *landscape.Landscape) (table, table, error) {
	rels := table{"relations", []string{"snapshot_id", "id", "kind", "technology", "from_app", "to_app", "asset_id", "operation_id",
		"method", "path", "channel", "event_types", "provenance", "business"}, nil}
	ev := table{"relation_evidence", []string{"snapshot_id", "relation_id", "ordinal", "repository", "commit_sha", "path", "note"}, nil}
	for _, r := range l.Relations {
		business, err := jsonOrNil(r.Business, r.Business == nil)
		if err != nil {
			return rels, ev, err
		}
		o := r.Operation
		rels.rows = append(rels.rows, []any{id, r.ID, r.Kind, r.Technology, r.From, r.To, o.AssetID, o.OperationID, o.Method,
			o.Path, o.Channel, strs(o.EventTypes), r.Provenance, business})
		for i, e := range r.Evidence {
			ev.rows = append(ev.rows, []any{id, r.ID, i, e.Repository, e.Commit, e.Path, e.Note})
		}
	}
	return rels, ev, nil
}

func findingRows(id string, l *landscape.Landscape) (table, error) {
	t := table{"findings", []string{"snapshot_id", "id", "ordinal", "code", "severity", "subject_type", "subject_id",
		"application_id", "message", "evidence"}, nil}
	for i, f := range l.Findings {
		ev := f.Evidence
		if ev == nil {
			ev = []landscape.Evidence{}
		}
		b, err := json.Marshal(ev)
		if err != nil {
			return t, err
		}
		t.rows = append(t.rows, []any{id, f.ID, i, f.Code, f.Severity, f.SubjectType, f.SubjectID, f.ApplicationID, f.Message,
			json.RawMessage(b)})
	}
	return t, nil
}
