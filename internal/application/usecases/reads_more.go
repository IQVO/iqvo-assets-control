package usecases

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ListChannels answers every channel.
func (s *Reader) ListChannels(ctx context.Context, sel string) (List[fleet.Channel], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Channel]{}, err
	}
	return List[fleet.Channel]{Snapshot: refOf(snap), Items: filter(ix.M.Channels, func(*fleet.Channel) bool { return true })}, nil
}

// GetChannel answers one channel (by id or address).
func (s *Reader) GetChannel(ctx context.Context, sel, id string) (fleet.Channel, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Channel{}, err
	}
	if c, ok := ix.Channel(id); ok {
		return *c, nil
	}
	for i := range ix.M.Channels {
		if ix.M.Channels[i].Address == id {
			return ix.M.Channels[i], nil
		}
	}
	return fleet.Channel{}, notFound("channel", id)
}

// ListFlows answers every flow.
func (s *Reader) ListFlows(ctx context.Context, sel string) (List[fleet.Flow], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Flow]{}, err
	}
	return List[fleet.Flow]{Snapshot: refOf(snap), Items: filter(ix.M.Flows, func(*fleet.Flow) bool { return true })}, nil
}

// GetFlow answers one flow.
func (s *Reader) GetFlow(ctx context.Context, sel, id string) (fleet.Flow, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Flow{}, err
	}
	if f, ok := ix.Flow(id); ok {
		return *f, nil
	}
	return fleet.Flow{}, notFound("flow", id)
}

// ListEntities answers every entity.
func (s *Reader) ListEntities(ctx context.Context, sel string) (List[fleet.Entity], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Entity]{}, err
	}
	return List[fleet.Entity]{Snapshot: refOf(snap), Items: filter(ix.M.Entities, func(*fleet.Entity) bool { return true })}, nil
}

// GetEntity answers one entity.
func (s *Reader) GetEntity(ctx context.Context, sel, id string) (fleet.Entity, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Entity{}, err
	}
	if e, ok := ix.Entity(id); ok {
		return *e, nil
	}
	return fleet.Entity{}, notFound("entity", id)
}

// ListOwners answers every user and team.
func (s *Reader) ListOwners(ctx context.Context, sel string) (List[fleet.Owner], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Owner]{}, err
	}
	return List[fleet.Owner]{Snapshot: refOf(snap), Items: filter(ix.M.Owners, func(*fleet.Owner) bool { return true })}, nil
}

// GetOwner answers one user or team.
func (s *Reader) GetOwner(ctx context.Context, sel, id string) (fleet.Owner, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Owner{}, err
	}
	if o, ok := ix.Owner(id); ok {
		return *o, nil
	}
	return fleet.Owner{}, notFound("owner", id)
}

// ListFindings answers the findings that match f.
func (s *Reader) ListFindings(ctx context.Context, sel string, f FindingFilter) (List[fleet.Finding], error) {
	if err := f.valid(); err != nil {
		return List[fleet.Finding]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Finding]{}, err
	}
	items := filter(ix.M.Findings, func(x *fleet.Finding) bool {
		sys := ""
		if x.System != nil {
			sys = x.System.ID
		}
		return eq(f.Severity, x.Severity) && eq(f.Code, x.Code) && eq(f.System, sys) && (f.Rule == "" || strings.HasPrefix(x.Rule, f.Rule))
	})
	return List[fleet.Finding]{Snapshot: refOf(snap), Items: items}, nil
}

// Resources answers the Resources table of one resource (`message` resolves any message kind).
func (s *Reader) Resources(ctx context.Context, sel, typ, id string) (ResourcesView, error) {
	if err := oneOf("type", typ, ResourceTypes...); err != nil || typ == "" {
		return ResourcesView{}, &InvalidParameterError{Name: "type", Reason: "must be one of " + strings.Join(ResourceTypes, ", ")}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return ResourcesView{}, err
	}
	r, ok := ix.Resolve(typ, id)
	if !ok {
		return ResourcesView{}, notFound(typ, id)
	}
	return ResourcesView{Snapshot: refOf(snap), Resource: r, Items: ix.Resources(r)}, nil
}

