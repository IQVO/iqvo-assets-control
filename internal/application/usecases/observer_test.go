package usecases_test

import (
	"context"
	"slices"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// observed records what the service reports to ports.ImportObserver.
type observed struct{ events []string }

func (o *observed) ImportStarted(ctx context.Context) (context.Context, func(string, string, error)) {
	return ctx, func(outcome, reason string, _ error) { o.events = append(o.events, "import "+outcome+" "+reason) }
}
func (o *observed) ImportsAbandoned(context.Context, int) {}
func (o *observed) BundlePushed(_ context.Context, outcome, reason string) {
	o.events = append(o.events, "push "+outcome+" "+reason)
}

func TestImportsAndPushesAreObserved(t *testing.T) {
	o := &observed{}
	w := newWorld()
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: w.store, Models: w.store, Fetcher: w.fetch,
		Registry: w.reg, Bundles: w.bundles, Decoder: jsonDecoder{}, Clock: w.clock, IDs: &ids{}, Observer: o})
	if err != nil {
		t.Fatal(err)
	}
	w.svc = svc
	if _, _, err := w.svc.RequestImport(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.RunNextImport(ctx); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{0, 0, 1} {
		_, _, _ = w.svc.PushBundle(ctx, "gamma", "1.0.0", svcFiles("gamma", v), "")
	}
	_, _, _ = w.svc.PushBundle(ctx, "gamma", "1.0.0", map[string]string{}, "")
	want := []string{"import completed ", "push stored ", "push unchanged ", "push rejected bundle-version-exists",
		"push rejected invalid-bundle"}
	if !slices.Equal(o.events, want) {
		t.Fatalf("observed %q, want %q", o.events, want)
	}
}
