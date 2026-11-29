package usecases_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

func notFoundAs(t *testing.T, label string, err error, resource string) {
	t.Helper()
	var nf *usecases.NotFoundError
	if !errors.As(err, &nf) || nf.Resource != resource {
		t.Fatalf("%s: want %s not found, got %v", label, resource, err)
	}
}

func TestSubCollectionsOfTheReader(t *testing.T) {
	w := newWorld()
	w.imported()
	sv, err := w.svc.SystemServices(ctx, "", "alpha", usecases.ServiceFilter{})
	same(t, "alpha services", []any{err, idsOf(sv.Items, func(s fleet.Service) string { return s.ID })}, []any{nil, []string{"alpha", "alpha-api"}})
	sv, _ = w.svc.SystemServices(ctx, "", "alpha", usecases.ServiceFilter{Kind: "api", System: "ignored"})
	same(t, "alpha api", idsOf(sv.Items, func(s fleet.Service) string { return s.ID }), []string{"alpha-api"})
	ds, err := w.svc.DomainSystems(ctx, "", "wms", usecases.SystemFilter{Domain: "ignored"})
	same(t, "wms systems", []any{err, idsOf(ds.Items, func(s fleet.System) string { return s.ID })}, []any{nil, []string{"alpha"}})
	cm, err := w.svc.ChannelMessages(ctx, "", "warehouse.alpha.events", "event")
	same(t, "channel by address", []any{err, idsOf(cm.Items, func(m fleet.Message) string { return m.ID })}, []any{nil, []string{tCreated, tLost}})
	all, _ := w.svc.ListFindings(ctx, "", usecases.FindingFilter{System: "alpha"})
	sf, err := w.svc.SystemFindings(ctx, "", "alpha", usecases.FindingFilter{})
	same(t, "alpha findings", []any{err, sf.Items}, []any{nil, all.Items})

	systems, _ := w.svc.ListSystems(ctx, "", usecases.SystemFilter{})
	for _, owner := range []string{"ana", "core"} {
		want := []string{}
		for _, s := range systems.Items {
			for _, o := range s.Owners {
				if o.ID == owner {
					want = append(want, s.ID)
				}
			}
		}
		os, err := w.svc.OwnerSystems(ctx, "", owner)
		same(t, "systems of "+owner, []any{err, idsOf(os.Items, func(s fleet.System) string { return s.ID })}, []any{nil, want})
	}

	vs, err := w.svc.MessageVersions(ctx, "", "alpha-ItemCreated")
	same(t, "versions", []any{err, vs.Message.ID, vs.Items}, []any{nil, tCreated,
		[]usecases.MessageVersion{{Version: "0.9.0"}, {Version: "1.0.0", Latest: true}}})
	vs, _ = w.svc.MessageVersions(ctx, "", tDone)
	same(t, "a message with only its own version", len(vs.Items) <= 1, true)
	pr, err := w.svc.MessageProducers(ctx, "", tCreated)
	m, _ := w.svc.GetMessage(ctx, "", tCreated, "")
	same(t, "producers", []any{err, pr.Message.ID, pr.Items}, []any{nil, tCreated, append([]fleet.Ref{}, m.Producers...)})
	co, err := w.svc.MessageConsumers(ctx, "", tCreated)
	same(t, "consumers", []any{err, co.Items}, []any{nil, append([]fleet.Ref{}, m.Consumers...)})
}

func TestSuccessorsOfTheRPCReads(t *testing.T) {
	w := newWorld()
	w.imported()
	for _, c := range []struct{ collection, id, typ, typID string }{
		{usecases.CollectionSystems, "alpha", "system", "alpha"},
		{usecases.CollectionServices, "alpha-api", "service", "alpha-api"},
		{usecases.CollectionMessages, "alpha-ItemCreated", "message", tCreated},
		{usecases.CollectionChannels, "warehouse.alpha.events", "channel", "alphaEvents"},
		{usecases.CollectionDomains, "wms", "domain", "wms"},
		{usecases.CollectionFlows, "f1", "flow", "f1"},
		{usecases.CollectionEntities, "alpha.item", "entity", "alpha.item"},
		{usecases.CollectionOwners, "core", "team", "core"},
		{usecases.CollectionOwners, "ana", "user", "ana"},
	} {
		got, err := w.svc.Relationships(ctx, "", c.collection, c.id)
		want, werr := w.svc.Resources(ctx, "", c.typ, c.typID)
		if err != nil || werr != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s/%s relationships = %v %v, want %v %v", c.collection, c.id, got, err, want, werr)
		}
		switch c.collection {
		case usecases.CollectionSystems, usecases.CollectionServices, usecases.CollectionMessages, usecases.CollectionChannels:
			im, err := w.svc.ImpactOf(ctx, "", c.collection, c.id, 2)
			wantIm, werr := w.svc.Impact(ctx, "", c.typ+":"+c.typID, 2)
			if err != nil || werr != nil || !reflect.DeepEqual(im, wantIm) {
				t.Fatalf("%s/%s impact = %v %v, want %v %v", c.collection, c.id, im, err, wantIm, werr)
			}
		default:
			_, err := w.svc.ImpactOf(ctx, "", c.collection, c.id, 2)
			invalidParam(t, c.collection+" has no impact", err, "collection")
		}
	}
	_, err := w.svc.Relationships(ctx, "", "galaxies", "x")
	invalidParam(t, "unknown collection", err, "collection")
	_, err = w.svc.ImpactOf(ctx, "", usecases.CollectionSystems, "alpha", 9)
	invalidParam(t, "depth", err, "depth")
}

