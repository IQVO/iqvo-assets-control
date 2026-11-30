package usecases

import (
	"context"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The containers of the services and the interfaces they serve (ADR 0009).

// CollectionContainers is the REST collection of the containers.
const CollectionContainers = "containers"

// containerKinds are the container kinds a filter accepts.
var containerKinds = []string{fleet.ContainerApplication, fleet.ContainerWorker, fleet.ContainerFrontend, fleet.ContainerAgent,
	fleet.ContainerDatabase, fleet.ContainerCache}

// ContainerFilter filters ListContainers.
type ContainerFilter struct{ System, Service, Kind string }

func (f ContainerFilter) valid() error { return oneOf("kind", f.Kind, containerKinds...) }

// InterfaceList is the interfaces of one service.
type InterfaceList struct {
	Service fleet.Ref `json:"service"`
	List[fleet.Interface]
}

// ListContainers answers the containers that match f; a service filter accepts an interface id.
func (s *Reader) ListContainers(ctx context.Context, sel string, f ContainerFilter) (List[fleet.Container], error) {
	if err := f.valid(); err != nil {
		return List[fleet.Container]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Container]{}, err
	}
	if alias, ok := ix.ServiceOfInterface(f.Service); ok {
		f.Service = alias
	}
	items := filter(ix.M.Containers, func(c *fleet.Container) bool {
		return eq(f.System, c.System.ID) && eq(f.Service, c.Service.ID) && eq(f.Kind, c.Kind)
	})
	return List[fleet.Container]{Snapshot: refOf(snap), Items: items}, nil
}

// GetContainer answers one container.
func (s *Reader) GetContainer(ctx context.Context, sel, id string) (fleet.Container, error) {
	_, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return fleet.Container{}, err
	}
	if c, ok := ix.Container(id); ok {
		return *c, nil
	}
	return fleet.Container{}, notFound("container", id)
}

// ServiceContainers answers the containers of one service (service-not-found when there is none).
func (s *Reader) ServiceContainers(ctx context.Context, sel, id string, f ContainerFilter) (List[fleet.Container], error) {
	if err := f.valid(); err != nil {
		return List[fleet.Container]{}, err
	}
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return List[fleet.Container]{}, err
	}
	svc, err := serviceIn(ix, id)
	if err != nil {
		return List[fleet.Container]{}, err
	}
	items := filter(svc.Containers, func(c *fleet.Container) bool { return eq(f.Kind, c.Kind) })
	return List[fleet.Container]{Snapshot: refOf(snap), Items: items}, nil
}

// ServiceInterfaces answers the interfaces of one service (service-not-found when there is none).
func (s *Reader) ServiceInterfaces(ctx context.Context, sel, id string) (InterfaceList, error) {
	snap, ix, err := s.resolve(ctx, sel)
	if err != nil {
		return InterfaceList{}, err
	}
	svc, err := serviceIn(ix, id)
	if err != nil {
		return InterfaceList{}, err
	}
	return InterfaceList{Service: fleet.Ref{Type: fleet.TypeService, ID: svc.ID, Version: svc.Version, Name: svc.Name},
		List: List[fleet.Interface]{Snapshot: refOf(snap), Items: filter(svc.Interfaces, func(*fleet.Interface) bool { return true })}}, nil
}

// serviceIn finds a service by its id or the id of one of its interfaces.
func serviceIn(ix *fleet.Index, id string) (*fleet.Service, error) {
	if alias, ok := ix.ServiceOfInterface(id); ok {
		id = alias
	}
	if svc, ok := ix.Service(id); ok {
		return svc, nil
	}
	return nil, notFound("service", id)
}
