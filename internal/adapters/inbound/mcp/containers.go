package mcp

import (
	"context"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The containers of the services (ADR 0009): list_containers and get_container, the twins of
// GET /v1/containers and GET /v1/containers/{id}.

type listContainersInput struct {
	System   string `json:"system,omitempty" jsonschema:"optional: only the containers of this system id, e.g. facility-layout"`
	Service  string `json:"service,omitempty" jsonschema:"optional: only the containers of this service id (or of the service an interface id belongs to)"`
	Kind     string `json:"kind,omitempty" jsonschema:"optional: application, worker, frontend, agent, database or cache"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type containerInput struct {
	ID       string `json:"id" jsonschema:"the container id, e.g. facility-layout-projector"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

func (d Deps) listContainers(ctx context.Context, in listContainersInput) (usecases.List[fleet.Container], error) {
	var zero usecases.List[fleet.Container]
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return zero, err
	}
	f := usecases.ContainerFilter{System: strings.TrimSpace(in.System), Service: strings.TrimSpace(in.Service), Kind: strings.TrimSpace(in.Kind)}
	for name, v := range map[string]string{"system": f.System, "service": f.Service} {
		if err := optionalID(name, v); err != nil {
			return zero, err
		}
	}
	return answer(d.Reads.ListContainers(ctx, sel, f))(ctx)
}

func (d Deps) getContainer(ctx context.Context, in containerInput) (fleet.Container, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return fleet.Container{}, err
	}
	return answer(d.Reads.GetContainer(ctx, sel, id))(ctx)
}
