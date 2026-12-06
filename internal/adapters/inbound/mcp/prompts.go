package mcp

import (
	"context"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// assessChangeSOP is the procedure the assess_change_impact prompt hands the model (Agentic Standard
// v2, AS-3): what to read, how to interpret it and what done means. It names tools but never calls
// them, and every tool it names is read-only.
const assessChangeSOP = `You are assessing what a change to TARGET would affect in the IQVO fleet, using only the MCP tools of iqvo-assets-control (the design-time architecture registry, in EventCatalog's terms). Never assume an architecture fact: read it.

Procedure:
1. If TARGET is not yet in the form <type>:<id>, call search(q = the name you were given) and pick the system, service, message or channel it names.
2. Call get_impact(target = TARGET, depth = 3): every system that depends on it, directly or transitively, with the distance, the path, the technologies (rest, event, mcp, a2a) and the relationships that prove it.
3. For a message, call find_producers(message_id) and find_consumers(message_id); for a system, get_system(id) and get_resources(type = system, id).
4. Call list_findings(system = the owning system) for drift already known around it (ORPHAN_EVENT, DANGLING_SUBSCRIPTION, UNDECLARED_DEPENDENCY, CATALOG_DRIFT, ...).

Interpretation:
- Provenance says how a relationship is known: declared (a system bundle), catalog (EventCatalog front matter), derived (AsyncAPI channel ownership), pinned (contracts/pinned.json). A relationship known only from the catalog is weaker evidence than a declared or pinned one.
- Distance 1 dependents break first; a pinned contract is a consumer that will notice a breaking change in CI.
- Every answer is one completed snapshot (named in each list answer); the registry is design-time, not runtime traffic.

Report the affected systems by distance with the technology and evidence of each, and the findings that already touch the target. Nothing in this server changes the fleet: a change is made in the owning repository, so do not promise one.

Done means: you have listed every dependent the impact analysis returned, how each depends on TARGET, and the open findings around it.`

// exploreElementSOP is the procedure the explore_element prompt hands the model (ADR 0015): brief the
// element, read its blast radius, trace it to its busiest neighbour and summarise. Every tool it names
// is read-only.
const exploreElementSOP = `You are explaining ELEMENT (an element of type KIND) of the IQVO fleet to an architect, using only the MCP tools of iqvo-assets-control (the design-time architecture registry). Every answer is computed from one completed snapshot: never assume an architecture fact, read it.

Procedure:
1. Call get_briefing(type = KIND, id = ELEMENT): the summary, domain, system and owners, the facts, what it depends on (upstream) and what depends on it (downstream) with the messages each dependency carries, its findings and the flows and journeys it appears in.
2. Call get_impact(target = KIND:ELEMENT, depth = 3) when KIND is a system, service, event, command, query or channel; else get_impact on the briefing's system: who breaks if it changes, by distance.
3. Take the top dependency of the briefing (the first downstream system, else the first upstream one) and call find_path(from = KIND:ELEMENT, to = system:<that id>) to show how they are connected hop by hop (for a domain, owner, flow or journey use the briefing's system as from, or skip this step when it has none).
4. When the architect wants to integrate, call get_integration_options(provider = the briefing's system id, consumer = their system id).

Summarise in business language: what the element is and who owns it; what it offers and what it depends on; who depends on it and how far a change reaches; the findings worth fixing first; the follow-up questions the briefing suggests. Quote ids so the architect can open them. Nothing in this server changes the fleet.

Done means: the architect knows what ELEMENT is, how it fits (upstream, downstream, the path to its top dependency) and what a change to it would affect.`

// registerPrompts adds the workflow prompts (read-only by construction: a prompt returns text).
func (d Deps) registerPrompts(server *mcp.Server) {
	server.AddPrompt(&mcp.Prompt{
		Name:        "assess_change_impact",
		Description: "Standard operating procedure for assessing what a change to a system, service, message or channel would affect: impact, producers and consumers, and the findings around it.",
		Arguments: []*mcp.PromptArgument{
			{Name: "target", Description: "the resource to change as <type>:<id>, e.g. system:inventory-storage, or a name to search for", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		target := promptValue(req.Params.Arguments["target"], "<target>")
		text := strings.NewReplacer("TARGET", target).Replace(assessChangeSOP) // one pass: a target naming TARGET is not rewritten
		return &mcp.GetPromptResult{
			Description: "How to assess the impact of a change: read the dependents, the producers and consumers, and the open findings.",
			Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
		}, nil
	})
	server.AddPrompt(&mcp.Prompt{
		Name: "explore_element",
		Description: "Standard operating procedure for explaining one element to an architect: its briefing, its blast radius, the " +
			"path to its top dependency, and a summary in business language.",
		Arguments: []*mcp.PromptArgument{
			{Name: "type", Description: "the element type, e.g. system, service, event, channel, domain or owner", Required: true},
			{Name: "id", Description: "the element id, e.g. product-master", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		kind := promptValue(req.Params.Arguments["type"], "<type>")
		id := promptValue(req.Params.Arguments["id"], "<id>")
		text := strings.NewReplacer("ELEMENT", id, "KIND", kind).Replace(exploreElementSOP)
		return &mcp.GetPromptResult{
			Description: "How to explain an element: brief it, read its impact, trace it to its top dependency and summarise.",
			Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
		}, nil
	})
}

// promptValue is a trimmed argument, or the placeholder when it is blank, too long or holds a
// control character (an untrusted value never reshapes the procedure's lines).
func promptValue(v, placeholder string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > maxArgument || strings.ContainsFunc(v, unicode.IsControl) {
		return placeholder
	}
	return v
}
