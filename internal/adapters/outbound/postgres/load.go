package postgres

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Load reads the landscape and findings of a snapshot (nil when the snapshot has none).
func (r *Snapshots) Load(ctx context.Context, snapshotID string) (*landscape.Landscape, error) {
	var completed bool
	if err := r.pool.QueryRow(ctx, `SELECT status = 'completed' FROM snapshots WHERE id = $1`, snapshotID).Scan(&completed); err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if !completed {
		return nil, nil
	}
	l := &landscape.Landscape{}
	steps := []func(context.Context, string, *landscape.Landscape) error{
		r.loadDomains, r.loadApplications, r.loadEvents, r.loadRelations, r.loadFindings,
	}
	for _, step := range steps {
		if err := step(ctx, snapshotID, l); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// each runs a query and scans every row with scan.
func (r *Snapshots) each(ctx context.Context, sql string, id string, scan func(pgx.Rows) error) error {
	rows, err := r.pool.Query(ctx, sql, id)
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

func (r *Snapshots) loadDomains(ctx context.Context, id string, l *landscape.Landscape) error {
	return r.each(ctx, `SELECT id, name, summary, description, type_org FROM domains WHERE snapshot_id = $1 ORDER BY id`, id,
		func(rows pgx.Rows) error {
			var d landscape.Domain
			err := rows.Scan(&d.ID, &d.Name, &d.Summary, &d.Description, &d.TypeOrg)
			l.Domains = append(l.Domains, d)
			return err
		})
}

func (r *Snapshots) loadApplications(ctx context.Context, id string, l *landscape.Landscape) error {
	index := map[string]int{}
	err := r.each(ctx, `SELECT id, name, kind, domain_id, classification, tier, purpose, description, repository, tags, owners,
		publishes, standard_level, bundle_version FROM applications WHERE snapshot_id = $1 ORDER BY id`, id,
		func(rows pgx.Rows) error {
			var a landscape.Application
			err := rows.Scan(&a.ID, &a.Name, &a.Kind, &a.DomainID, &a.Classification, &a.Tier, &a.Purpose, &a.Description,
				&a.Repository, &a.Tags, &a.Owners, &a.Publishes, &a.Standard.Level, &a.Standard.BundleVersion)
			a.Tags, a.Owners, a.Publishes = nilIfEmpty(a.Tags), nilIfEmpty(a.Owners), nilIfEmpty(a.Publishes)
			index[a.ID] = len(l.Applications)
			l.Applications = append(l.Applications, a)
			return err
		})
	if err != nil {
		return err
	}
	assetIndex := map[string]int{}
	err = r.each(ctx, `SELECT application_id, id, kind, version, spec_version, exposure, documents FROM assets
		WHERE snapshot_id = $1 ORDER BY application_id, ordinal`, id, func(rows pgx.Rows) error {
		var app string
		var as landscape.Asset
		err := rows.Scan(&app, &as.ID, &as.Kind, &as.Version, &as.SpecVersion, &as.Exposure, &as.Documents)
		a := &l.Applications[index[app]]
		assetIndex[app+"\x00"+as.ID] = len(a.Assets)
		a.Assets = append(a.Assets, as)
		return err
	})
	if err != nil {
		return err
	}
	return r.each(ctx, `SELECT application_id, asset_id, id, kind, summary, method, path, channel, event_types, effect, authority
		FROM operations WHERE snapshot_id = $1 ORDER BY application_id, asset_id, ordinal`, id, func(rows pgx.Rows) error {
		var app, asset string
		var op landscape.Operation
		err := rows.Scan(&app, &asset, &op.ID, &op.Kind, &op.Summary, &op.Method, &op.Path, &op.Channel, &op.EventTypes,
			&op.Effect, &op.Authority)
		as := &l.Applications[index[app]].Assets[assetIndex[app+"\x00"+asset]]
		op.EventTypes = nilIfEmpty(op.EventTypes)
		as.Operations = append(as.Operations, op)
		return err
	})
}

func (r *Snapshots) loadEvents(ctx context.Context, id string, l *landscape.Landscape) error {
	return r.each(ctx, `SELECT type, name, entity, domain_id, producer_id, channel, channels, stream, consumer_ids,
		no_consumer_reason, summary, version, description, schema FROM event_types WHERE snapshot_id = $1 ORDER BY type`, id,
		func(rows pgx.Rows) error {
			var e landscape.EventType
			var schema []byte
			if err := rows.Scan(&e.Type, &e.Name, &e.Entity, &e.DomainID, &e.ProducerID, &e.Channel, &e.Channels, &e.Stream,
				&e.ConsumerIDs, &e.NoConsumerReason, &e.Summary, &e.Version, &e.Description, &schema); err != nil {
				return err
			}
			if schema != nil {
				if err := json.Unmarshal(schema, &e.Schema); err != nil {
					return err
				}
			}
			l.EventTypes = append(l.EventTypes, e)
			return nil
		})
}

func (r *Snapshots) loadRelations(ctx context.Context, id string, l *landscape.Landscape) error {
	index := map[string]int{}
	err := r.each(ctx, `SELECT id, kind, technology, from_app, to_app, asset_id, operation_id, method, path, channel,
		event_types, provenance, business FROM relations WHERE snapshot_id = $1 ORDER BY id`, id, func(rows pgx.Rows) error {
		var rel landscape.Relation
		var business []byte
		o := &rel.Operation
		if err := rows.Scan(&rel.ID, &rel.Kind, &rel.Technology, &rel.From, &rel.To, &o.AssetID, &o.OperationID, &o.Method,
			&o.Path, &o.Channel, &o.EventTypes, &rel.Provenance, &business); err != nil {
			return err
		}
		if len(o.EventTypes) == 0 {
			o.EventTypes = nil
		}
		if business != nil {
			rel.Business = &landscape.Business{}
			if err := json.Unmarshal(business, rel.Business); err != nil {
				return err
			}
		}
		index[rel.ID] = len(l.Relations)
		l.Relations = append(l.Relations, rel)
		return nil
	})
	if err != nil {
		return err
	}
	return r.each(ctx, `SELECT relation_id, repository, commit_sha, path, note FROM relation_evidence WHERE snapshot_id = $1
		ORDER BY relation_id, ordinal`, id, func(rows pgx.Rows) error {
		var rid string
		var e landscape.Evidence
		err := rows.Scan(&rid, &e.Repository, &e.Commit, &e.Path, &e.Note)
		rel := &l.Relations[index[rid]]
		rel.Evidence = append(rel.Evidence, e)
		return err
	})
}

func (r *Snapshots) loadFindings(ctx context.Context, id string, l *landscape.Landscape) error {
	return r.each(ctx, `SELECT id, code, severity, subject_type, subject_id, application_id, message, evidence FROM findings
		WHERE snapshot_id = $1 ORDER BY ordinal`, id, func(rows pgx.Rows) error {
		var f landscape.Finding
		var ev []byte
		if err := rows.Scan(&f.ID, &f.Code, &f.Severity, &f.SubjectType, &f.SubjectID, &f.ApplicationID, &f.Message, &ev); err != nil {
			return err
		}
		if err := json.Unmarshal(ev, &f.Evidence); err != nil {
			return err
		}
		l.Findings = append(l.Findings, f)
		return nil
	})
}

// nilIfEmpty reads an empty text[] back as the nil slice the domain builds.
func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}
