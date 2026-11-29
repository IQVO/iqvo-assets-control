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
