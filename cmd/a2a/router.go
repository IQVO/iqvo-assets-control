package main

import (
	"net/http"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

// newRouter wraps the A2A handler so the binary is deployable behind Kubernetes probes and the Agent
// Router:
//
//   - GET /healthz                       -> 200 {"status":"ok"} (open; the probes need no credentials).
//   - GET /.well-known/agent-card.json   -> the Agent Card (the discovery contract, ADR 0010).
//   - /a2a and /                         -> the JSON-RPC handler: the chart's route rewrites
//     /api/a2a/iqvo-assets-control to /, and /a2a is the fleet's <CTX>_A2A_ENDPOINT convention.
//
// No auth middleware is ever added here (fleet decision 2026-09-11).
func newRouter(a2aHandler http.Handler, card *a2a.AgentCard) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(card))
	mux.Handle("/a2a", a2aHandler)
	mux.Handle("/", a2aHandler)
	return mux
}
