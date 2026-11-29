// Package mcp is iqvo-assets-control's inbound Model Context Protocol adapter: a second driving
// adapter over the SAME use cases the REST adapter serves (usecases.Reader for every read,
// usecases.SnapshotRequester for the one write), built on the official MCP Go SDK and served over
// Streamable HTTP only, stateless.
//
// Every REST read has a tool (ADR 0007), each read-only, authority L1, from a completed snapshot (the
// latest by default). The ONE write is request_snapshot_refresh (authority L3): it queues an import
// exactly like POST /v1/snapshots. Pushing a bundle stays on REST; governance_test.go and
// internal/architecture fail the build on any second write. The package depends on the application
// and domain layers only (never an outbound adapter, the REST adapter or cmd), and nothing but cmd/mcp
// imports it (TestMCPAdapterDependencyRule). There is no auth of any kind (fleet decision 2026-09-11):
// the in-cluster ClusterIP boundary is the access control.
package mcp

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverName identifies this server in the MCP handshake (serverInfo.name).
const serverName = "iqvo-assets-control-mcp"

// instructions is what an MCP client is told about this server.
const instructions = "iqvo-assets-control: the design-time architecture registry of the IQVO fleet in EventCatalog's " +
	"terms (domains, systems, services, messages, channels, flows), with provenance on every relationship, drift " +
	"findings and impact analysis. Every read tool is read-only (authority L1) and reads one completed snapshot: the " +
	"latest unless `snapshot` names another; lists page with limit + cursor. Start with search or list_systems, then " +
	"get_system, get_message, find_producers / find_consumers, get_resources and get_impact; list_resources, " +
	"get_resource and list_related reach every collection and sub-collection. The one write is " +
	"request_snapshot_refresh (authority L3): it queues a fresh import and never changes a completed snapshot."

// Deps is everything the MCP surface needs, injected by the composition root.
type Deps struct {
	// Reads is the read side (*usecases.Reader implements it).
	Reads Reads
	// Refresh is the one write, request_snapshot_refresh (*usecases.SnapshotRequester implements it);
	// nil answers that tool with internal-error.
	Refresh Refresher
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
