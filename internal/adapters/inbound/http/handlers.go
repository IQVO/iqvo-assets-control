package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

const maxBundleBody = 20 << 20

func snapshotParam(r *http.Request) string { return r.URL.Query().Get("snapshot") }

// csv splits a comma-separated query parameter, dropping empty items.
func csv(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		for _, item := range strings.Split(v, ",") {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	}
	return out
}

func intParam(r *http.Request, name string) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, &usecases.InvalidParameterError{Name: name, Reason: "must be an integer"}
	}
	return n, nil
}

// idempotencyKey reads the optional Idempotency-Key header (1-128 printable ASCII characters).
func idempotencyKey(r *http.Request) (string, bool) {
	k := r.Header.Get("Idempotency-Key")
	if len(k) > 128 {
		return "", false
	}
	for _, c := range k {
		if c < 0x20 || c > 0x7e {
			return "", false
		}
	}
	return k, true
}

func replayed(w http.ResponseWriter, yes bool) {
	if yes {
		w.Header().Set("Idempotency-Replayed", "true")
	}
}

func (h *Handler) listSnapshots(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListSnapshots(r.Context())
	h.answer(w, r, map[string]any{"items": items}, err)
}

func (h *Handler) requestSnapshot(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(r)
	if !ok {
		writeProblem(w, r, keyInvalid, "1-128 printable ASCII characters")
		return
	}
	snap, again, err := h.svc.RequestImport(r.Context(), key)
	if err != nil {
		h.answer(w, r, nil, err)
		return
	}
	replayed(w, again)
	w.Header().Set("Location", "snapshots/"+snap.ID)
	h.writeJSON(w, http.StatusAccepted, snap)
}

func (h *Handler) getSnapshot(w http.ResponseWriter, r *http.Request) {
	snap, err := h.svc.GetSnapshot(r.Context(), r.PathValue("snapshotId"))
	h.answer(w, r, snap, err)
}

func (h *Handler) diffSnapshot(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.Diff(r.Context(), r.PathValue("snapshotId"), r.URL.Query().Get("against"))
	h.answer(w, r, d, err)
}

type bundleRequest struct {
	Application string            `json:"application"`
	Version     string            `json:"version"`
	Files       map[string]string `json:"files"`
}

func (h *Handler) pushBundle(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(r)
	if !ok {
		writeProblem(w, r, keyInvalid, "1-128 printable ASCII characters")
		return
	}
	var req bundleRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBundleBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeProblem(w, r, badRequest, "the body is not a bundle request: "+err.Error())
		return
	}
	receipt, again, err := h.svc.PushBundle(r.Context(), req.Application, req.Version, req.Files, key)
	if err != nil {
		h.answer(w, r, nil, err)
		return
	}
	replayed(w, again)
	h.writeJSON(w, http.StatusCreated, receipt)
}

func (h *Handler) listDomains(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.ListDomains(r.Context(), snapshotParam(r))
	h.answer(w, r, l, err)
}

func (h *Handler) getDomain(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.GetDomain(r.Context(), snapshotParam(r), r.PathValue("domainId"))
	h.answer(w, r, d, err)
}

func (h *Handler) listApplications(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := h.svc.ListApplications(r.Context(), snapshotParam(r),
		usecases.ApplicationFilter{Domain: q.Get("domain"), Kind: q.Get("kind"), Q: q.Get("q")})
	h.answer(w, r, l, err)
}

func (h *Handler) getApplication(w http.ResponseWriter, r *http.Request) {
	a, err := h.svc.GetApplication(r.Context(), snapshotParam(r), r.PathValue("applicationId"))
	h.answer(w, r, a, err)
}

func (h *Handler) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := h.svc.ListEvents(r.Context(), snapshotParam(r), usecases.EventFilter{Domain: q.Get("domain"),
		Producer: q.Get("producer"), Consumer: q.Get("consumer"), Stream: q.Get("stream"), Q: q.Get("q")})
	h.answer(w, r, l, err)
}

func (h *Handler) getEvent(w http.ResponseWriter, r *http.Request) {
	e, err := h.svc.GetEvent(r.Context(), snapshotParam(r), r.PathValue("eventType"))
	h.answer(w, r, e, err)
}

func (h *Handler) listRelations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := h.svc.ListRelations(r.Context(), snapshotParam(r), usecases.RelationFilter{From: q.Get("from"), To: q.Get("to"),
		Technology: q.Get("technology"), Provenance: q.Get("provenance")})
	h.answer(w, r, l, err)
}

func (h *Handler) graph(w http.ResponseWriter, r *http.Request) {
	depth, err := intParam(r, "depth")
	if err != nil {
		h.answer(w, r, nil, err)
		return
	}
	g, err := h.svc.Graph(r.Context(), snapshotParam(r), usecases.GraphParams{Granularity: r.URL.Query().Get("granularity"),
		Technologies: csv(r, "technology"), Domains: csv(r, "domain"), Provenances: csv(r, "provenance"),
		Streams: csv(r, "streams"), Focus: r.URL.Query().Get("focus"), Depth: depth})
	h.answer(w, r, g, err)
}

func (h *Handler) impact(w http.ResponseWriter, r *http.Request) {
	depth, err := intParam(r, "depth")
	if err != nil {
		h.answer(w, r, nil, err)
		return
	}
	im, err := h.svc.Impact(r.Context(), snapshotParam(r), r.URL.Query().Get("target"), depth)
	h.answer(w, r, im, err)
}

func (h *Handler) listFindings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := h.svc.ListFindings(r.Context(), snapshotParam(r), usecases.FindingFilter{Severity: q.Get("severity"),
		Code: q.Get("code"), Application: q.Get("application")})
	h.answer(w, r, l, err)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Search(r.Context(), snapshotParam(r), r.URL.Query().Get("q"))
	h.answer(w, r, l, err)
}
