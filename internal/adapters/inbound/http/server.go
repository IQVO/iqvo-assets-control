// Package http is the REST inbound adapter (apis/openapi.yaml): net/http ServeMux routes, query
// parsing, RFC 9457 problem+json errors. Unauthenticated like every fleet REST endpoint; CORS is
// added by Kong.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/bundle"
)

const problemBaseURI = "https://errors.iqvo-assets-control.iqvo.dev/"

type problem struct {
	status int
	code   string
	title  string
}

var (
	badRequest          = problem{http.StatusBadRequest, "bad-request", "Malformed request"}
	invalidParameter    = problem{http.StatusBadRequest, "invalid-parameter", "Parameter is invalid"}
	keyInvalid          = problem{http.StatusBadRequest, "idempotency-key-invalid", "Idempotency-Key header is invalid"}
	snapshotNotFound    = problem{http.StatusNotFound, "snapshot-not-found", "Snapshot not found"}
	routeNotFound       = problem{http.StatusNotFound, "not-found", "No such resource"}
	snapshotNotComplete = problem{http.StatusConflict, "snapshot-not-completed", "The snapshot is not completed"}
	versionExists       = problem{http.StatusConflict, "bundle-version-exists", "The bundle version is stored with another content"}
	keyReused           = problem{http.StatusConflict, "idempotency-key-reused", "Idempotency-Key was already used with a different request"}
	invalidBundle       = problem{http.StatusUnprocessableEntity, "invalid-bundle", "The bundle is invalid"}
	internalError       = problem{http.StatusInternalServerError, "internal-error", "Internal server error"}
	unavailable         = problem{http.StatusServiceUnavailable, "dependency-unavailable", "A runtime dependency is unavailable"}
)

type problemBody struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail,omitempty"`
	Instance  string `json:"instance,omitempty"`
	Parameter string `json:"parameter,omitempty"`
}

func writeProblem(w http.ResponseWriter, r *http.Request, p problem, detail string) {
	writeProblemOn(w, r, p, detail, "")
}

// writeProblemOn writes a problem; parameter names the query or path parameter an
// invalid-parameter problem is about (ADR 0006).
func writeProblemOn(w http.ResponseWriter, r *http.Request, p problem, detail, parameter string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.status)
	_ = json.NewEncoder(w).Encode(problemBody{Type: problemBaseURI + p.code, Title: p.title, Status: p.status, Code: p.code,
		Detail: detail, Instance: r.URL.Path, Parameter: parameter})
}

// problemFor maps a use-case error to its problem and detail.
func problemFor(err error) (problem, string) {
	var nf *usecases.NotFoundError
	var ip *usecases.InvalidParameterError
	switch {
	case errors.Is(err, usecases.ErrSnapshotNotFound):
		return snapshotNotFound, "no completed snapshot matches the request; request an import with POST /v1/snapshots"
	case errors.As(err, &nf):
		code := strings.ReplaceAll(nf.Resource, " ", "-") + "-not-found"
		return problem{http.StatusNotFound, code, "Resource not found"}, err.Error()
	case errors.As(err, &ip):
		return invalidParameter, err.Error()
	case errors.Is(err, usecases.ErrSnapshotNotCompleted):
		return snapshotNotComplete, err.Error()
	case errors.Is(err, usecases.ErrBundleVersionExists):
		return versionExists, "a bundle version is immutable (standard E-2): push a new version"
	case errors.Is(err, usecases.ErrIdempotencyKeyReused):
		return keyReused, err.Error()
	case errors.Is(err, bundle.ErrInvalid):
		return invalidBundle, err.Error()
	}
	return internalError, ""
}

// Pinger checks a runtime dependency (the database) for /readyz.
type Pinger func(ctx context.Context) error

// Handler serves the REST API.
type Handler struct {
	svc  *usecases.Service
	ping Pinger
	log  *slog.Logger
	mux  *http.ServeMux
	// patterns are the registered routes, the observability chain's route templates.
	patterns []string
}

// Patterns are the ServeMux patterns of every route.
func (h *Handler) Patterns() []string { return slices.Clone(h.patterns) }

// NewHandler builds the handler with every route of apis/openapi.yaml.
func NewHandler(svc *usecases.Service, ping Pinger, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	h := &Handler{svc: svc, ping: ping, log: log, mux: http.NewServeMux()}
	routes := map[string]http.HandlerFunc{
		"GET /healthz":                          h.health,
		"GET /readyz":                           h.ready,
		"GET /v1/snapshots":                     h.read(h.listSnapshots),
		"POST /v1/snapshots":                    h.requestSnapshot,
		"GET /v1/snapshots/{snapshotId}":        h.read(h.getSnapshot),
		"GET /v1/snapshots/{snapshotId}/diff":   h.read(h.diffSnapshot),
		"POST /v1/system-bundles":               h.pushBundle,
		"GET /v1/resources/{type}/{resourceId}": deprecated(h.read(h.resources), resourcesSuccessor),
		"GET /v1/graph":                         h.read(h.graph),
		"GET /v1/context-map":                   deprecated(h.read(h.contextMap), contextMapSuccessor),
		"GET /v1/impact":                        deprecated(h.read(h.impact), impactSuccessor),
		"GET /v1/search":                        h.read(h.search),
	}
	maps.Copy(routes, h.collectionRoutes())
	maps.Copy(routes, h.subresourceRoutes())
	maps.Copy(routes, h.specificationRoutes())
	maps.Copy(routes, h.containerRoutes())
	maps.Copy(routes, h.agentSurfaceRoutes())
	maps.Copy(routes, h.decisionRoutes())
	maps.Copy(routes, h.journeyRoutes())
	maps.Copy(routes, h.exploreRoutes())
	h.withMovedInterfaces(routes)
	for pattern, fn := range routes {
		h.mux.HandleFunc(pattern, fn)
		h.patterns = append(h.patterns, pattern)
	}
	h.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { writeProblem(w, r, routeNotFound, "") })
	return h
}

// logSafe strips CR and LF from a request value before it is logged, so a client cannot forge
// log lines (CWE-117); the matched route pattern is logged next to it.
func logSafe(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(v, "\n", ""), "\r", "")
}

// ServeHTTP serves a request; a panic answers 500 instead of dropping the connection.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if rec := recover(); rec != nil {
			h.log.ErrorContext(r.Context(), "panic serving request", "route", logSafe(r.Pattern), "path", logSafe(r.URL.Path),
				"panic", rec)
			writeProblem(w, r, internalError, "")
		}
	}()
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.log.Error("encode response", "error", err)
	}
}

// answer writes v, or the problem of err.
func (h *Handler) answer(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		p, detail := problemFor(err)
		if p.status >= http.StatusInternalServerError {
			h.log.ErrorContext(r.Context(), "request failed", "route", logSafe(r.Pattern), "path", logSafe(r.URL.Path),
				"error", err)
		}
		var ip *usecases.InvalidParameterError
		param := ""
		if errors.As(err, &ip) {
			param = ip.Name
		}
		writeProblemOn(w, r, p, detail, param)
		return
	}
	h.writeJSON(w, http.StatusOK, v)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	h.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	if err := h.ping(r.Context()); err != nil {
		h.log.WarnContext(r.Context(), "not ready", "error", err)
		writeProblem(w, r, unavailable, "the database does not answer")
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
