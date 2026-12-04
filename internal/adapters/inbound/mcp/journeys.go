package mcp

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The journeys (ADR 0012): list_journeys and get_journey read the end-to-end stories of the
// registry, with the hand-offs between their stages proven from the flows. Both are L1, through
// the same Reader methods as GET /v1/journeys and GET /v1/journeys/{id}.

type listJourneysInput struct {
	pageArgs
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

// registerJourneyTools adds list_journeys and get_journey, each read-only, idempotent,
// closed-world, L1.
func (d Deps) registerJourneyTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "list_journeys",
		Description: "List the journeys: end-to-end business stories (\"what happens when a shopper orders\") told as ordered " +
			"stages over the flows, each with its stages and their flows, the hand-offs between adjacent stages (proven by " +
			"an event one stage publishes and the next handles, or an operation one stage calls on a provider working in the " +
			"next; else manual when a person or an agent starts the next stage; else broken) and a health summary (stages, " +
			"flows, missing flows, proven, manual and broken hand-offs). Opt-in " +
			"pagination (limit 1-500, cursor). Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listJourneys)
	addTool(server, &mcp.Tool{Name: "get_journey",
		Description: "Read one journey: actor, outcome, owners, the domains and systems it crosses, its ordered stages (the " +
			"flows each names, and the flow ids no flow of the snapshot has), every hand-off between adjacent stages with " +
			"its status (proven, manual or broken), proofs (the message, its technology event, rest, mcp or a2a, and the " +
			"system and flow on each side) and starters (the person or agent who sends a command that starts the next " +
			"stage) and its health. An unknown id fails with journey-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getJourney)
}

func (d Deps) listJourneys(ctx context.Context, in listJourneysInput) (usecases.List[fleet.Journey], error) {
	var zero usecases.List[fleet.Journey]
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return zero, err
	}
	p, err := pageRequest(in.pageArgs)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	l, err := d.Reads.ListJourneys(ctx, sel)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	page, err := usecases.PageList(l, p)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	return page, nil
}

type journeyInput struct {
	ID       string `json:"id" jsonschema:"the journey id: the file name of config/journeys/<id>.yaml, e.g. order-to-doorstep"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

func (d Deps) getJourney(ctx context.Context, in journeyInput) (fleet.Journey, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return fleet.Journey{}, err
	}
	return answer(d.Reads.GetJourney(ctx, sel, id))(ctx)
}
