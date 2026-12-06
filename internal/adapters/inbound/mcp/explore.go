package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The architecture explorer (ADR 0015): get_briefing, find_path and get_integration_options read
// through the SAME Reader methods as GET /v1/resources/{type}/{id}/briefing, GET /v1/paths and
// GET /v1/systems/{id}/integration-options. All three are L1.

type briefingInput struct {
	Type     string `json:"type" jsonschema:"the element type: system, service, container, event, command, query, message (any kind), channel, flow, journey, entity, owner (a user or a team), user, team, domain, subdomain or agent-surface"`
	ID       string `json:"id" jsonschema:"the element id, e.g. product-master for a system, a CloudEvents type for an event, <system>:<kind>:<name> for an agent surface"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type pathInput struct {
	From     string `json:"from" jsonschema:"<type>:<id> of a system, service, container, message (event, command, query) or channel, e.g. system:checkout"`
	To       string `json:"to" jsonschema:"<type>:<id> of a system, service, container, message (event, command, query) or channel, e.g. system:product-master"`
	MaxHops  int    `json:"max_hops,omitempty" jsonschema:"optional: the longest path to look for, 1 to 6 (default 4)"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type integrationInput struct {
	Provider string `json:"provider" jsonschema:"the id of the system to integrate with, e.g. product-master"`
	Consumer string `json:"consumer,omitempty" jsonschema:"optional: the id of the system that wants to integrate; the answer then says what it already uses"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

// registerExploreTools adds get_briefing, find_path and get_integration_options, each read-only,
// idempotent, closed-world, L1.
func (d Deps) registerExploreTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "get_briefing",
		Description: "Explain one element of the fleet (what is it and how does it fit): a summary in business language, its domain, " +
			"system and owners, keyed facts (events published, consumers, REST operations, agent surfaces, ...), the systems it " +
			"depends on and that depend on it with what each dependency carries (for a message its producers and consumers), how " +
			"many systems depend on it within 2 hops, its findings, the flows and journeys it appears in, the specification kinds " +
			"of its system, and follow-up questions as calls of this registry's A2A skills. Deterministic, from the snapshot only. " +
			"An unknown type is invalid-parameter; an unknown id fails with <type>-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getBriefing)
	addTool(server, &mcp.Tool{Name: "find_path",
		Description: "Find how two elements are connected: both ends resolve to their systems (a message to the system that owns " +
			"it, a channel to its owner) and up to 3 shortest paths of at most max_hops hops are answered: dependency chains first " +
			"(kind dependency: from depends on ... on to, or the reverse), and only when none exists paths through shared neighbours " +
			"with mixed directions (kind related); each hop with its direction (depends-on or depended-on-by), technologies " +
			"and the messages it carries, plus a one-paragraph summary. A domain, owner, flow or journey cannot be traced " +
			"(invalid-parameter). Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.findPath)
	addTool(server, &mcp.Tool{Name: "get_integration_options",
		Description: "How to integrate with a system: the events it publishes (each with how many other systems already consume " +
			"it), the commands and queries it offers over rest, mcp or a2a, its MCP tools and A2A skills with their authority, " +
			"and fixed recommendations; with consumer, whether that system already depends on it and on which events and " +
			"operations. An unknown provider or consumer fails with system-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getIntegrationOptions)
}

func (d Deps) getBriefing(ctx context.Context, in briefingInput) (usecases.BriefingView, error) {
	typ := strings.TrimSpace(in.Type)
	if typ == "" {
		return usecases.BriefingView{}, invalid("type", "is required")
	}
	if err := oneOf("type", typ, fleet.ExploreTypes...); err != nil {
		return usecases.BriefingView{}, err
	}
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return usecases.BriefingView{}, err
	}
	return answer(d.Reads.Briefing(ctx, sel, typ, id))(ctx)
}

func (d Deps) findPath(ctx context.Context, in pathInput) (usecases.PathsView, error) {
	sel, from, err := selectorAndID(in.Snapshot, "from", in.From)
	if err != nil {
		return usecases.PathsView{}, err
	}
	to, err := requiredArg("to", in.To)
	if err != nil {
		return usecases.PathsView{}, err
	}
	if in.MaxHops < 0 || in.MaxHops > fleet.MaxHops {
		return usecases.PathsView{}, invalid("max_hops", "must be between 1 and 6")
	}
	return answer(d.Reads.Paths(ctx, sel, from, to, in.MaxHops))(ctx)
}

func (d Deps) getIntegrationOptions(ctx context.Context, in integrationInput) (usecases.IntegrationView, error) {
	sel, provider, err := selectorAndID(in.Snapshot, "provider", in.Provider)
	if err != nil {
		return usecases.IntegrationView{}, err
	}
	consumer := strings.TrimSpace(in.Consumer)
	if err := optionalID("consumer", consumer); err != nil {
		return usecases.IntegrationView{}, err
	}
	return answer(d.Reads.IntegrationOptions(ctx, sel, provider, consumer))(ctx)
}
