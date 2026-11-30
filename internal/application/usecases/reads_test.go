package usecases_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

func idsOf[T any](items []T, id func(T) string) []string {
	out := []string{}
	for _, x := range items {
		out = append(out, id(x))
	}
	return out
}

func TestReadsNeedACompletedSnapshot(t *testing.T) {
	w := newWorld()
	if _, err := w.svc.ListDomains(ctx, ""); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("no snapshot yet: %v", err)
	}
	v, _, _ := w.svc.RequestImport(ctx, "")
	if _, err := w.svc.ListDomains(ctx, v.ID); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("a pending snapshot has no model: %v", err)
	}
	if _, err := w.svc.ListDomains(ctx, "unknown"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if _, err := w.svc.GetSnapshot(ctx, "unknown"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("unknown snapshot: %v", err)
	}
}

func TestModelCacheAndMissingModel(t *testing.T) {
	w := newWorld()
	id := w.imported()
	for range 3 {
		if _, err := w.svc.ListDomains(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if w.store.loads != 1 {
		t.Fatalf("an immutable model is loaded once: %d", w.store.loads)
	}
	for _, o := range []string{w.imported(), w.imported(), w.imported(), w.imported(), w.imported()} {
		_, _ = w.svc.ListDomains(ctx, o)
	}
	w2 := newWorld()
	w2.store.loadNil = true
	id2 := w2.imported()
	if _, err := w2.svc.ListDomains(ctx, id2); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("err = %v", err)
	}
}

// every read that fails resolving its snapshot answers ErrSnapshotNotFound.
func TestEveryReadResolvesItsSnapshot(t *testing.T) {
	w := newWorld()
	reads := map[string]func() error{
		"GetDomain":    func() error { _, err := w.svc.GetDomain(ctx, "", "wms"); return err },
		"ListSystems":  func() error { _, err := w.svc.ListSystems(ctx, "", usecases.SystemFilter{}); return err },
		"GetSystem":    func() error { _, err := w.svc.GetSystem(ctx, "", "alpha"); return err },
		"ListServices": func() error { _, err := w.svc.ListServices(ctx, "", usecases.ServiceFilter{}); return err },
		"GetService":   func() error { _, err := w.svc.GetService(ctx, "", "alpha"); return err },
		"ListMessages": func() error { _, err := w.svc.ListMessages(ctx, "", usecases.MessageFilter{}); return err },
		"GetMessage":   func() error { _, err := w.svc.GetMessage(ctx, "", "x", ""); return err },
		"ListChannels": func() error { _, err := w.svc.ListChannels(ctx, ""); return err },
		"GetChannel":   func() error { _, err := w.svc.GetChannel(ctx, "", "x"); return err },
		"ListFlows":    func() error { _, err := w.svc.ListFlows(ctx, ""); return err },
		"GetFlow":      func() error { _, err := w.svc.GetFlow(ctx, "", "x"); return err },
		"ListEntities": func() error { _, err := w.svc.ListEntities(ctx, ""); return err },
		"GetEntity":    func() error { _, err := w.svc.GetEntity(ctx, "", "x"); return err },
		"ListOwners":   func() error { _, err := w.svc.ListOwners(ctx, ""); return err },
		"GetOwner":     func() error { _, err := w.svc.GetOwner(ctx, "", "x"); return err },
		"ListFindings": func() error { _, err := w.svc.ListFindings(ctx, "", usecases.FindingFilter{}); return err },
		"Resources":    func() error { _, err := w.svc.Resources(ctx, "", "system", "alpha"); return err },
		"ContextMap":   func() error { _, err := w.svc.ContextMap(ctx, "", "alpha"); return err },
		"Search":       func() error { _, err := w.svc.Search(ctx, "", "a"); return err },
		"Impact":       func() error { _, err := w.svc.Impact(ctx, "", "system:alpha", 0); return err },
		"Graph":        func() error { _, err := w.svc.Graph(ctx, "", usecases.GraphParams{}); return err },
	}
	for name, read := range reads {
		if err := read(); !errors.Is(err, usecases.ErrSnapshotNotFound) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestDomainsSystemsServices(t *testing.T) {
	w := newWorld()
	id := w.imported()
	l, err := w.svc.ListDomains(ctx, "latest")
	same(t, "domains", []any{err, l.Snapshot.ID, idsOf(l.Items, func(d fleet.Domain) string { return d.ID }), l.Snapshot.CompletedAt.IsZero()},
		[]any{nil, id, []string{"ox", "wes", "wms"}, false})
	d, err := w.svc.GetDomain(ctx, "", "wms")
	same(t, "wms", []any{err, d.Name, d.Counts.Systems}, []any{nil, "WMS", 1})
	var nf *usecases.NotFoundError
	_, err = w.svc.GetDomain(ctx, "", "nope")
	same(t, "not found", []any{errors.As(err, &nf), err.Error()}, []any{true, `domain "nope" not found`})

	systems := map[usecases.SystemFilter][]string{
		{}:                  {"alpha", "beta", "console"},
		{Domain: "wms"}:     {"alpha"},
		{Scope: "external"}: {},
		{Q: "HOLDS"}:        {"alpha"},
		{Q: "nothing"}:      {},
	}
	for f, want := range systems {
		got, _ := w.svc.ListSystems(ctx, "", f)
		same(t, "systems", idsOf(got.Items, func(s fleet.System) string { return s.ID }), want)
	}
	s, err := w.svc.GetSystem(ctx, "", "alpha")
	same(t, "alpha", []any{err, s.Classification}, []any{nil, "Core"})
	_, err = w.svc.GetSystem(ctx, "", "nope")
	same(t, "system not found", errors.As(err, &nf), true)

	services := map[usecases.ServiceFilter][]string{
		{}:                {"alpha", "beta"},
		{System: "alpha"}: {"alpha"},
		{Domain: "wes"}:   {"beta"},
		{Kind: "api"}:     {"alpha"}, // a service with a REST interface (ADR 0009)
		{Kind: "context"}: {"alpha", "beta"},
		{Kind: "mcp"}:     {},
	}
	for f, want := range services {
		got, _ := w.svc.ListServices(ctx, "", f)
		same(t, "services", idsOf(got.Items, func(s fleet.Service) string { return s.ID }), want)
	}
	svc, err := w.svc.GetService(ctx, "", "alpha")
	same(t, "alpha service", []any{err, svc.Version, svc.Owners[0].ID}, []any{nil, "1.0.0", "ana"})
	_, err = w.svc.GetService(ctx, "", "nope")
	same(t, "service not found", errors.As(err, &nf), true)
	svc, err = w.svc.GetService(ctx, "", "alpha-api")
	same(t, "an interface id answers its service", []any{err, svc.ID}, []any{nil, "alpha"})
	to, found, err := w.svc.ServiceOfInterface(ctx, "", "alpha-api")
	same(t, "interface alias", []any{to, found, err}, []any{"alpha", true, nil})
	_, found, _ = w.svc.ServiceOfInterface(ctx, "", "alpha")
	same(t, "a service id is no alias", found, false)
	_, _, err = w.svc.ServiceOfInterface(ctx, "nope", "alpha")
	same(t, "unknown snapshot", err != nil, true)
}

func TestMessages(t *testing.T) {
	w := newWorld()
	w.imported()
	all := []string{"alpha-api-listItems", tDone, tCreated, tLost}
	cases := map[usecases.MessageFilter][]string{
		{}:                               all,
		{Kind: "query"}:                  {"alpha-api-listItems"},
		{Kind: "event", Domain: "wes"}:   {tDone},
		{System: "alpha", Kind: "event"}: {tCreated, tLost},
		{Service: "alpha-api"}:           {"alpha-api-listItems"},
		{Channel: "alphaEvents"}:         {tCreated, tLost},
		{Q: "ITEMCREATED"}:               {tCreated},
		{Q: "alpha-ItemCreated"}:         {tCreated},
	}
	for f, want := range cases {
		got, err := w.svc.ListMessages(ctx, "", f)
		same(t, "messages", []any{err, idsOf(got.Items, func(m fleet.Message) string { return m.ID })}, []any{nil, want})
		for _, m := range got.Items {
			if m.Schema != nil {
				t.Fatalf("a list omits the schema of %s", m.ID)
			}
		}
	}
	m, err := w.svc.GetMessage(ctx, "", tCreated, "")
	same(t, "by type", []any{err, m.CatalogID, m.Versions}, []any{nil, "alpha-ItemCreated", []string{"0.9.0", "1.0.0"}})
	m, err = w.svc.GetMessage(ctx, "", "alpha-ItemCreated", "0.9.0")
	same(t, "by catalog id and version", []any{err, m.ID}, []any{nil, tCreated})
	var nf *usecases.NotFoundError
	for _, c := range [][2]string{{tCreated, "7.0.0"}, {"nope", ""}} {
		if _, err := w.svc.GetMessage(ctx, "", c[0], c[1]); !errors.As(err, &nf) {
			t.Fatalf("%v: %v", c, err)
		}
	}
}

func TestChannelsFlowsEntitiesOwners(t *testing.T) {
	w := newWorld()
	w.imported()
	var nf *usecases.NotFoundError
	ch, _ := w.svc.ListChannels(ctx, "")
	same(t, "channels", idsOf(ch.Items, func(c fleet.Channel) string { return c.ID }), []string{"alphaEvents", "warehouse.beta.events"})
	c, err := w.svc.GetChannel(ctx, "", "warehouse.alpha.events")
	same(t, "by address", []any{err, c.ID}, []any{nil, "alphaEvents"})
	c, err = w.svc.GetChannel(ctx, "", "alphaEvents")
	same(t, "by id", []any{err, c.Address}, []any{nil, "warehouse.alpha.events"})
	_, err = w.svc.GetChannel(ctx, "", "nope")
	same(t, "channel not found", errors.As(err, &nf), true)

	fl, _ := w.svc.ListFlows(ctx, "")
	same(t, "flows", idsOf(fl.Items, func(f fleet.Flow) string { return f.ID }), []string{"f1"})
	f, err := w.svc.GetFlow(ctx, "", "f1")
	same(t, "flow", []any{err, f.Source, len(f.Steps)}, []any{nil, "catalog", 1})
	_, err = w.svc.GetFlow(ctx, "", "nope")
	same(t, "flow not found", errors.As(err, &nf), true)

	en, _ := w.svc.ListEntities(ctx, "")
	same(t, "entities", idsOf(en.Items, func(e fleet.Entity) string { return e.ID }), []string{"alpha.item", "beta.task"})
	e, err := w.svc.GetEntity(ctx, "", "alpha.item")
	same(t, "entity", []any{err, len(e.Messages)}, []any{nil, 2})
	_, err = w.svc.GetEntity(ctx, "", "nope")
	same(t, "entity not found", errors.As(err, &nf), true)

	ow, _ := w.svc.ListOwners(ctx, "")
	same(t, "owners", idsOf(ow.Items, func(o fleet.Owner) string { return o.Type + ":" + o.ID }), []string{"user:ana", "team:core"})
	o, err := w.svc.GetOwner(ctx, "", "core")
	same(t, "team", []any{err, o.Members[0].ID}, []any{nil, "ana"})
	_, err = w.svc.GetOwner(ctx, "", "nope")
	same(t, "owner not found", errors.As(err, &nf), true)
}

func TestFindings(t *testing.T) {
	w := newWorld()
	w.imported()
	all, _ := w.svc.ListFindings(ctx, "", usecases.FindingFilter{})
	counts := map[string]int{}
	for _, f := range all.Items {
		counts[f.Code]++
	}
	same(t, "codes", counts, map[string]int{"MISSING_BUNDLE": 2, "ORPHAN_EVENT": 2, "UNOWNED_RESOURCE": 7, "UNRESOLVED_INTERACTION": 1,
		"CATALOG_DRIFT": 1, "CHART_RENDER_FAILED": 1})
	for f, want := range map[usecases.FindingFilter]int{
		{Severity: "warning"}:                       5,
		{Code: "MISSING_BUNDLE"}:                    2,
		{System: "alpha"}:                           3,
		{System: "alpha", Code: "UNOWNED_RESOURCE"}: 0,
		{Severity: "error"}:                         0,
	} {
		got, _ := w.svc.ListFindings(ctx, "", f)
		same(t, "filtered", len(got.Items), want)
	}
}

func TestResourcesContextMapSearch(t *testing.T) {
	w := newWorld()
	w.imported()
	r, err := w.svc.Resources(ctx, "", "message", tCreated)
	same(t, "message resources", []any{err, r.Resource.Type, len(r.Items) > 0}, []any{nil, "event", true})
	r, err = w.svc.Resources(ctx, "", "system", "beta")
	same(t, "system resources", []any{err, r.Resource.ID}, []any{nil, "beta"})
	var nf *usecases.NotFoundError
	_, err = w.svc.Resources(ctx, "", "system", "nope")
	same(t, "resource not found", []any{errors.As(err, &nf), err.Error()}, []any{true, `system "nope" not found`})

	cm, err := w.svc.ContextMap(ctx, "", "beta")
	same(t, "context map", []any{err, cm.System.ID, idsOf(cm.Upstream, func(s fleet.SystemRelationship) string { return s.System.ID })},
		[]any{nil, "beta", []string{"alpha"}})
	var ip *usecases.InvalidParameterError
	_, err = w.svc.ContextMap(ctx, "", "")
	same(t, "system is required", []any{errors.As(err, &ip), ip.Name}, []any{true, "system"})
	_, err = w.svc.ContextMap(ctx, "", "nope")
	same(t, "unknown system", errors.As(err, &nf), true)

	hits, err := w.svc.Search(ctx, "", "alpha")
	same(t, "search", []any{err, hits.Items[0].Type + ":" + hits.Items[0].ID}, []any{nil, "system:alpha"})
	_, err = w.svc.Search(ctx, "", "  ")
	same(t, "q is required", []any{errors.As(err, &ip), ip.Name}, []any{true, "q"})
}

func TestSearchCapsItsHits(t *testing.T) {
	w := newWorld()
	w.imported()
	hits, _ := w.svc.Search(ctx, "", "e")
	if len(hits.Items) == 0 || len(hits.Items) > usecases.MaxSearchHits {
		t.Fatalf("hits = %d", len(hits.Items))
	}
}

func TestImpactAndGraphParameters(t *testing.T) {
	w := newWorld()
	w.imported()
	im, err := w.svc.Impact(ctx, "", "system:alpha", 0)
	same(t, "impact", []any{err, idsOf(im.Affected, func(a fleet.Affected) string { return a.Resource.ID })}, []any{nil, []string{"beta"}})
	im, err = w.svc.Impact(ctx, "", "event:"+tCreated, 6)
	same(t, "event impact", []any{err, len(im.Affected)}, []any{nil, 1})
	var ip *usecases.InvalidParameterError
	var nf *usecases.NotFoundError
	for _, c := range []struct {
		target string
		depth  int
		param  string
	}{{"alpha", 1, "target"}, {"system:alpha", 7, "depth"}, {"system:alpha", -1, "depth"}, {"flow:f1", 1, "target"}} {
		_, err := w.svc.Impact(ctx, "", c.target, c.depth)
		if !errors.As(err, &ip) || ip.Name != c.param {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	_, err = w.svc.Impact(ctx, "", "system:nope", 1)
	same(t, "unknown target", []any{errors.As(err, &nf), err.Error()}, []any{true, `system "nope" not found`})

	g, err := w.svc.Graph(ctx, "", usecases.GraphParams{})
	same(t, "default lens", []any{err, g.Lens, g.Snapshot.ID != ""}, []any{nil, fleet.LensSystems, true})
	g, err = w.svc.Graph(ctx, "", usecases.GraphParams{Lens: "all", Detail: "all", Types: []string{"system"}})
	same(t, "systems only", []any{err, len(g.Nodes)}, []any{nil, 3})
	one, _ := w.svc.Graph(ctx, "", usecases.GraphParams{Lens: "systems", Detail: "1"})
	two, _ := w.svc.Graph(ctx, "", usecases.GraphParams{Lens: "systems", Detail: "2"})
	if len(one.Nodes) >= len(two.Nodes) {
		t.Fatalf("detail 2 shows more than detail 1: %d vs %d", len(one.Nodes), len(two.Nodes))
	}
	g, err = w.svc.Graph(ctx, "", usecases.GraphParams{Focus: "system:alpha", Depth: 3, Provenances: []string{"derived"},
		Streams: []string{"events"}})
	same(t, "focus", []any{err, g.Focus.ID}, []any{nil, "alpha"})
	for _, c := range []struct {
		p     usecases.GraphParams
		param string
	}{
		{usecases.GraphParams{Lens: "nope"}, "lens"},
		{usecases.GraphParams{Detail: "5"}, "detail"},
		{usecases.GraphParams{Detail: "0"}, "detail"},
		{usecases.GraphParams{Detail: "x"}, "detail"},
		{usecases.GraphParams{Depth: 4}, "depth"},
		{usecases.GraphParams{Depth: -1}, "depth"},
	} {
		_, err := w.svc.Graph(ctx, "", c.p)
		if !errors.As(err, &ip) || ip.Name != c.param {
			t.Fatalf("%+v: %v", c.p, err)
		}
	}
	_, err = w.svc.Graph(ctx, "", usecases.GraphParams{Focus: "system:nope"})
	same(t, "unknown focus", errors.As(err, &nf), true)
}

func TestDiff(t *testing.T) {
	w := newWorld()
	first := w.imported()
	w.fetch.eco.Catalog.Contexts[0].Purpose = "Holds more items."
	second := w.imported()
	d, err := w.svc.Diff(ctx, second, "previous")
	same(t, "diff", []any{err, d.From.ID, d.To.ID, d.Systems.Changed}, []any{nil, first, second, []string{"alpha"}})
	explicit, err := w.svc.Diff(ctx, first, second)
	same(t, "explicit", []any{err, explicit.From.ID, explicit.To.ID}, []any{nil, second, first})
	for _, c := range []struct {
		id, against string
		want        error
	}{
		{first, "", usecases.ErrSnapshotNotFound},
		{"nope", "previous", usecases.ErrSnapshotNotFound},
		{second, "nope", usecases.ErrSnapshotNotFound},
	} {
		if _, err := w.svc.Diff(ctx, c.id, c.against); !errors.Is(err, c.want) {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	pending, _, _ := w.svc.RequestImport(ctx, "")
	for _, c := range [][2]string{{pending.ID, "previous"}, {second, pending.ID}} {
		if _, err := w.svc.Diff(ctx, c[0], c[1]); !errors.Is(err, usecases.ErrSnapshotNotCompleted) {
			t.Fatalf("%v: %v", c, err)
		}
	}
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

func TestInvalidParameterError(t *testing.T) {
	same(t, "message", (&usecases.InvalidParameterError{Name: "q", Reason: "is required"}).Error(), "q: is required")
}

// TestAReaderAloneServesTheReads: cmd/mcp's seam, a Reader over the snapshot reads and the model
// reader, answers what the Service answers, and refuses a missing port.
func TestAReaderAloneServesTheReads(t *testing.T) {
	if _, err := usecases.NewReader(nil, nil); err == nil {
		t.Fatal("a reader without its ports must be refused")
	}
	w := newWorld()
	id := w.imported()
	r, err := usecases.NewReader(w.store, w.store)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ListSystems(ctx, "", usecases.SystemFilter{})
	if err != nil || got.Snapshot.ID != id {
		t.Fatalf("reader list = %v %v", got.Snapshot.ID, err)
	}
	want, _ := w.svc.ListSystems(ctx, "", usecases.SystemFilter{})
	if strings.Join(idsOf(got.Items, func(s fleet.System) string { return s.ID }), ",") !=
		strings.Join(idsOf(want.Items, func(s fleet.System) string { return s.ID }), ",") {
		t.Fatal("the reader and the service answer different systems")
	}
}
