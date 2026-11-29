package http

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

var notAcceptable = problem{http.StatusNotAcceptable, "not-acceptable", "No acceptable representation"}

// specificationRoutes are the specification resources of a system (ADR 0008).
func (h *Handler) specificationRoutes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /v1/systems/{systemId}/specifications":        h.read(h.listSpecifications),
		"GET /v1/systems/{systemId}/specifications/{kind}": h.getSpecification,
	}
}

// specificationItem is one listed document with its self link.
type specificationItem struct {
	fleet.SpecificationRef
	Links specificationLinks `json:"links"`
}

type specificationLinks struct {
	Self string `json:"self"`
}

type specificationList struct {
	Snapshot usecases.SnapshotRef `json:"snapshot"`
	Items    []specificationItem  `json:"items"`
}

// listSpecifications is a JSON read: represent (ADR 0006) gives it the ETag, Cache-Control, Vary
// and 304 of every other read.
func (h *Handler) listSpecifications(r *http.Request) (any, error) {
	sel, system := snapshotParam(r), r.PathValue("systemId")
	list, err := h.svc.ListSpecifications(r.Context(), sel, system)
	if err != nil {
		return nil, err
	}
	out := specificationList{Snapshot: list.Snapshot, Items: make([]specificationItem, 0, len(list.Items))}
	for _, ref := range list.Items {
		out.Items = append(out.Items, specificationItem{SpecificationRef: ref, Links: specificationLinks{Self: selfLink(ref, list.Items, sel)}})
	}
	return out, nil
}

// selfLink addresses one listed document: its kind and source, plus its path when the system
// has several documents of that kind from that source.
func selfLink(ref fleet.SpecificationRef, all []fleet.SpecificationRef, sel string) string {
	q := url.Values{"source": {ref.Source}}
	if primary, _ := usecases.SelectSpecification(all, usecases.SpecificationQuery{Kind: ref.Kind, Source: ref.Source}); primary.Path != ref.Path {
		q.Set("path", ref.Path)
	}
	if pinned(sel) {
		q.Set("snapshot", sel)
	}
	return "/v1/systems/" + url.PathEscape(ref.System) + "/specifications/" + ref.Kind + "?" + q.Encode()
}

func pinned(sel string) bool { return sel != "" && sel != usecases.Latest }

func (h *Handler) getSpecification(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	doc, err := h.svc.GetSpecification(r.Context(), snapshotParam(r), r.PathValue("systemId"),
		usecases.SpecificationQuery{Kind: r.PathValue("kind"), Source: q.Get("source"), Path: q.Get("path")})
	if err != nil {
		h.answer(w, r, nil, err)
		return
	}
	media, ok := negotiate(r.Header.Get("Accept"), offers(doc.Ref.MediaType))
	if !ok {
		writeProblem(w, r, notAcceptable, "acceptable: "+strings.Join(offers(doc.Ref.MediaType), ", "))
		return
	}
	body, etag := doc.Content, `"`+doc.Ref.SHA256+`"`
	if media == mediaJSON && !isJSON(doc.Ref.MediaType) {
		if body, err = usecases.SpecificationJSON(doc.Content, doc.Ref.MediaType); err != nil {
			h.answer(w, r, nil, err)
			return
		}
		etag = `"` + doc.Ref.SHA256 + `+json"`
	} else {
		sum := sha256.Sum256(body)
		w.Header().Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	}
	w.Header().Set("Content-Disposition", `inline; filename="`+path.Base(doc.Ref.Path)+`"`)
	w.Header().Set("Vary", "Accept")
	contentType := media
	if media == mediaText {
		contentType = mediaText + "; charset=utf-8"
	}
	h.writeDocument(w, r, body, contentType, etag)
}

// writeDocument answers a document's bytes (not JSON-encoded, so not represent) with the shared
// validators of ADR 0006: the strong ETag (the digest of the stored bytes), cacheControl and
// notModified.
func (h *Handler) writeDocument(w http.ResponseWriter, r *http.Request, body []byte, contentType, etag string) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", cacheControl(r))
	if notModified(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		if _, err := w.Write(body); err != nil {
			h.log.WarnContext(r.Context(), "write specification", "error", err)
		}
	}
}

const (
	mediaJSON = "application/json"
	mediaYAML = "application/yaml"
	mediaText = "text/plain"
)

func isJSON(media string) bool { return strings.HasSuffix(media, "json") }

// offers are the representations of a stored document, preferred first: the stored media type,
// then generic YAML (a YAML document), JSON (converted from YAML) and plain text.
func offers(stored string) []string {
	out := []string{stored}
	if !isJSON(stored) && stored != mediaYAML {
		out = append(out, mediaYAML)
	}
	if stored != mediaJSON {
		out = append(out, mediaJSON)
	}
	return append(out, mediaText)
}

// negotiate picks the offer the Accept header rates highest (RFC 9110 proactive negotiation; the
// most specific matching range gives an offer its quality, ties keep the server's order). An
// empty header accepts the first offer.
func negotiate(accept string, offers []string) (string, bool) {
	if strings.TrimSpace(accept) == "" {
		return offers[0], true
	}
	ranges := parseAccept(accept)
	best, bestQ := "", 0.0
	for _, o := range offers {
		if q := quality(ranges, o); q > bestQ {
			best, bestQ = o, q
		}
	}
	return best, bestQ > 0
}

type mediaRange struct {
	typ, sub string
	q        float64
}

func parseAccept(accept string) []mediaRange {
	var out []mediaRange
	for _, part := range strings.Split(accept, ",") {
		fields := strings.Split(part, ";")
		typ, sub, ok := strings.Cut(strings.ToLower(strings.TrimSpace(fields[0])), "/")
		if !ok {
			continue
		}
		mr := mediaRange{typ: typ, sub: sub, q: 1}
		for _, p := range fields[1:] {
			if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok && strings.EqualFold(k, "q") {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					mr.q = f
				}
			}
		}
		out = append(out, mr)
	}
	return out
}

// quality is the q of the most specific range matching media (0 when none matches).
func quality(ranges []mediaRange, media string) float64 {
	typ, sub, _ := strings.Cut(media, "/")
	q, specificity := 0.0, -1
	for _, r := range ranges {
		s := -1
		switch {
		case r.typ == typ && r.sub == sub:
			s = 2
		case r.typ == typ && r.sub == "*":
			s = 1
		case r.typ == "*" && r.sub == "*":
			s = 0
		}
		if s > specificity {
			q, specificity = r.q, s
		}
	}
	return q
}
