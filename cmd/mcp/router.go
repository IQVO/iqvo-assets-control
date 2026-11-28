package main

import (
	"net/http"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
)

// newRouter wraps the MCP handler so the binary is deployable behind Kubernetes probes and the
// Agent Router:
//
//   - GET /healthz                      -> 200 {"status":"ok"} (open; the probes need no credentials).
//   - GET /.well-known/mcp-server-card  -> the MCP Server Card (MC-1), version = MCP_SERVER_VERSION.
//   - /mcp and /                        -> the MCP Streamable HTTP handler: the chart's route rewrites
//     /api/mcp/iqvo-assets-control to /mcp, the fleet's canonical endpoint.
//
// No auth middleware is ever added here (fleet decision 2026-09-11).
func newRouter(mcpHandler http.Handler, version string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.Handle("GET "+inboundmcp.CardPath, inboundmcp.CardHandler(version))
	mux.Handle("/mcp", mcpHandler)
	mux.Handle("/", mcpHandler)
	return mux
}
