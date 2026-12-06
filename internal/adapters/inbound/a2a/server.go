// Package a2a is iqvo-assets-control's inbound Agent2Agent adapter (ADR 0010): the estate's agent
// registry answers other agents over A2A, a READ-ONLY third driving adapter over the SAME use cases the
// REST and MCP adapters read through. It is built on the official A2A Go SDK (a2aproject/a2a-go v2) and
// speaks JSON-RPC 2.0 over HTTP, with the Agent Card at the well-known path.
//
// A2A is the DELEGATION channel between agents: another agent asks "who can do this, at what
// authority" or "what would a change affect" and this agent answers from the imported snapshot. It is
// not a data-sync channel, and it changes nothing: the charter is read-only, so Deps holds no write
// use case (the MCP surface's one write, request_snapshot_refresh, is not a skill here), no publisher
// and no import queue, and cmd/a2a opens a READ ONLY database pool.
//
// Like the MCP adapter this package depends inward on the application layer and the domain only, never
// on an outbound adapter, and nothing but cmd/a2a imports it (TestA2AAdapterDependencyRule). There is
// no auth of any kind (fleet decision 2026-09-11; TestNoAuthMiddlewareReintroduced).
package a2a

import (
	"context"
	"iter"
	"net/http"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// contentTypeJSON is the structured content mode this agent accepts and emits.
const contentTypeJSON = "application/json"

// Config carries the deployment-specific identity of this agent: the absolute URL clients use to reach
// its JSON-RPC endpoint (advertised on the Agent Card) and the card version. It is supplied by the
// composition root from A2A_AGENT_URL.
type Config struct {
	AgentURL string
	Version  string
}

// Reads is the read side the adapter is built over (*usecases.Reader implements it): exactly the reads
// the six skills need, the SAME use cases as the MCP tools find_capability, get_impact, get_briefing,
// find_path, get_integration_options and search.
type Reads interface {
	FindCapability(ctx context.Context, snapshot string, q usecases.CapabilityQuery) (usecases.CapabilityMatches, error)
	Impact(ctx context.Context, snapshot, target string, depth int) (usecases.ImpactView, error)
	Briefing(ctx context.Context, snapshot, typ, id string) (usecases.BriefingView, error)
	Paths(ctx context.Context, snapshot, from, to string, maxHops int) (usecases.PathsView, error)
	IntegrationOptions(ctx context.Context, snapshot, provider, consumer string) (usecases.IntegrationView, error)
	Search(ctx context.Context, snapshot, q string) (usecases.List[fleet.SearchHit], error)
}

// Deps is everything the A2A skills need, injected by the composition root. It holds no write use case.
type Deps struct {
	Reads Reads
}

// Card builds this agent's Agent Card (ADR 0010, 0015). The surface is six curated, goal-shaped skills,
// not one skill per endpoint: find_capability answers "which agent or tool can do X, at what authority,
// behind which address", assess_change_impact "what would a change to X affect", explain_element "what
// is X and how does it fit", trace_connection "how is A connected to B", plan_integration "how do I
// integrate with B" and search_catalog "what already exists". All are L1 reads derived from what the
// MCP surface already offers (find_capability, get_impact, get_briefing, find_path,
// get_integration_options, search). The card declares no security schemes on purpose: this surface is
// unauthenticated by the same fleet-wide decision as REST and MCP.
func Card(cfg Config) *a2a.AgentCard {
	return &a2a.AgentCard{
		Name: "iqvo-assets-control",
		Description: "Agent registry and design-time architecture registry of the IQVO fleet, read-only: answers which agent or tool " +
			"can do something and at what authority level (L1 read, L2 recommend, L3 write on human approval) behind which declared " +
			"address, what a change to a system, service, message or channel would affect, what an element is and how it fits, how " +
			"two elements are connected, how to integrate with a system and what already exists, from the latest completed import " +
			"of the release bundles. Every answer is computed from the snapshot (no language model, no runtime traffic). It never " +
			"changes the fleet or the registry and never calls a live agent.",
		Version: cfg.Version,
		Provider: &a2a.AgentProvider{
			Org: "IQVO",
			URL: "https://github.com/IQVO/iqvo-assets-control",
		},
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface(cfg.AgentURL, a2a.TransportProtocolJSONRPC),
		},
		DefaultInputModes:  []string{contentTypeJSON, "text/plain"},
		DefaultOutputModes: []string{contentTypeJSON, "text/plain"},
		Capabilities:       a2a.AgentCapabilities{Streaming: false},
		Skills:             append(registrySkills(), explorerSkills()...),
	}
}

