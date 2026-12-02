package mcp

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The agent registry (ADR 0010): find_capability and list_agent_surfaces read the MCP tools and A2A
// skills the release bundles declare, with the authority each declares. Both are L1: they inform,
// they change nothing, and they never fetch a live card.

type findCapabilityInput struct {
	Q            string `json:"q" jsonschema:"what you need done, as words or a sentence, e.g. reschedule a dock appointment; matched against tool and skill names, descriptions, tags and the owning context"`
	Kind         string `json:"kind,omitempty" jsonschema:"optional: mcp-tool or a2a-skill"`
	MaxAuthority string `json:"max_authority,omitempty" jsonschema:"optional: the most powerful authority level you accept: L1 (read), L2 (recommend), L3 (write on human approval) or L4; a surface that declares no level is left out"`
	Limit        int    `json:"limit,omitempty" jsonschema:"optional: how many matches to answer, 1 to 100 (default 20); total always counts every match"`
	Snapshot     string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type listAgentSurfacesInput struct {
	Context   string `json:"context,omitempty" jsonschema:"optional: only the surfaces of this bounded context (a system id), e.g. dock-scheduling"`
	Kind      string `json:"kind,omitempty" jsonschema:"optional: mcp-tool or a2a-skill"`
	Authority string `json:"authority,omitempty" jsonschema:"optional: only the surfaces that declare exactly this level: L1, L2, L3, L4 or unknown (declares none)"`
	pageArgs
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

// registerAgentSurfaceTools adds find_capability and list_agent_surfaces, each read-only,
// idempotent, closed-world, L1.
func (d Deps) registerAgentSurfaceTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "find_capability",
		Description: "Find which agent can do something: the MCP tools and A2A skills of the fleet's release bundles whose name, " +
			"description, tags or owning context match q, best first (deterministic: the same question always ranks the same way), " +
			"each with its kind, the authority level it declares (L1 read, L2 recommend, L3 write on human approval, unknown when it " +
			"declares none), the owning system, the release and the endpoint its card declares. Optional kind and max_authority " +
			"filters. Read from the imported bundles only; no live agent is called. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.findCapability)
	addTool(server, &mcp.Tool{Name: "list_agent_surfaces",
		Description: "List the agent surfaces of the registry: every MCP tool and A2A skill the release bundles declare, with its authority " +
			"level, release and declared endpoint. Filters: context (a system id), kind (mcp-tool or a2a-skill), authority (L1 to L4 or " +
			"unknown) and opt-in pagination (limit 1-500, cursor). An unknown context fails with system-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listAgentSurfaces)
}

func (d Deps) findCapability(ctx context.Context, in findCapabilityInput) (usecases.CapabilityMatches, error) {
	var zero usecases.CapabilityMatches
	sel, q, err := selectorAndID(in.Snapshot, "q", in.Q)
	if err != nil {
		return zero, err
	}
	return answer(d.Reads.FindCapability(ctx, sel, usecases.CapabilityQuery{Q: q, Kind: strings.TrimSpace(in.Kind),
		MaxAuthority: strings.TrimSpace(in.MaxAuthority), Limit: in.Limit}))(ctx)
}

func (d Deps) listAgentSurfaces(ctx context.Context, in listAgentSurfacesInput) (usecases.List[fleet.AgentSurface], error) {
	var zero usecases.List[fleet.AgentSurface]
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return zero, err
	}
	f := usecases.SurfaceFilter{System: strings.TrimSpace(in.Context), Kind: strings.TrimSpace(in.Kind), Authority: strings.TrimSpace(in.Authority)}
	if err := optionalID("context", f.System); err != nil {
		return zero, err
	}
	p, err := pageRequest(in.pageArgs)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	if f.System != "" { // an unknown context is a not-found, never an empty list
		if _, err := d.Reads.GetSystem(ctx, sel, f.System); err != nil {
			return zero, mapError(ctx, err)
		}
	}
	l, err := d.Reads.ListAgentSurfaces(ctx, sel, f)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	page, err := usecases.PageList(l, p)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	return page, nil
}
