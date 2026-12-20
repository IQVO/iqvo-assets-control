package usecases

import (
	"context"
	"fmt"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The decision records of the registry (ADR 0016): the `docs/adr` of every repository, one
// resource each, their texts stored once per digest next to the specification documents.

// CollectionDecisions is the REST collection of the decision records.
const CollectionDecisions = "decisions"

// DecisionFilter filters ListDecisions. System is the system id of a record of a system's
// repository; Collection is the folder a record sits in (the system id, or `warehouse-docs.network`).
type DecisionFilter struct{ System, Collection, Scope, Status, Q string }

func (f DecisionFilter) valid() error {
	if err := oneOf("scope", f.Scope, fleet.DecisionScopeSystem, fleet.DecisionScopeFleet); err != nil {
		return err
	}
	return oneOf("status", f.Status, fleet.DecisionStatuses...)
}

// ListDecisions answers the decision records that match f, ordered by collection and number.
func (s *Reader) ListDecisions(ctx context.Context, sel string, f DecisionFilter) (List[fleet.Decision], error) {
	if err := f.valid(); err != nil {
		return List[fleet.Decision]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Decision]{}, err
	}
	items := filter(ix.M.Decisions, func(d *fleet.Decision) bool {
		return eq(f.System, systemOf(d)) && eq(f.Collection, d.Collection) && eq(f.Scope, d.Scope) && eq(f.Status, d.Status) &&
			matchQ(f.Q, d.ID, d.Title, d.Summary)
	})
	return List[fleet.Decision]{Snapshot: refOf(snap), Items: items}, nil
}

func systemOf(d *fleet.Decision) string {
	if d.System == nil {
		return ""
	}
	return d.System.ID
}

// GetDecision answers one decision record.
func (s *Reader) GetDecision(ctx context.Context, sel, id string) (fleet.Decision, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Decision{}, err
	}
	if d, ok := ix.Decision(id); ok {
		return *d, nil
	}
	return fleet.Decision{}, notFound("decision", id)
}

// DecisionText is one decision record with its Markdown text and the snapshot it was read from.
type DecisionText struct {
	Snapshot SnapshotRef
	// Pinned is true when the request named a snapshot id: the answer never changes.
	Pinned   bool
	Decision fleet.Decision
	Content  []byte
}

// GetDecisionText answers the Markdown text of one decision record, byte for byte as the
// repository held it.
func (s *Reader) GetDecisionText(ctx context.Context, sel, id string) (DecisionText, error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return DecisionText{}, err
	}
	d, ok := ix.Decision(id)
	if !ok {
		return DecisionText{}, notFound("decision", id)
	}
	if s.specs == nil {
		return DecisionText{}, ErrSpecificationsUnavailable
	}
	doc, found, err := s.specs.ReadDocument(ctx, d.SHA256)
	if err != nil {
		return DecisionText{}, err
	}
	if !found {
		return DecisionText{}, fmt.Errorf("the text %s of decision %s is missing from the store", d.SHA256, d.ID)
	}
	return DecisionText{Snapshot: refOf(snap), Pinned: sel != "" && sel != Latest, Decision: *d, Content: doc.Content}, nil
}