func TestSubResourcesOfUnknownParents(t *testing.T) {
	w := newWorld()
	w.imported()
	reads := map[string]func() error{
		"system": func() error { _, err := w.svc.SystemServices(ctx, "", "nope", usecases.ServiceFilter{}); return err },
		"domain": func() error { _, err := w.svc.DomainSystems(ctx, "", "nope", usecases.SystemFilter{}); return err },
		"owner":  func() error { _, err := w.svc.OwnerSystems(ctx, "", "nope"); return err },
		"channel": func() error {
			_, err := w.svc.ChannelMessages(ctx, "", "nope", "")
			return err
		},
		"message": func() error { _, err := w.svc.MessageVersions(ctx, "", "nope"); return err },
		"flow":    func() error { _, err := w.svc.Relationships(ctx, "", usecases.CollectionFlows, "nope"); return err },
		"service": func() error { _, err := w.svc.ImpactOf(ctx, "", usecases.CollectionServices, "nope", 0); return err },
		"entity":  func() error { _, err := w.svc.Relationships(ctx, "", usecases.CollectionEntities, "nope"); return err },
	}
	for resource, read := range reads {
		notFoundAs(t, resource, read(), resource)
	}
	_, err := w.svc.SystemFindings(ctx, "", "nope", usecases.FindingFilter{})
	notFoundAs(t, "findings", err, "system")
	_, err = w.svc.MessageProducers(ctx, "", "nope")
	notFoundAs(t, "producers", err, "message")
	_, err = w.svc.MessageConsumers(ctx, "", "nope")
	notFoundAs(t, "consumers", err, "message")
}

func TestSubResourcesNeedACompletedSnapshot(t *testing.T) {
	w := newWorld()
	reads := []func() error{
		func() error { _, err := w.svc.SystemServices(ctx, "", "alpha", usecases.ServiceFilter{}); return err },
		func() error { _, err := w.svc.SystemFindings(ctx, "", "alpha", usecases.FindingFilter{}); return err },
		func() error { _, err := w.svc.DomainSystems(ctx, "", "wms", usecases.SystemFilter{}); return err },
		func() error { _, err := w.svc.OwnerSystems(ctx, "", "ana"); return err },
		func() error { _, err := w.svc.ChannelMessages(ctx, "", "alphaEvents", ""); return err },
		func() error { _, err := w.svc.MessageVersions(ctx, "", tCreated); return err },
		func() error { _, err := w.svc.MessageProducers(ctx, "", tCreated); return err },
		func() error { _, err := w.svc.Relationships(ctx, "", usecases.CollectionSystems, "alpha"); return err },
		func() error { _, err := w.svc.ImpactOf(ctx, "", usecases.CollectionSystems, "alpha", 0); return err },
	}
	for i, read := range reads {
		if err := read(); !errors.Is(err, usecases.ErrSnapshotNotFound) {
			t.Fatalf("read %d: %v", i, err)
		}
	}
}

func TestStrictFilters(t *testing.T) {
	w := newWorld()
	w.imported()
	checks := map[string]func() error{
		"scope":    func() error { _, err := w.svc.ListSystems(ctx, "", usecases.SystemFilter{Scope: "x"}); return err },
		"kind":     func() error { _, err := w.svc.ListServices(ctx, "", usecases.ServiceFilter{Kind: "x"}); return err },
		"severity": func() error { _, err := w.svc.ListFindings(ctx, "", usecases.FindingFilter{Severity: "x"}); return err },
		"types": func() error {
			_, err := w.svc.Graph(ctx, "", usecases.GraphParams{Types: []string{"system", "x"}})
			return err
		},
		"provenance": func() error {
			_, err := w.svc.Graph(ctx, "", usecases.GraphParams{Provenances: []string{"x"}})
			return err
		},
		"streams": func() error { _, err := w.svc.Graph(ctx, "", usecases.GraphParams{Streams: []string{"x"}}); return err },
		"focus":   func() error { _, err := w.svc.Graph(ctx, "", usecases.GraphParams{Focus: "nocolon"}); return err },
		"depth":   func() error { _, err := w.svc.Graph(ctx, "", usecases.GraphParams{Depth: 4}); return err },
		"type":    func() error { _, err := w.svc.Resources(ctx, "", "galaxy", "x"); return err },
	}
	for name, check := range checks {
		invalidParam(t, name, check(), name)
	}
	_, err := w.svc.ListMessages(ctx, "", usecases.MessageFilter{Kind: "x"})
	invalidParam(t, "message kind", err, "kind")
	_, err = w.svc.ChannelMessages(ctx, "", "alphaEvents", "x")
	invalidParam(t, "channel message kind", err, "kind")
	_, err = w.svc.Resources(ctx, "", "", "x")
	invalidParam(t, "blank type", err, "type")
	if _, err := w.svc.Graph(ctx, "", usecases.GraphParams{Types: []string{"system"}, Provenances: []string{"catalog"},
		Streams: []string{"events"}, Focus: "system:alpha", Depth: 2}); err != nil {
		t.Fatalf("valid graph: %v", err)
	}
}
