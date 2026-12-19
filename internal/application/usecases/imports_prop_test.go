package usecases_test

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// importQueueHarness fires random requests, worker runs and failures at the import queue (a fresh service over
// the memory store) and compares each answer with a small model: at most one import is pending at a time and
// a key that created a snapshot replays it, whatever is pending; any other request while one is pending answers it; a run claims the
// pending import and ends it completed (or failed when the sources are down); nothing else changes.
type importQueueHarness struct {
	w       *world
	pending string            // id of the pending snapshot, "" when none
	byKey   map[string]string // idempotency key -> the snapshot it created
	status  map[string]string // snapshot id -> the status the model expects
	down    bool
}

func (h *importQueueHarness) request(t *rapid.T) {
	key := rapid.SampledFrom([]string{"", "k1", "k2", "k3"}).Draw(t, "key")
	v, replayed, err := h.w.svc.RequestImport(ctx, key)
	if err != nil {
		t.Fatalf("RequestImport(%q): %v", key, err)
	}
	switch prev, known := h.byKey[key]; {
	case key != "" && known && h.isListed(prev):
		if !replayed || v.ID != prev {
			t.Fatalf("RequestImport(%q) = %s (replayed %v), the key created %s", key, v.ID, replayed, prev)
		}
	case h.pending != "":
		if v.ID != h.pending || v.Status != "pending" {
			t.Fatalf("RequestImport(%q) while %s is pending answered %s (%s)", key, h.pending, v.ID, v.Status)
		}
	default:
		if replayed || v.Status != "pending" || h.status[v.ID] != "" {
			t.Fatalf("RequestImport(%q) = %+v (replayed %v), want a new pending snapshot", key, v, replayed)
		}
		h.pending, h.status[v.ID] = v.ID, "pending"
		if key != "" {
			h.byKey[key] = v.ID
		}
	}
}

func (h *importQueueHarness) isListed(id string) bool {
	all, err := h.w.svc.ListSnapshots(ctx)
	if err != nil {
		return false
	}
	for _, v := range all {
		if v.ID == id {
			return true
		}
	}
	return false
}

func (h *importQueueHarness) toggleDown(t *rapid.T) {
	h.down = rapid.Bool().Draw(t, "down")
	if h.down {
		h.w.fetch.ecoErr = errors.New("tarball 502")
	} else {
		h.w.fetch.ecoErr = nil
	}
}

func (h *importQueueHarness) run(t *rapid.T) {
	h.w.clock.Advance(time.Second)
	claimed, err := h.w.svc.RunNextImport(ctx)
	if claimed != (h.pending != "") {
		t.Fatalf("RunNextImport claimed=%v with pending %q (err %v)", claimed, h.pending, err)
	}
	if !claimed {
		if err != nil {
			t.Fatalf("an empty queue is not an error: %v", err)
		}
		return
	}
	if (err != nil) != h.down {
		t.Fatalf("RunNextImport err=%v with the sources down=%v", err, h.down)
	}
	h.status[h.pending] = map[bool]string{true: "failed", false: "completed"}[h.down]
	h.pending = ""
}

// check holds after every step: each snapshot still listed has the status the model expects and at most one
// is pending or importing.
func (h *importQueueHarness) check(t *rapid.T) {
	all, err := h.w.svc.ListSnapshots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	active := 0
	for _, v := range all {
		if want := h.status[v.ID]; v.Status != want {
			t.Fatalf("snapshot %s is %s, the model says %s", v.ID, v.Status, want)
		}
		if v.Status == "pending" || v.Status == "importing" {
			active++
		}
	}
	if active > 1 || (h.pending != "") != (active == 1) {
		t.Fatalf("%d active snapshots with pending %q", active, h.pending)
	}
}

// TestImportQueueProp: random request / run / outage sequences keep one import in flight, replay keys and end
// every claimed import completed or failed as the sources allow.
func TestImportQueueProp(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		h := &importQueueHarness{w: newWorld(), byKey: map[string]string{}, status: map[string]string{}}
		rt.Repeat(map[string]func(*rapid.T){"request": h.request, "run": h.run, "outage": h.toggleDown, "": h.check})
	})
}
