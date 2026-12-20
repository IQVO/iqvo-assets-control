package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Load reads the fleet model of a completed snapshot (nil when the snapshot has none).
func (r *Snapshots) Load(ctx context.Context, snapshotID string) (*fleet.Model, error) {
	var status string
	err := r.db.QueryRow(ctx, `SELECT status FROM snapshots WHERE id = $1`, snapshotID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if status != "completed" {
		return nil, nil
	}
	// every collection is empty rather than nil, as the import builds it
	m := &fleet.Model{Domains: []fleet.Domain{}, Systems: []fleet.System{}, Services: []fleet.Service{}, Containers: []fleet.Container{},
		AgentSurfaces: []fleet.AgentSurface{}, Decisions: []fleet.Decision{},
		Messages: []fleet.Message{}, Channels: []fleet.Channel{}, Flows: []fleet.Flow{}, Journeys: []fleet.Journey{}, Entities: []fleet.Entity{},
		Owners: []fleet.Owner{}, Actors: []fleet.Actor{}, Relationships: []fleet.Relationship{}, Findings: []fleet.Finding{}}
	targets := map[string]func(json.RawMessage) error{
		rowDomain:    appendDoc(&m.Domains),
		rowSystem:    appendDoc(&m.Systems),
		rowService:   appendDoc(&m.Services),
		rowContainer: appendDoc(&m.Containers),
		rowSurface:   appendDoc(&m.AgentSurfaces),
		rowDecision:  appendDoc(&m.Decisions),
		rowMessage:   appendDoc(&m.Messages),
		rowChannel:   appendDoc(&m.Channels),
		rowFlow:      appendDoc(&m.Flows),
		rowJourney:   appendDoc(&m.Journeys),
		rowEntity:    appendDoc(&m.Entities),
		rowOwner:     appendDoc(&m.Owners),
		rowActor:     appendDoc(&m.Actors),
	}
	err = r.each(ctx, `SELECT type, doc FROM resources WHERE snapshot_id = $1 ORDER BY type, ordinal`, snapshotID,
		func(rows pgx.Rows) error {
			var typ string
			var doc json.RawMessage
			if err := rows.Scan(&typ, &doc); err != nil {
				return err
			}
			add, ok := targets[typ]
			if !ok {
				return fmt.Errorf("unknown resource type %q", typ)
			}
			return add(doc)
		})
	if err != nil {
		return nil, err
	}
	addRel, addFinding := appendDoc(&m.Relationships), appendDoc(&m.Findings)
	if err := r.docs(ctx, `SELECT doc FROM relationships WHERE snapshot_id = $1 ORDER BY ordinal`, snapshotID, addRel); err != nil {
		return nil, err
	}
	if err := r.docs(ctx, `SELECT doc FROM findings WHERE snapshot_id = $1 ORDER BY ordinal`, snapshotID, addFinding); err != nil {
		return nil, err
	}
	m.EnsureServiceLists()
	m.EnsureJourneyLists()     // a snapshot stored before journeys (ADR 0012) has none
	m.LinkDependencyMessages() // also on snapshots stored before the field existed
	return m, nil
}

func appendDoc[T any](dst *[]T) func(json.RawMessage) error {
	return func(doc json.RawMessage) error {
		var v T
		if err := json.Unmarshal(doc, &v); err != nil {
			return err
		}
		*dst = append(*dst, v)
		return nil
	}
}

func (r *Snapshots) each(ctx context.Context, sql, id string, scan func(pgx.Rows) error) error {
	rows, err := r.db.Query(ctx, sql, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r *Snapshots) docs(ctx context.Context, sql, id string, add func(json.RawMessage) error) error {
	return r.each(ctx, sql, id, func(rows pgx.Rows) error {
		var doc json.RawMessage
		if err := rows.Scan(&doc); err != nil {
			return err
		}
		return add(doc)
	})
}
