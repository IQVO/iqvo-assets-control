package usecases

import (
	"context"
	"errors"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// GraphParams are the raw graph query parameters.
type GraphParams struct {
	Granularity  string
	Technologies []string
	Domains      []string
	Provenances  []string
	Streams      []string
	Focus        string
	Depth        int
}

var (
	technologies = []string{landscape.TechREST, landscape.TechEvent, landscape.TechMCP, landscape.TechA2A}
	provenances  = []string{landscape.ProvenanceDeclared, landscape.ProvenanceDerived, landscape.ProvenancePinned}
	streams      = []string{landscape.StreamEvents, landscape.StreamAnalytics}
	granularity  = []string{landscape.GranularityDomain, landscape.GranularityApplication, landscape.GranularityEvent}
)

func allIn(name string, values, allowed []string) error {
	for _, v := range values {
		if !contains(allowed, v) {
			return &InvalidParameterError{Name: name, Reason: "unknown value " + v}
		}
	}
	return nil
}

// Validate checks the parameters and applies the defaults (granularity application, depth 1).
func (p *GraphParams) Validate() error {
	if p.Granularity == "" {
		p.Granularity = landscape.GranularityApplication
	}
	if !contains(granularity, p.Granularity) {
		return &InvalidParameterError{Name: "granularity", Reason: "must be domain, application or event"}
	}
	if p.Depth == 0 {
		p.Depth = 1
	}
	if p.Depth < 1 || p.Depth > 4 {
		return &InvalidParameterError{Name: "depth", Reason: "must be between 1 and 4"}
	}
	return errors.Join(allIn("technology", p.Technologies, technologies), allIn("provenance", p.Provenances, provenances),
		allIn("streams", p.Streams, streams))
}

// Graph answers a graph projection.
func (s *Service) Graph(ctx context.Context, sel string, p GraphParams) (GraphView, error) {
	if err := p.Validate(); err != nil {
		return GraphView{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return GraphView{}, err
	}
	if p.Focus != "" {
		if _, ok := ix.l.Application(p.Focus); !ok {
			return GraphView{}, &NotFoundError{Resource: "application", ID: p.Focus}
		}
	}
	g := ix.l.Graph(landscape.GraphQuery{Granularity: p.Granularity, Technologies: p.Technologies, Domains: p.Domains,
		Provenances: p.Provenances, Streams: p.Streams, Focus: p.Focus, Depth: p.Depth})
	return GraphView{Snapshot: refOf(snap), Nodes: g.Nodes, Edges: g.Edges}, nil
}

// DefaultImpactDepth is the impact depth when none is given.
const DefaultImpactDepth = 3

// Impact answers who depends on target (application:<id> | event:<type> |
// operation:<assetId>#<operationId>) up to depth (1..6, default 3).
func (s *Service) Impact(ctx context.Context, sel, target string, depth int) (ImpactView, error) {
	if depth == 0 {
		depth = DefaultImpactDepth
	}
	if depth < 1 || depth > 6 {
		return ImpactView{}, &InvalidParameterError{Name: "depth", Reason: "must be between 1 and 6"}
	}
	t, err := landscape.ParseImpactTarget(target)
	if err != nil {
		return ImpactView{}, &InvalidParameterError{Name: "target", Reason: err.Error()}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return ImpactView{}, err
	}
	im, err := ix.l.Impact(t, depth)
	if errors.Is(err, landscape.ErrUnknownTarget) {
		return ImpactView{}, &NotFoundError{Resource: t.Type, ID: t.ID}
	}
	if err != nil {
		return ImpactView{}, err
	}
	return ImpactView{Snapshot: refOf(snap), Target: im.Target, Affected: im.Affected, Relations: im.Relations}, nil
}
