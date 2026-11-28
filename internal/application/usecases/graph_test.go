package usecases_test

import (
	"errors"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func TestGraphValidation(t *testing.T) {
	w := newWorld()
	w.imported()
	bad := []usecases.GraphParams{
		{Granularity: "galaxy"},
		{Depth: 5},
		{Depth: -1},
		{Technologies: []string{"grpc"}},
		{Provenances: []string{"guessed"}},
		{Streams: []string{"dlq"}},
	}
	for _, p := range bad {
		var ip *usecases.InvalidParameterError
		if _, err := w.svc.Graph(ctx, "", p); !errors.As(err, &ip) {
			t.Fatalf("%+v accepted: %v", p, err)
		}
	}
	var nf *usecases.NotFoundError
	if _, err := w.svc.Graph(ctx, "", usecases.GraphParams{Focus: "nope"}); !errors.As(err, &nf) {
		t.Fatalf("unknown focus = %v", err)
	}
	p := usecases.GraphParams{}
	if err := p.Validate(); err != nil || p.Granularity != "application" || p.Depth != 1 {
		t.Fatalf("defaults = %+v %v", p, err)
	}
	ok := usecases.GraphParams{Granularity: "event", Depth: 4, Technologies: []string{"rest", "event", "mcp", "a2a"},
		Provenances: []string{"declared", "derived", "pinned"}, Streams: []string{"events", "analytics"}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid params rejected: %v", err)
	}
	if _, err := w.svc.Graph(ctx, "missing", usecases.GraphParams{}); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestGraph(t *testing.T) {
	w := newWorld()
	id := w.imported()
	g, err := w.svc.Graph(ctx, "", usecases.GraphParams{Focus: "beta", Granularity: "application"})
	if err != nil || g.Snapshot.ID != id || len(g.Nodes) == 0 || len(g.Edges) != 2 {
		t.Fatalf("graph = %+v %v", g, err)
	}
	d, _ := w.svc.Graph(ctx, "", usecases.GraphParams{Granularity: "domain"})
	if len(d.Edges) != 2 {
		t.Fatalf("domain graph = %+v", d.Edges)
	}
}

func TestImpact(t *testing.T) {
	w := newWorld()
	w.imported()
	im, err := w.svc.Impact(ctx, "", "application:alpha", 0)
	if err != nil || len(im.Affected) != 1 || im.Affected[0].ApplicationID != "beta" || im.Target != (landscape.ImpactTarget{Type: "application", ID: "alpha"}) ||
		len(im.Relations) != 3 {
		t.Fatalf("impact = %+v %v", im, err)
	}
	var ip *usecases.InvalidParameterError
	for _, d := range []int{-1, 7} {
		if _, err := w.svc.Impact(ctx, "", "application:alpha", d); !errors.As(err, &ip) || ip.Name != "depth" {
			t.Fatalf("depth %d = %v", d, err)
		}
	}
	if _, err := w.svc.Impact(ctx, "", "alpha", 1); !errors.As(err, &ip) || ip.Name != "target" {
		t.Fatalf("bad target = %v", err)
	}
	var nf *usecases.NotFoundError
	if _, err := w.svc.Impact(ctx, "", "event:"+tDone+"x", 6); !errors.As(err, &nf) || nf.Resource != "event" {
		t.Fatalf("unknown event = %v", err)
	}
	if _, err := w.svc.Impact(ctx, "nope", "application:alpha", 1); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestDiff(t *testing.T) {
	w := newWorld()
	first := w.imported()
	w.fetch.eco.Catalog.Contexts = w.fetch.eco.Catalog.Contexts[:1]
	second := w.imported()
	d, err := w.svc.Diff(ctx, second, "previous")
	if err != nil || d.From.ID != first || d.To.ID != second || len(d.Applications.Removed) != 0 {
		t.Fatalf("diff = %+v %v", d, err)
	}
	if len(d.EventTypes.Removed) != 0 && d.EventTypes.Removed[0] != tDone {
		t.Fatalf("event types = %+v", d.EventTypes)
	}
	explicit, err := w.svc.Diff(ctx, first, second)
	if err != nil || explicit.From.ID != second || explicit.To.ID != first {
		t.Fatalf("explicit = %+v %v", explicit, err)
	}
	if _, err := w.svc.Diff(ctx, first, ""); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("the first snapshot has no previous: %v", err)
	}
	if _, err := w.svc.Diff(ctx, "nope", "previous"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("unknown = %v", err)
	}
	if _, err := w.svc.Diff(ctx, second, "nope"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("unknown against = %v", err)
	}
	pending, _, _ := w.svc.RequestImport(ctx, "")
	if _, err := w.svc.Diff(ctx, pending.ID, "previous"); !errors.Is(err, usecases.ErrSnapshotNotCompleted) {
		t.Fatalf("pending = %v", err)
	}
	if _, err := w.svc.Diff(ctx, second, pending.ID); !errors.Is(err, usecases.ErrSnapshotNotCompleted) {
		t.Fatalf("pending against = %v", err)
	}
	w.clock.Advance(time.Second)
}

func TestViewOfAFailedSnapshot(t *testing.T) {
	w := newWorld()
	w.fetch.ecoErr = errors.New("boom")
	v, _, _ := w.svc.RequestImport(ctx, "")
	_, _ = w.svc.RunNextImport(ctx)
	got, _ := w.svc.GetSnapshot(ctx, v.ID)
	if got.StartedAt == nil || got.CompletedAt == nil || got.Stats != nil || got.Sources == nil {
		t.Fatalf("failed view = %+v", got)
	}
}