// ContextMap answers the system context diagram of a system.
func (s *Reader) ContextMap(ctx context.Context, sel, system string) (ContextMapView, error) {
	if system == "" {
		return ContextMapView{}, &InvalidParameterError{Name: "system", Reason: "is required"}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return ContextMapView{}, err
	}
	cm, ok := ix.ContextMapOf(system)
	if !ok {
		return ContextMapView{}, notFound("system", system)
	}
	return ContextMapView{Snapshot: refOf(snap), ContextMap: cm}, nil
}

// MaxSearchHits bounds a search answer (the best matches first).
const MaxSearchHits = 50

// Search answers the resources whose id or name contains q, best matches first.
func (s *Reader) Search(ctx context.Context, sel, q string) (List[fleet.SearchHit], error) {
	if strings.TrimSpace(q) == "" {
		return List[fleet.SearchHit]{}, &InvalidParameterError{Name: "q", Reason: "is required"}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.SearchHit]{}, err
	}
	hits := ix.Search(q)
	return List[fleet.SearchHit]{Snapshot: refOf(snap), Items: hits[:min(len(hits), MaxSearchHits)]}, nil
}

// Impact answers who depends on a target `<type>:<id>`, up to depth hops (1..6, default 3).
func (s *Reader) Impact(ctx context.Context, sel, target string, depth int) (ImpactView, error) {
	typ, id, ok := fleet.ParseTarget(target)
	if !ok {
		return ImpactView{}, &InvalidParameterError{Name: "target", Reason: fleet.ErrInvalidTarget.Error()}
	}
	if depth < 0 || depth > 6 {
		return ImpactView{}, &InvalidParameterError{Name: "depth", Reason: "must be between 1 and 6"}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return ImpactView{}, err
	}
	im, err := ix.ImpactOf(typ, id, depth)
	switch {
	case errors.Is(err, fleet.ErrInvalidTarget):
		return ImpactView{}, &InvalidParameterError{Name: "target", Reason: err.Error()}
	case errors.Is(err, fleet.ErrUnknownTarget):
		return ImpactView{}, notFound(typ, id)
	}
	return ImpactView{Snapshot: refOf(snap), Impact: im}, err
}

// GraphParams are the query parameters of a graph.
type GraphParams struct {
	Lens, Focus, Detail         string
	Depth                       int
	Types, Provenances, Streams []string
}

// Graph answers the architecture graph through a lens.
func (s *Reader) Graph(ctx context.Context, sel string, p GraphParams) (GraphView, error) {
	q := fleet.GraphQuery{Lens: p.Lens, Focus: p.Focus, Depth: p.Depth, Types: p.Types, Provenances: p.Provenances,
		Streams: p.Streams}
	if err := p.valid(); err != nil {
		return GraphView{}, err
	}
	switch p.Detail {
	case "":
	case "all":
		q.Detail = -1
	case "containers":
		q.Detail = fleet.DetailContainers
	default:
		n, err := strconv.Atoi(p.Detail)
		if err != nil || n < 1 || n > 4 {
			return GraphView{}, &InvalidParameterError{Name: "detail", Reason: "must be 1, 2, 3, 4, all or containers"}
		}
		q.Detail = n
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return GraphView{}, err
	}
	g, err := ix.Graph(q)
	switch {
	case errors.Is(err, fleet.ErrInvalidLens):
		return GraphView{}, &InvalidParameterError{Name: "lens", Reason: err.Error()}
	case errors.Is(err, fleet.ErrUnknownFocus):
		return GraphView{}, notFound("focus", p.Focus)
	}
	return GraphView{Snapshot: refOf(snap), Graph: g}, err
}
