package http

import (
	"encoding/json"
	"net/http"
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

// snapshotsPage is a page of the snapshot history with its links.
type snapshotsPage struct {
	Items      []linked[usecases.SnapshotView] `json:"items"`
	NextCursor string                          `json:"nextCursor,omitempty"`
	Page       *usecases.PageInfo              `json:"page,omitempty"`
}

func (p snapshotsPage) nextLink() string {
	if p.Page == nil {
		return ""
	}
	return p.Page.Next
}

func (h *Handler) listSnapshots(r *http.Request) (any, error) {
	p, err := pageRequest(r)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListSnapshots(r.Context())
	if err != nil {
		return nil, err
	}
	l, err := usecases.PageSnapshots(items, p)
	if err != nil {
		return nil, err
	}
	out := snapshotsPage{Items: make([]linked[usecases.SnapshotView], len(l.Items)), NextCursor: l.NextCursor,
		Page: pageLinks(r, l.Page, l.NextCursor, "")}
	for i, s := range l.Items {
		out.Items[i] = linked[usecases.SnapshotView]{v: s, self: itemPath(r, "snapshots", s.ID)}
	}
	return out, nil
}

// retryAfter is how long a client should wait before polling a queued import (seconds).
const retryAfter = "10"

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
	w.Header().Set("Location", itemPath(r, "snapshots", snap.ID))
	w.Header().Set("Retry-After", retryAfter)
	h.writeJSON(w, http.StatusAccepted, snap)
}

func (h *Handler) getSnapshot(r *http.Request) (any, error) {
	return h.svc.GetSnapshot(r.Context(), r.PathValue("snapshotId"))
}

func (h *Handler) diffSnapshot(r *http.Request) (any, error) {
	return h.svc.Diff(r.Context(), r.PathValue("snapshotId"), r.URL.Query().Get("against"))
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
