package usecases_test

import (
	"errors"
	"reflect"

	"pgregory.net/rapid"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// svcBundle is one pushed bundle the model expects the store to hold.
type svcBundle struct {
	app, version, key string
	variant           int
	receipt           usecases.BundleReceipt
}

// svcFiles is content variant v of an application's bundle (both descriptors, decodable JSON).
func svcFiles(app string, v int) map[string]string {
	assets := []string{`{"assets":[]}`, `{}`}[v]
	return map[string]string{"application.yaml": `{"application":{"id":"` + app + `"}}`, "system-assets.yaml": assets}
}

func (m *svcModel) bundleKeyed(key string) *svcBundle {
	for i := range m.bundles {
		if key != "" && m.bundles[i].key == key {
			return &m.bundles[i]
		}
	}
	return nil
}

func (m *svcModel) bundleAt(app, version string) *svcBundle {
	for i := range m.bundles {
		if m.bundles[i].app == app && m.bundles[i].version == version {
			return &m.bundles[i]
		}
	}
	return nil
}

// predictPush answers the outcome label, the receipt it must carry (nil for a new bundle) and the error.
func (m *svcModel) predictPush(app, version string, v int, key string) (string, *svcBundle, error) {
	if prev := m.bundleKeyed(key); prev != nil {
		if prev.app != app || prev.version != version || prev.variant != v {
			return "reused", nil, usecases.ErrIdempotencyKeyReused
		}
		return "replay", prev, nil
	}
	if prev := m.bundleAt(app, version); prev != nil {
		if prev.variant != v {
			return "exists", nil, usecases.ErrBundleVersionExists
		}
		return "same", prev, nil
	}
	return "new", nil, nil
}

// push is POST /v1/system-bundles with one of two applications, two versions, two contents and three keys.
func (h *svcHarness) push(t *rapid.T) {
	app := rapid.SampledFrom([]string{"gamma", "delta"}).Draw(t, "app")
	version := rapid.SampledFrom([]string{"1.0.0", "1.1.0"}).Draw(t, "version")
	v := rapid.IntRange(0, 1).Draw(t, "variant")
	key := rapid.SampledFrom([]string{"", "b1", "b2"}).Draw(t, "bundleKey")
	label, prev, want := h.m.predictPush(app, version, v, key)
	r, replayed, err := h.w.svc.PushBundle(ctx, app, version, svcFiles(app, v), key)
	switch {
	case want != nil:
		if !errors.Is(err, want) {
			t.Fatalf("PushBundle(%s %s v%d %q): error %v, want %v", app, version, v, key, err, want)
		}
	case err != nil:
		t.Fatalf("PushBundle(%s %s v%d %q): %v", app, version, v, key, err)
	case prev != nil:
		if replayed != (label == "replay") || !reflect.DeepEqual(r, prev.receipt) {
			t.Fatalf("PushBundle %s: got %+v replayed %v, want the stored %+v", label, r, replayed, prev.receipt)
		}
	default:
		h.stored(t, app, version, v, key, r, replayed)
	}
	h.cov.outcome("push:" + label)
}

// stored checks the receipt of a new bundle and adds it to the model.
func (h *svcHarness) stored(t *rapid.T, app, version string, v int, key string, r usecases.BundleReceipt, replayed bool) {
	id := app + "/" + string(rune('0'+v))
	if sha, ok := h.m.sha[id]; ok && sha != r.SHA256 || len(r.SHA256) != 64 {
		t.Fatalf("PushBundle %s: digest %q, the same files had %q", id, r.SHA256, h.m.sha[id])
	}
	for other, sha := range h.m.sha {
		if other != id && sha == r.SHA256 {
			t.Fatalf("PushBundle %s: digest %q is also %s's", id, sha, other)
		}
	}
	h.m.sha[id] = r.SHA256
	want := usecases.BundleReceipt{Application: app, Version: version, SHA256: r.SHA256, ReceivedAt: h.w.clock.Now()}
	if replayed || !reflect.DeepEqual(r, want) {
		t.Fatalf("PushBundle new: got %+v replayed %v, want %+v", r, replayed, want)
	}
	h.m.bundles = append(h.m.bundles, svcBundle{app: app, version: version, key: key, variant: v, receipt: r})
}

// checkBundles: the store's newest bundle of every application is the model's (1.1.0 over 1.0.0).
func (h *svcHarness) checkBundles(t *rapid.T) {
	latest, err := h.w.bundles.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]svcBundle{}
	for _, b := range h.m.bundles {
		if cur, ok := want[b.app]; !ok || b.version == "1.1.0" && cur.version == "1.0.0" {
			want[b.app] = b
		}
	}
	if len(latest) != len(want) {
		t.Fatalf("%d applications with pushed bundles, the model holds %d", len(latest), len(want))
	}
	for _, p := range latest {
		w, ok := want[p.Application]
		got := usecases.BundleReceipt{Application: p.Application, Version: p.Version, SHA256: p.SHA256, ReceivedAt: p.ReceivedAt}
		if !ok || !reflect.DeepEqual(got, w.receipt) || p.IdempotencyKey != w.key {
			t.Fatalf("newest bundle of %s: got %+v (key %q), want %+v (key %q)", p.Application, got, p.IdempotencyKey, w.receipt, w.key)
		}
	}
}
