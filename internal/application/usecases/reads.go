package usecases

import (
	"context"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// SystemFilter filters ListSystems.
type SystemFilter struct{ Domain, Scope, Q string }

// ServiceFilter filters ListServices.
type ServiceFilter struct{ System, Domain, Kind string }

// MessageFilter filters ListMessages.
type MessageFilter struct{ Kind, Domain, System, Service, Channel, Q string }

// FindingFilter filters ListFindings.
type FindingFilter struct{ Severity, Code, System string }

func matchQ(q string, fields ...string) bool {
	if q == "" {
		return true
	}
	q = strings.ToLower(q)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), q) {
			return true
		}
	}
	return false
}

func eq(want, got string) bool { return want == "" || want == got }

func notFound(resource, id string) error { return &NotFoundError{Resource: resource, ID: id} }

// filter keeps the items for which keep is true (never nil).
func filter[T any](items []T, keep func(*T) bool) []T {
	out := []T{}
	for i := range items {
		if keep(&items[i]) {
			out = append(out, items[i])
		}
	}
	return out
}

// ListDomains answers every domain and subdomain with its counts.
func (s *Reader) ListDomains(ctx context.Context, sel string) (List[fleet.Domain], error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Domain]{}, err
	}
	return List[fleet.Domain]{Snapshot: refOf(snap), Items: filter(ix.M.Domains, func(*fleet.Domain) bool { return true })}, nil
}

// GetDomain answers one domain.
func (s *Reader) GetDomain(ctx context.Context, sel, id string) (fleet.Domain, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Domain{}, err
	}
	if d, ok := ix.Domain(id); ok {
		return *d, nil
	}
	return fleet.Domain{}, notFound("domain", id)
}

// ListSystems answers the systems that match f.
func (s *Reader) ListSystems(ctx context.Context, sel string, f SystemFilter) (List[fleet.System], error) {
	if err := f.valid(); err != nil {
		return List[fleet.System]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.System]{}, err
	}
	items := filter(ix.M.Systems, func(x *fleet.System) bool {
		return eq(f.Domain, x.Domain.ID) && eq(f.Scope, x.Scope) && matchQ(f.Q, x.ID, x.Name, x.Summary)
	})
	return List[fleet.System]{Snapshot: refOf(snap), Items: items}, nil
}

// GetSystem answers one system.
func (s *Reader) GetSystem(ctx context.Context, sel, id string) (fleet.System, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.System{}, err
	}
	if x, ok := ix.System(id); ok {
		return *x, nil
	}
	return fleet.System{}, notFound("system", id)
}

// ListServices answers the services that match f.
func (s *Reader) ListServices(ctx context.Context, sel string, f ServiceFilter) (List[fleet.Service], error) {
	if err := f.valid(); err != nil {
		return List[fleet.Service]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Service]{}, err
	}
	items := filter(ix.M.Services, func(x *fleet.Service) bool {
		return eq(f.System, x.System.ID) && eq(f.Domain, x.Domain.ID) && eq(f.Kind, x.Kind)
	})
	return List[fleet.Service]{Snapshot: refOf(snap), Items: items}, nil
}

// GetService answers one service.
func (s *Reader) GetService(ctx context.Context, sel, id string) (fleet.Service, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Service{}, err
	}
	if x, ok := ix.Service(id); ok {
		return *x, nil
	}
	return fleet.Service{}, notFound("service", id)
}

// ListMessages answers the messages that match f, without their schemas.
func (s *Reader) ListMessages(ctx context.Context, sel string, f MessageFilter) (List[fleet.Message], error) {
	if err := f.valid(); err != nil {
		return List[fleet.Message]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Message]{}, err
	}
	items := filter(ix.M.Messages, func(x *fleet.Message) bool {
		return eq(f.Kind, x.Kind) && eq(f.Domain, x.Domain.ID) && eq(f.System, x.System.ID) && eq(f.Service, x.Service.ID) &&
			(f.Channel == "" || slices.ContainsFunc(x.Channels, func(c fleet.Ref) bool { return c.ID == f.Channel })) &&
			matchQ(f.Q, x.ID, x.Name, x.Summary, x.CatalogID)
	})
	for i := range items {
		items[i].Schema = nil
	}
	return List[fleet.Message]{Snapshot: refOf(snap), Items: items}, nil
}

// GetMessage answers one message; a version it does not carry is not found.
func (s *Reader) GetMessage(ctx context.Context, sel, id, version string) (fleet.Message, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Message{}, err
	}
	x, ok := ix.Message(id)
	if !ok {
		if mid, found := catalogMessage(ix, id); found {
			x, ok = ix.Message(mid)
		}
	}
	if !ok || (version != "" && !slices.Contains(x.Versions, version)) {
		return fleet.Message{}, notFound("message", id)
	}
	return *x, nil
}

// catalogMessage finds a message by its EventCatalog id.
func catalogMessage(ix *fleet.Index, catalogID string) (string, bool) {
	for i := range ix.M.Messages {
		if ix.M.Messages[i].CatalogID == catalogID {
			return ix.M.Messages[i].ID, true
		}
	}
	return "", false
}
