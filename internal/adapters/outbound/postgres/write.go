package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// Row types of the resources table.
const (
	rowDomain    = "domain"
	rowSystem    = "system"
	rowService   = "service"
	rowContainer = "container"
	rowSurface   = "agent-surface"
	rowDecision  = "decision"
	rowMessage   = "message"
	rowChannel   = "channel"
	rowFlow      = "flow"
	rowEntity    = "entity"
	rowOwner     = "owner"
	rowActor     = "actor"
	rowJourney   = "journey"
)

// SaveCompleted writes the completed snapshot, its sources and its whole fleet model (every
// resource, relationship and finding) in ONE transaction (COPY for every table). The snapshot
// must still be importing in the database, so a snapshot failed as stale meanwhile is never
// resurrected.
func (r *Snapshots) SaveCompleted(ctx context.Context, s *snapshot.Snapshot, m *fleet.Model) error {
	st := s.State()
	stats, err := json.Marshal(st.Stats)
	if err != nil {
		return err
	}
	tables, err := modelRows(st, m)
	if err != nil {
		return err
	}
	tx, err := r.db.Begin(ctx)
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
	if err := writeDocuments(ctx, tx, m.Documents); err != nil { // before the references that point at them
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

// resourceRows marshals every item of a collection into a resources row.
func resourceRows[T any](t *table, snapshotID, typ string, items []T, keys func(*T) (id, domain, system string)) error {
	for i := range items {
		doc, err := json.Marshal(items[i])
		if err != nil {
			return err
		}
		id, domain, system := keys(&items[i])
		t.rows = append(t.rows, []any{snapshotID, typ, id, i, domain, system, json.RawMessage(doc)})
	}
	return nil
}

func modelRows(st snapshot.State, m *fleet.Model) ([]table, error) {
	id := st.ID
	sources := table{"snapshot_sources", []string{"snapshot_id", "ordinal", "kind", "repository", "ref", "commit_sha", "path", "version"}, nil}
	for i, s := range st.Sources {
		sources.rows = append(sources.rows, []any{id, i, s.Kind, s.Repository, s.Ref, s.Commit, s.Path, s.Version})
	}
	res := table{"resources", []string{"snapshot_id", "type", "id", "ordinal", "domain_id", "system_id", "doc"}, nil}
	errs := []error{
		resourceRows(&res, id, rowDomain, m.Domains, func(x *fleet.Domain) (string, string, string) { return x.ID, x.ID, "" }),
		resourceRows(&res, id, rowSystem, m.Systems, func(x *fleet.System) (string, string, string) { return x.ID, x.Domain.ID, x.ID }),
		resourceRows(&res, id, rowService, m.Services, func(x *fleet.Service) (string, string, string) {
			return x.ID, x.Domain.ID, x.System.ID
		}),
		resourceRows(&res, id, rowContainer, m.Containers, func(x *fleet.Container) (string, string, string) {
			return x.ID, x.Domain.ID, x.System.ID
		}),
		resourceRows(&res, id, rowSurface, m.AgentSurfaces, func(x *fleet.AgentSurface) (string, string, string) {
			return x.ID, x.Domain.ID, x.System.ID
		}),
		resourceRows(&res, id, rowDecision, m.Decisions, func(x *fleet.Decision) (string, string, string) {
			sys := ""
			if x.System != nil {
				sys = x.System.ID
			}
			return x.ID, "", sys
		}),
		resourceRows(&res, id, rowMessage, m.Messages, func(x *fleet.Message) (string, string, string) {
			return x.ID, x.Domain.ID, x.System.ID
		}),
		resourceRows(&res, id, rowChannel, m.Channels, func(x *fleet.Channel) (string, string, string) { return x.ID, "", "" }),
		resourceRows(&res, id, rowFlow, m.Flows, func(x *fleet.Flow) (string, string, string) { return x.ID, "", "" }),
		resourceRows(&res, id, rowJourney, m.Journeys, func(x *fleet.Journey) (string, string, string) { return x.ID, "", "" }),
		resourceRows(&res, id, rowEntity, m.Entities, func(x *fleet.Entity) (string, string, string) {
			return x.ID, x.Domain.ID, x.System.ID
		}),
		resourceRows(&res, id, rowOwner, m.Owners, func(x *fleet.Owner) (string, string, string) { return x.ID, "", "" }),
		resourceRows(&res, id, rowActor, m.Actors, func(x *fleet.Actor) (string, string, string) { return x.ID, "", "" }),
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	rels := table{"relationships", []string{"snapshot_id", "id", "ordinal", "type", "from_key", "to_key", "doc"}, nil}
	for i := range m.Relationships {
		r := &m.Relationships[i]
		doc, err := json.Marshal(r)
		if err != nil {
			return nil, err
		}
		rels.rows = append(rels.rows, []any{id, r.ID, i, r.Type, r.From.Key(), r.To.Key(), json.RawMessage(doc)})
	}
	findings := table{"findings", []string{"snapshot_id", "id", "ordinal", "code", "severity", "system_id", "doc"}, nil}
	for i := range m.Findings {
		f := &m.Findings[i]
		doc, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		sys := ""
		if f.System != nil {
			sys = f.System.ID
		}
		findings.rows = append(findings.rows, []any{id, f.ID, i, f.Code, f.Severity, sys, json.RawMessage(doc)})
	}
	return []table{sources, res, rels, findings, specificationRows(id, m)}, nil
}
