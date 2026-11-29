package http

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// HTTP caching (ADR 0006). A completed snapshot never changes, so every GET representation carries
// a strong ETag (the SHA-256 of the exact body bytes; every snapshot-scoped body names its snapshot,
// so two snapshots never share a list's tag) and If-None-Match answers 304 without a body. A read
// pinned with ?snapshot=<id> is immutable for a year; a read of `latest` (and the snapshot history,
// whose statuses move) must revalidate. Vary: Accept keeps a cache from mixing representations.
const (
	cacheImmutable = "public, max-age=31536000, immutable"
	cacheRevalid   = "no-cache"
)

// nexter is a representation with a next page.
type nexter interface{ nextLink() string }

// cacheControl is the Cache-Control of a successful GET.
func cacheControl(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/v1/snapshots") {
		return cacheRevalid
	}
	if sel := r.URL.Query().Get("snapshot"); sel != "" && sel != usecases.Latest {
		return cacheImmutable
	}
	return cacheRevalid
}

// etagOf is the strong entity tag of a body.
func etagOf(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// notModified evaluates If-None-Match (weak comparison, RFC 9110 13.1.2) against the tag.
func notModified(ifNoneMatch, etag string) bool {
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}

// represent writes a GET representation with its validators, or 304 when the client holds it.
func (h *Handler) represent(w http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		h.log.ErrorContext(r.Context(), "encode response", "route", logSafe(r.Pattern), "error", err)
		writeProblem(w, r, internalError, "")
		return
	}
	body = append(body, '\n')
	etag := etagOf(body)
	hd := w.Header()
	hd.Set("ETag", etag)
	hd.Set("Cache-Control", cacheControl(r))
	hd.Set("Vary", "Accept")
	if n, ok := v.(nexter); ok && n.nextLink() != "" {
		hd.Add("Link", "<"+n.nextLink()+`>; rel="next"`)
	}
	if notModified(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hd.Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// boundedInt reads an optional integer query parameter: absent is 0; present, it must be an
// integer within [lo, hi] (strict validation: a bad value is a 400, never a default).
func boundedInt(r *http.Request, name string, lo, hi int) (int, error) {
	if !r.URL.Query().Has(name) {
		return 0, nil
	}
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || n < lo || n > hi {
		return 0, &usecases.InvalidParameterError{Name: name, Reason: "must be an integer between " + itoa(lo) + " and " + itoa(hi)}
	}
	return n, nil
}

// pageRequest reads limit and cursor.
func pageRequest(r *http.Request) (usecases.PageRequest, error) {
	limit, err := boundedInt(r, "limit", 1, usecases.MaxPageLimit)
	if err != nil {
		return usecases.PageRequest{}, err
	}
	return usecases.NewPageRequest(limit, r.URL.Query().Get("cursor"))
}

func itoa(n int) string { return strconv.Itoa(n) }
