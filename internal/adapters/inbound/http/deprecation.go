package http

import (
	"net/http"
	"net/url"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Deprecation (ADR 0006). The three RPC-style reads keep their exact v1 bodies until their Sunset,
// and every answer of theirs says so: Deprecation (RFC 9745, the instant they were deprecated),
// Sunset (RFC 8594, after which they may answer 410) and, when the request names a resource, a
// Link to the resource-oriented successor (rel="successor-version").
const (
	// deprecatedAt is 2026-11-29T00:00:00Z as an RFC 9745 structured-field date.
	deprecatedAt = "@1795910400"
	// sunsetAt is 2027-06-01T00:00:00Z as an HTTP-date.
	sunsetAt = "Tue, 01 Jun 2027 00:00:00 GMT"
)

// successor names the resource-oriented replacement of a deprecated request ("" when none).
type successor func(r *http.Request) string

// deprecated wraps a deprecated route with its Deprecation, Sunset and successor Link headers.
func deprecated(next http.HandlerFunc, succ successor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Deprecation", deprecatedAt)
		hd.Set("Sunset", sunsetAt)
		if s := succ(r); s != "" {
			hd.Add("Link", "<"+s+`>; rel="successor-version"`)
		}
		next(w, r)
	}
}

// withQuery appends the query parameters the successor shares with the deprecated request.
func withQuery(r *http.Request, path string, names ...string) string {
	q := url.Values{}
	for _, n := range names {
		if v := r.URL.Query().Get(n); v != "" {
			q.Set(n, v)
		}
	}
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

// impactSuccessor: /v1/impact?target=<type>:<id> -> /v1/{collection}/{id}/impact.
func impactSuccessor(r *http.Request) string {
	typ, id, ok := fleet.ParseTarget(r.URL.Query().Get("target"))
	if !ok {
		return ""
	}
	c, ok := refCollections[typ]
	if !ok || (c != usecases.CollectionSystems && c != usecases.CollectionServices && c != usecases.CollectionMessages &&
		c != usecases.CollectionChannels) {
		return ""
	}
	return withQuery(r, itemPath(r, c, id)+"/impact", "depth", "snapshot")
}

// contextMapSuccessor: /v1/context-map?system=<id> -> /v1/systems/{id}/context-map.
func contextMapSuccessor(r *http.Request) string {
	id := r.URL.Query().Get("system")
	if id == "" {
		return ""
	}
	return withQuery(r, itemPath(r, usecases.CollectionSystems, id)+"/context-map", "snapshot")
}

// resourcesSuccessor: /v1/resources/{type}/{id} -> /v1/{collection}/{id}/relationships (an actor
// has no collection, so no successor).
func resourcesSuccessor(r *http.Request) string {
	path := refPath(r, r.PathValue("type"), r.PathValue("resourceId"))
	if path == "" {
		return ""
	}
	return withQuery(r, path+"/relationships", "snapshot")
}
