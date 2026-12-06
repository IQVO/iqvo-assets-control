package usecases

import (
	"context"
	"errors"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The architecture explorer (ADR 0015): three L1 reads on the read seam shared by cmd/api,
// cmd/mcp and cmd/a2a, each a pure function of the selected snapshot's model.

// BriefingView explains one element of a snapshot.
type BriefingView struct {
	Snapshot string `json:"snapshot"`
	fleet.Briefing
}

// PathsView is how two elements of a snapshot are connected.
type PathsView struct {
	Snapshot string `json:"snapshot"`
	fleet.ConnectionPaths
}

// IntegrationView is how to integrate with a system of a snapshot.
type IntegrationView struct {
	Snapshot string `json:"snapshot"`
	fleet.IntegrationOptions
}

// Briefing answers the briefing of the element `<type>:<id>` names (type one of
// fleet.ExploreTypes); the specification kinds of its system come from the specification store.
func (s *Reader) Briefing(ctx context.Context, sel, typ, id string) (BriefingView, error) {
	if strings.TrimSpace(id) == "" {
		return BriefingView{}, &InvalidParameterError{Name: "id", Reason: "is required"}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return BriefingView{}, err
	}
	b, err := ix.BriefingOf(typ, id)
	if err != nil {
		return BriefingView{}, exploreError("type", typ, id, err)
	}
	if b.System != nil && s.specs != nil {
		refs, err := s.specs.ListSpecifications(ctx, snap.ID(), b.System.ID)
		if err != nil {
			return BriefingView{}, err
		}
		b.Specifications = fleet.SpecificationKindsOf(refs)
	}
	return BriefingView{Snapshot: snap.ID(), Briefing: b}, nil
}

// Paths answers how from and to (each `<type>:<id>` of a system, service, container, message or
// channel) are connected through their systems, within maxHops hops (1..6, 0 = 4).
func (s *Reader) Paths(ctx context.Context, sel, from, to string, maxHops int) (PathsView, error) {
	if maxHops < 0 || maxHops > fleet.MaxHops {
		return PathsView{}, &InvalidParameterError{Name: "maxHops", Reason: "must be between 1 and 6"}
	}
	ends := [2][2]string{}
	for i, p := range [2][2]string{{"from", from}, {"to", to}} {
		typ, id, ok := fleet.ParseTarget(strings.TrimSpace(p[1]))
		if !ok {
			return PathsView{}, &InvalidParameterError{Name: p[0], Reason: "must be <type>:<id>, e.g. system:checkout"}
		}
		ends[i] = [2]string{typ, id}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return PathsView{}, err
	}
	fr, fs, err := ix.PathEnd(ends[0][0], ends[0][1])
	if err != nil {
		return PathsView{}, exploreError("from", ends[0][0], ends[0][1], err)
	}
	tr, ts, err := ix.PathEnd(ends[1][0], ends[1][1])
	if err != nil {
		return PathsView{}, exploreError("to", ends[1][0], ends[1][1], err)
	}
	return PathsView{Snapshot: snap.ID(), ConnectionPaths: ix.PathsBetween(fr, fs, tr, ts, maxHops)}, nil
}

// IntegrationOptions answers how a consumer system (optional) can integrate with a provider.
func (s *Reader) IntegrationOptions(ctx context.Context, sel, provider, consumer string) (IntegrationView, error) {
	provider, consumer = strings.TrimSpace(provider), strings.TrimSpace(consumer)
	if provider == "" {
		return IntegrationView{}, &InvalidParameterError{Name: "provider", Reason: "is required"}
	}
	if consumer == provider {
		return IntegrationView{}, &InvalidParameterError{Name: "consumer", Reason: "must differ from the provider"}
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return IntegrationView{}, err
	}
	for _, id := range []string{provider, consumer} {
		if _, ok := ix.System(id); id != "" && !ok {
			return IntegrationView{}, notFound("system", id)
		}
	}
	o, _ := ix.IntegrationOptionsOf(provider, consumer)
	return IntegrationView{Snapshot: snap.ID(), IntegrationOptions: o}, nil
}

// exploreError maps an explorer error of the domain to the use-case error naming the parameter.
func exploreError(param, typ, id string, err error) error {
	switch {
	case errors.Is(err, fleet.ErrInvalidExploreType), errors.Is(err, fleet.ErrNotTraceable):
		return &InvalidParameterError{Name: param, Reason: err.Error()}
	case errors.Is(err, fleet.ErrUnknownTarget):
		return notFound(resourceName(typ), id)
	}
	return err
}

// resourceName is the not-found name of an explorer type (`message` for any message kind,
// `owner` for a user or a team, like the collections answer them).
func resourceName(typ string) string {
	switch typ {
	case fleet.TypeEvent, fleet.TypeCommand, fleet.TypeQuery:
		return fleet.TypeMessage
	case fleet.TypeUser, fleet.TypeTeam:
		return fleet.TypeOwner
	case fleet.TypeSubdomain:
		return fleet.TypeDomain
	}
	return typ
}