// registrySkills are the agent-registry skills of ADR 0010: find_capability and assess_change_impact.
func registrySkills() []a2a.AgentSkill {
	return []a2a.AgentSkill{
		{
			ID:   skillFindCapability,
			Name: "Find which agent can do something",
			Description: "Read: the MCP tools and A2A skills of the fleet's release bundles that match q (words or a sentence, matched " +
				"against names, descriptions, tags and the owning context), best first and always in the same order for the same " +
				"question, each with its kind, the authority level it declares (L1, L2, L3, L4 or unknown), the owning system, " +
				"the release and the endpoint its card declares. kind (mcp-tool or a2a-skill), maxAuthority (the most powerful level " +
				"you accept; a surface that declares none is left out) and limit (1 to 100, default 20) are optional; total counts every " +
				"match. Persists nothing and calls no live agent.",
			Tags:       []string{"registry", "capability", "read", "authority:L1"},
			InputModes: []string{contentTypeJSON},
			Examples: []string{
				`{"skill":"find_capability","arguments":{"q":"reschedule a dock appointment","maxAuthority":"L3"}}`,
			},
		},
		{
			ID:   skillAssessChangeImpact,
			Name: "Assess what a change would affect",
			Description: "Read: the systems that depend on target (<type>:<id> of a system, service, event, command, query or channel, e.g. " +
				"system:product-master), directly or transitively up to depth hops (1 to 6, default 3), each with its distance, the path, " +
				"the technologies (rest, event, mcp, a2a) and the relationships that prove it. The registry is design-time: nothing " +
				"is changed and no runtime traffic is read.",
			Tags:       []string{"registry", "impact", "read", "authority:L1"},
			InputModes: []string{contentTypeJSON},
			Examples: []string{
				`{"skill":"assess_change_impact","arguments":{"target":"system:product-master","depth":3}}`,
			},
		},
	}
}

// explorerSkills are the architecture explorer skills of ADR 0015: explain_element, trace_connection,
// plan_integration and search_catalog.
func explorerSkills() []a2a.AgentSkill {
	return []a2a.AgentSkill{
		{
			ID:   skillExplainElement,
			Name: "Explain what an element is and how it fits",
			Description: "Read: a briefing of target (<type>:<id> of a system, service, container, event, command, query, message, channel, " +
				"flow, journey, entity, owner, domain or agent-surface): a summary in business language, its domain, system and " +
				"owners, keyed facts, the systems it depends on and that depend on it with the messages each dependency carries " +
				"(for a message its producers and consumers), how many systems depend on it within 2 hops, its findings, the flows " +
				"and journeys it appears in, the specification kinds of its system, and follow-up questions as calls of this agent's " +
				"skills. Deterministic: computed from the snapshot, no language model.",
			Tags:       []string{"registry", "briefing", "explore", "read", "authority:L1"},
			InputModes: []string{contentTypeJSON},
			Examples:   []string{`{"skill":"explain_element","arguments":{"target":"system:product-master"}}`},
		},
		{
			ID:   skillTraceConnection,
			Name: "Trace how two elements are connected",
			Description: "Read: how from is connected to to (each <type>:<id> of a system, service, container, message or channel): both " +
				"resolve to their systems and up to 3 shortest paths (at most maxHops hops, 1 to 6, default 4) are answered hop by hop: " +
				"dependency chains first (kind dependency), paths through shared neighbours with mixed directions only when no chain " +
				"exists (kind related); each hop with its direction (depends-on or depended-on-by), technologies and the messages " +
				"it carries, plus a summary.",
			Tags:       []string{"registry", "paths", "explore", "read", "authority:L1"},
			InputModes: []string{contentTypeJSON},
			Examples:   []string{`{"skill":"trace_connection","arguments":{"from":"system:checkout","to":"system:product-master"}}`},
		},
		{
			ID:   skillPlanIntegration,
			Name: "Plan an integration with a system",
			Description: "Read: how to integrate with provider (a system id): the events it publishes and how many systems already consume each, " +
				"the commands and queries it offers over rest, mcp or a2a, its MCP tools and A2A skills with their authority, and " +
				"fixed recommendations; with consumer (a system id), whether it already depends on the provider and on what.",
			Tags:       []string{"registry", "integration", "explore", "read", "authority:L1"},
			InputModes: []string{contentTypeJSON},
			Examples:   []string{`{"skill":"plan_integration","arguments":{"provider":"product-master","consumer":"checkout"}}`},
		},
		{
			ID:   skillSearchCatalog,
			Name: "Search the architecture catalog",
			Description: "Read: the domains, systems, services, containers, messages, channels, flows, journeys and owners whose id or name " +
				"contains q, exact matches first; type (one of those, message for any message kind, owner for a user or team) " +
				"filters them and limit (1 to 50, default 10) bounds the answer.",
			Tags:       []string{"registry", "search", "explore", "read", "authority:L1"},
			InputModes: []string{contentTypeJSON},
			Examples:   []string{`{"skill":"search_catalog","arguments":{"q":"product","type":"event","limit":5}}`},
		},
	}
}

// NewExecutor returns the AgentExecutor that maps an incoming message to a skill and answers with a
// single agent Message (a message-only agent in A2A terms): every skill is a request/response read, so
// there is no long-running Task lifecycle to track. The response carries the caller's contextId (and
// taskId when the client referenced one) so a delegating saga can group its interactions.
func NewExecutor(deps Deps) a2asrv.AgentExecutor {
	return a2asrv.AgentExecutorFunc(func(ctx context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			yield(answer(ctx, deps, ec), nil)
		}
	})
}

// Handler wires the executor into the transport-agnostic A2A request handler and wraps it in the
// JSON-RPC 2.0 HTTP handler, the only transport this agent ships.
func Handler(executor a2asrv.AgentExecutor) http.Handler {
	return a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(executor))
}
