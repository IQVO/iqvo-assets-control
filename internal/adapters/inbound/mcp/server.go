// Package mcp is iqvo-assets-control's inbound Model Context Protocol adapter: a second driving
// adapter over the SAME read use cases the REST adapter serves (usecases.Reader), built on the
// official MCP Go SDK and served over Streamable HTTP only, stateless.
//
// The surface is READ-ONLY (plan section 6, every tool authority L1, readOnlyHint true): it answers
// what the design-time registry knows about the fleet, from a completed snapshot (the latest by
// default). Requesting an import and pushing a bundle stay on REST, where the Idempotency-Key and
// the import queue live; governance_test.go fails the build on a write-verb tool name. The package
// depends on the application and domain layers only (never an outbound adapter, the REST adapter
// or cmd), and nothing but cmd/mcp imports it (TestMCPAdapterDependencyRule). There is no auth of
// any kind (fleet decision 2026-09-11): the in-cluster ClusterIP boundary is the access control.
package mcp

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverName identifies this server in the MCP handshake (serverInfo.name).
const serverName = "iqvo-assets-control-mcp"

// instructions is what an MCP client is told about this server.
const instructions = "iqvo-assets-control (read-only): the design-time architecture registry of the IQVO fleet in " +
	"EventCatalog's terms (domains, systems, services, messages, channels, flows), with provenance on every " +
	"relationship, drift findings and impact analysis. Every tool is read-only (authority L1) and reads one completed " +
	"snapshot: the latest unless `snapshot` names another. Start with search or list_systems, then get_system, " +
	"get_message, find_producers / find_consumers, get_resources and get_impact."

// Deps is everything the MCP surface needs, injected by the composition root.
type Deps struct {
	// Reads is the read side (*usecases.Reader implements it).
	Reads Reads
	// Version is MCP_SERVER_VERSION: serverInfo.version and the server card's version (MC-5).
	Version string
}

// NewServer builds the MCP server with every tool, resource and prompt registered.
func NewServer(deps Deps) *mcp.Server {
	server := mcp.NewServer(
		&mcp.Implementation{Name: serverName, Version: deps.Version},
		&mcp.ServerOptions{Instructions: instructions},
	)
	deps.registerTools(server)
	deps.registerResources(server)
	deps.registerPrompts(server)
	return server
}

// Handler returns the Streamable HTTP handler. Stateless (Agentic Standard v2, AS-4): no
// Mcp-Session-Id is issued, so a sessionless tools/list or tools/call works and legacy initialize
// clients keep working; nothing relies on cross-call session state.
func Handler(server *mcp.Server) http.Handler {
	return mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true},
	)
}
