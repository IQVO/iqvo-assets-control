package usecases_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func TestReadsNeedACompletedSnapshot(t *testing.T) {
	w := newWorld()
	if _, err := w.svc.ListDomains(ctx, ""); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("no snapshot yet: %v", err)
	}
	v, _, _ := w.svc.RequestImport(ctx, "")
	if _, err := w.svc.ListDomains(ctx, v.ID); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("a pending snapshot has no landscape: %v", err)
	}
	if _, err := w.svc.ListDomains(ctx, "unknown"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	if _, err := w.svc.GetSnapshot(ctx, "unknown"); !errors.Is(err, usecases.ErrSnapshotNotFound) {
		t.Fatalf("unknown snapshot: %v", err)
	}
}

func TestLandscapeCacheAndMissingLandscape(t *testing.T) {
	w := newWorld()
	id := w.imported()
	for i := 0; i < 3; i++ {
		if _, err := w.svc.ListDomains(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if w.store.loads != 1 {
		t.Fatalf("an immutable landscape is loaded once: %d", w.store.loads)
	}
	others := []string{w.imported(), w.imported(), w.imported(), w.imported(), w.imported()}
	for _, o := range others {
		_, _ = w.svc.ListDomains(ctx, o)
	}
	w2 := newWorld()
	w2.store.loadNil = true
	id2 := w2.imported()
	if _, err := w2.svc.ListDomains(ctx, id2); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("err = %v", err)
	}
}

func TestDomains(t *testing.T) {
	w := newWorld()
	id := w.imported()
	l, err := w.svc.ListDomains(ctx, "latest")
	same(t, "domains", []any{err, l.Snapshot.ID, len(l.Items), l.Snapshot.Sources != nil, l.Snapshot.CompletedAt.IsZero()},
		[]any{nil, id, 3, true, false})
	same(t, "wms", l.Items[2], usecases.DomainView{ID: "wms", Name: "WMS", Summary: "s", TypeOrg: "warehouse", ApplicationCount: 1, EventTypeCount: 2})
	d, err := w.svc.GetDomain(ctx, "", "wes")
	same(t, "wes", []any{err, len(d.Applications), d.Applications[0].ID, d.Inbound, d.Outbound}, []any{nil, 1, "beta", 1, 2})
	ox, _ := w.svc.GetDomain(ctx, "", "ox")
	same(t, "ox", []any{ox.Applications != nil, ox.Inbound, ox.Outbound}, []any{true, 0, 0})
	var nf *usecases.NotFoundError
	_, err = w.svc.GetDomain(ctx, "", "nope")
	same(t, "not found", []any{errors.As(err, &nf), err.Error()}, []any{true, `domain "nope" not found`})
}

func TestApplications(t *testing.T) {
	w := newWorld()
	w.imported()
	cases := map[usecases.ApplicationFilter][]string{
		{}:                               {"alpha", "beta", "console"},
		{Domain: "wms"}:                  {"alpha"},
		{Kind: landscape.KindExperience}: {"console"},
		{Q: "HOLDS"}:                     {"alpha"},
		{Q: "nothing-matches"}:           {},
		{Domain: "wes", Kind: "agent"}:   {},
	}
	for f, want := range cases {
		got, _ := w.svc.ListApplications(ctx, "", f)
		ids := []string{}
		for _, a := range got.Items {
			ids = append(ids, a.ID)
		}
		same(t, "filter", ids, want)
	}
	alpha, err := w.svc.GetApplication(ctx, "", "alpha")
	same(t, "error", err, nil)
	same(t, "alpha counts", alpha.Counts, usecases.ApplicationCounts{Publishes: 2, Inbound: 2, Outbound: 1, Findings: 2})
	same(t, "alpha", []any{alpha.AssetKinds, len(alpha.Assets), len(alpha.Inbound), len(alpha.Outbound), len(alpha.EventsPublished),
		len(alpha.EventsConsumed), alpha.Owners, alpha.Tags, len(alpha.Findings)},
		[]any{[]string{"openapi", "asyncapi"}, 2, 2, 1, 2, 0, []string{}, []string{}, 2})
	beta, _ := w.svc.GetApplication(ctx, "", "beta")
	same(t, "beta", []any{beta.Counts.Consumes, len(beta.EventsConsumed), beta.EventsConsumed[0].Type, beta.Name, beta.Assets, beta.AssetKinds},
		[]any{1, 1, tCreated, "Beta", []landscape.Asset{}, []string{}})
	var nf *usecases.NotFoundError
	_, err = w.svc.GetApplication(ctx, "", "nope")
	same(t, "not found", []any{errors.As(err, &nf), nf.Resource}, []any{true, "application"})
}

func TestEvents(t *testing.T) {
	w := newWorld()
	w.imported()
	cases := map[usecases.EventFilter]int{
		{}:                    3,
		{Domain: "wms"}:       2,
		{Producer: "beta"}:    1,
		{Consumer: "beta"}:    1,
		{Stream: "events"}:    3,
		{Stream: "analytics"}: 0,
		{Q: "itemlost"}:       1,
	}
	for f, want := range cases {
		got, err := w.svc.ListEvents(ctx, "", f)
		if err != nil || len(got.Items) != want {
			t.Fatalf("filter %+v = %d, want %d", f, len(got.Items), want)
		}
	}
	e, err := w.svc.GetEvent(ctx, "", tCreated)
	if err != nil || e.ProducerID != "alpha" || len(e.Subscriptions) != 1 || e.Subscriptions[0].To != "beta" ||
		len(e.ConsumerIDs) != 1 || e.Channel != "warehouse.alpha.events" {
		t.Fatalf("event = %+v %v", e, err)
	}
	var nf *usecases.NotFoundError
	if _, err := w.svc.GetEvent(ctx, "", "com.warehouse.wms.alpha.item.Nope"); !errors.As(err, &nf) || nf.Resource != "event type" {
		t.Fatalf("err = %v", err)
	}
}

func TestEventSubscriptionsIncludeWholeAssetPins(t *testing.T) {
	w := newWorld()
	w.fetch.pins = append(w.fetch.pins, landscape.PinSet{Application: "beta", Repository: "IQVO/beta",
		Pins: []landscape.Pin{{Repo: "IQVO/alpha", Path: "apis/asyncapi.yaml"}}})
	w.imported()
	e, _ := w.svc.GetEvent(ctx, "", tLost)
	if len(e.Subscriptions) != 1 || e.Subscriptions[0].Provenance != landscape.ProvenancePinned {
		t.Fatalf("subscriptions = %+v", e.Subscriptions)
	}
}

func TestRelationsAndFindings(t *testing.T) {
	w := newWorld()
	w.imported()
	cases := map[usecases.RelationFilter]int{
		{}:                                     3,
		{From: "beta"}:                         2,
		{To: "beta"}:                           1,
		{Technology: "rest"}:                   2,
		{Provenance: "pinned"}:                 1,
		{From: "beta", Provenance: "declared"}: 1,
		{From: "alpha", Technology: "rest"}:    0,
	}
	for f, want := range cases {
		got, _ := w.svc.ListRelations(ctx, "", f)
		if len(got.Items) != want {
			t.Fatalf("filter %+v = %d, want %d", f, len(got.Items), want)
		}
	}
	all, _ := w.svc.ListFindings(ctx, "", usecases.FindingFilter{})
	byCode := map[string]int{}
	for _, f := range all.Items {
		byCode[f.Code]++
	}
	if byCode["ORPHAN_EVENT"] != 2 || byCode["MISSING_BUNDLE"] != 2 || byCode["UNRESOLVED_INTERACTION"] != 1 {
		t.Fatalf("findings = %v", byCode)
	}
	for f, want := range map[usecases.FindingFilter]int{{Severity: "warning"}: 3, {Code: "MISSING_BUNDLE"}: 2, {Application: "beta"}: 2} {
		got, _ := w.svc.ListFindings(ctx, "", f)
		if len(got.Items) != want {
			t.Fatalf("filter %+v = %d, want %d", f, len(got.Items), want)
		}
	}
}

func TestSearch(t *testing.T) {
	w := newWorld()
	w.imported()
	var ip *usecases.InvalidParameterError
	_, err := w.svc.Search(ctx, "", "  ")
	same(t, "empty q", []any{errors.As(err, &ip), err.Error()}, []any{true, "q: is required"})
	got, err := w.svc.Search(ctx, "", "alpha")
	same(t, "error", err, nil)
	types := map[string]int{}
	for _, h := range got.Items {
		types[h.Type]++
	}
	same(t, "hits", []any{got.Items[0].ID, types["application"], types["event"]}, []any{"alpha", 1, 2})
	ops, _ := w.svc.Search(ctx, "", "/v1/items")
	same(t, "operation hits", ops.Items, []usecases.SearchHit{{Type: "operation", ID: "alpha/openapi#listItems", Label: "listItems (GET /v1/items)", DomainID: "wms"}})
	doms, _ := w.svc.Search(ctx, "", "operator")
	same(t, "domain hits", doms.Items, []usecases.SearchHit{{Type: "domain", ID: "ox", Label: "Operator Experience", DomainID: "ox"}})
	none, _ := w.svc.Search(ctx, "", "zzz")
	same(t, "no hits", none.Items, []usecases.SearchHit{})
}

func TestSearchCapsAtFifty(t *testing.T) {
	w := newWorld()
	paths := landscape.Doc{}
	for i := 0; i < 60; i++ {
		paths["/v1/x"+strings.Repeat("y", i)] = landscape.Doc{"get": landscape.Doc{}}
	}
	w.fetch.eco.OpenAPI["alpha"][0].Doc["paths"] = paths
	w.imported()
	got, _ := w.svc.Search(ctx, "", "/v1/x")
	if len(got.Items) != 50 {
		t.Fatalf("hits = %d", len(got.Items))
	}
}
