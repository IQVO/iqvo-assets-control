package http

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0016: the decision records (the `docs/adr` of every repository), read-only like every
// collection, and their Markdown text.

var decisionSelf = byID(usecases.CollectionDecisions, func(x *fleet.Decision) string { return x.ID })

func decisionFilter(r *http.Request) usecases.DecisionFilter {
	return usecases.DecisionFilter{System: q(r, "system"), Collection: q(r, "collection"), Scope: q(r, "scope"), Status: q(r, "status"), Q: q(r, "q")}
}

// decisionRoutes are the routes of the decision records.
func (h *Handler) decisionRoutes() map[string]http.HandlerFunc {
	svc := h.svc
	return map[string]http.HandlerFunc{
		"GET /v1/decisions": listRoute(h, func(r *http.Request) (usecases.List[fleet.Decision], error) {
			return svc.ListDecisions(r.Context(), snapshotParam(r), decisionFilter(r))
		}, decisionSelf),
		"GET /v1/decisions/{decisionId}": h.read(func(r *http.Request) (any, error) {
			return svc.GetDecision(r.Context(), snapshotParam(r), r.PathValue("decisionId"))
		}),
		"GET /v1/decisions/{decisionId}/text": h.getDecisionText,
	}
}

// getDecisionText answers the record's Markdown byte for byte, with the validators of ADR 0006:
// the strong ETag is the digest of the stored bytes.
func (h *Handler) getDecisionText(w http.ResponseWriter, r *http.Request) {
	doc, err := h.svc.GetDecisionText(r.Context(), snapshotParam(r), r.PathValue("decisionId"))
	if err != nil {
		h.answer(w, r, nil, err)
		return
	}
	media, ok := negotiate(r.Header.Get("Accept"), []string{fleet.DecisionMediaType, mediaText})
	if !ok {
		writeProblem(w, r, notAcceptable, "acceptable: "+fleet.DecisionMediaType+", "+mediaText)
		return
	}
	sum := sha256.Sum256(doc.Content)
	w.Header().Set("Repr-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(sum[:])+":")
	w.Header().Set("Vary", "Accept")
	h.writeDocument(w, r, doc.Content, media+"; charset=utf-8", `"`+doc.Decision.SHA256+`"`)
}
