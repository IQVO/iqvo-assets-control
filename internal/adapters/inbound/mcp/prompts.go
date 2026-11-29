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

// registerPrompts adds the workflow prompt (read-only by construction: a prompt returns text).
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
