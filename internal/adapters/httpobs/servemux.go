package httpobs

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// WrapServeMux puts the standard chain (UseObservability) in front of a net/http handler that
// routes with ServeMux patterns ("GET /v1/things/{id}" or "/mcp"). Every pattern is registered
// on a chi router only so spans, metrics and the request log carry the route TEMPLATE; next
// still does the routing, so its 404, 405 and path values are unchanged.
func WrapServeMux(next http.Handler, patterns []string, serviceName string, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()
	UseObservability(r, r, serviceName, logger)
	for _, p := range patterns {
		if method, path, ok := strings.Cut(p, " "); ok {
			r.Method(method, path, next)
		} else {
			r.Handle(p, next)
		}
	}
	r.NotFound(next.ServeHTTP)
	r.MethodNotAllowed(next.ServeHTTP)
	return r
}
