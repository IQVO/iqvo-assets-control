package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

const (
	tCreated = "com.warehouse.wms.alpha.item.ItemCreated"
	tLost    = "com.warehouse.wms.alpha.item.ItemLost"
	tDone    = "com.warehouse.wes.beta.task.TaskDone"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type ids struct {
	mu sync.Mutex
	n  int
}

func (i *ids) NewID() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.n++
	return "snap-" + string(rune('a'+i.n-1))
}

type jsonDecoder struct{}

func (jsonDecoder) Decode(name string, content []byte) (landscape.Doc, error) {
	var d landscape.Doc
	if err := json.Unmarshal(content, &d); err != nil {
		return nil, errors.New(name + ": " + err.Error())
	}
	return d, nil
}

func typed(t string) landscape.Doc {
	return landscape.Doc{"payload": landscape.Doc{"properties": landscape.Doc{"type": landscape.Doc{"const": t}}}}
}

func ecosystem() landscape.Ecosystem {
	return landscape.Ecosystem{
		Repository: "IQVO/ecosystem", Ref: "develop", Commit: "ec0",
		Catalog: landscape.Catalog{
			Domains: []landscape.CatalogDomain{{ID: "wms", Name: "WMS", Summary: "s"}, {ID: "wes", Name: "WES"}},
			Contexts: []landscape.CatalogContext{
				{ID: "alpha", Subdomain: "wms", Classification: "Core", Purpose: "Holds items.", Topics: []string{"warehouse.alpha.events"}},
				{ID: "beta", Subdomain: "wes", Topics: []string{"warehouse.beta.events"}},
			},
		},
		AsyncAPI: map[string]landscape.SpecFile{
			"alpha": {Path: "specs/alpha/asyncapi.yaml", Doc: landscape.Doc{"asyncapi": "2.6.0", "channels": landscape.Doc{
				"warehouse.alpha.events": landscape.Doc{"publish": landscape.Doc{"message": landscape.Doc{"oneOf": []any{typed(tCreated), typed(tLost)}}}}}}},
			"beta": {Path: "specs/beta/asyncapi.yaml", Doc: landscape.Doc{"asyncapi": "2.6.0", "channels": landscape.Doc{
				"warehouse.alpha.events": landscape.Doc{"subscribe": landscape.Doc{"message": typed(tCreated)}},
				"warehouse.beta.events":  landscape.Doc{"publish": landscape.Doc{"message": typed(tDone)}}}}},
		},
		OpenAPI: map[string][]landscape.SpecFile{"alpha": {{Path: "specs/alpha/openapi.yaml", Doc: landscape.Doc{"openapi": "3.0.3",
			"paths": landscape.Doc{"/v1/items": landscape.Doc{"get": landscape.Doc{"operationId": "listItems"}}}}}}},
		NoConsumerReasons: map[string]string{},
		Entries: []landscape.CatalogEntry{
			{Kind: landscape.EntryUser, Path: "users/ana.mdx", Front: landscape.Doc{"id": "ana", "name": "Ana"}},
			{Kind: landscape.EntryTeam, Path: "teams/core.mdx", Front: landscape.Doc{"id": "core", "members": []any{"ana"}}},
			{Kind: landscape.EntryService, Path: "domains/wms/services/alpha/index.mdx", DomainID: "wms", Front: landscape.Doc{"id": "alpha",
				"version": "1.0.0", "owners": []any{"ana"}, "sends": []any{landscape.Doc{"id": "alpha-ItemCreated", "to": []any{landscape.Doc{"id": "alphaEvents"}}}}}},
			{Kind: landscape.EntryEvent, Path: "domains/wms/services/alpha/events/alpha-ItemCreated/index.mdx", DomainID: "wms", ServiceID: "alpha",
				Front: landscape.Doc{"id": "alpha-ItemCreated", "version": "1.0.0"}},
			{Kind: landscape.EntryEvent, Path: "domains/wms/services/alpha/events/alpha-ItemCreated/versioned/0.9.0/index.mdx", DomainID: "wms",
				ServiceID: "alpha", Versioned: "0.9.0", Front: landscape.Doc{"id": "alpha-ItemCreated", "version": "0.9.0"}},
			{Kind: landscape.EntryChannel, Path: "channels/alphaEvents/index.mdx", Front: landscape.Doc{"id": "alphaEvents", "address": "warehouse.alpha.events"}},
			{Kind: landscape.EntryFlow, Path: "flows/f1/index.mdx", Front: landscape.Doc{"id": "f1", "steps": []any{landscape.Doc{"id": "s1",
				"message": landscape.Doc{"id": "alpha-ItemCreated"}}}}},
		},
	}
}

type fetcher struct {
	mu      sync.Mutex
	eco     landscape.Ecosystem
	bundles []landscape.Bundle
	pins    []landscape.PinSet
	ecoErr  error
	repoErr error
	calls   int
}

func (f *fetcher) FetchEcosystem(context.Context) (landscape.Ecosystem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.eco, f.ecoErr
}

func (f *fetcher) FetchRepositories(context.Context) ([]landscape.Bundle, []landscape.PinSet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bundles, f.pins, f.repoErr
}

type registry struct {
	r   landscape.Registry
	err error
}

func (r registry) Registry(context.Context) (landscape.Registry, error) { return r.r, r.err }

type failingStore struct {
	*memory.Store
	saveErr   error
	failedErr error
	loads     int
	loadNil   bool
}

func (s *failingStore) SaveCompleted(ctx context.Context, sn *snapshot.Snapshot, m *fleet.Model) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	return s.Store.SaveCompleted(ctx, sn, m)
}

func (s *failingStore) SaveFailed(ctx context.Context, sn *snapshot.Snapshot) error {
	if s.failedErr != nil {
		return s.failedErr
	}
	return s.Store.SaveFailed(ctx, sn)
}

func (s *failingStore) Load(ctx context.Context, id string) (*fleet.Model, error) {
	s.loads++
	if s.loadNil {
		return nil, nil
	}
	return s.Store.Load(ctx, id)
}

type world struct {
	svc     *usecases.Service
	store   *failingStore
	bundles *memory.Bundles
	fetch   *fetcher
	reg     *registry
	clock   *clock
}

func newWorld() *world {
	w := &world{store: &failingStore{Store: memory.NewStore()}, bundles: &memory.Bundles{}, clock: &clock{now: t0},
		fetch: &fetcher{eco: ecosystem(), pins: []landscape.PinSet{{Application: "beta", Repository: "IQVO/beta", Ref: "develop", Commit: "b1",
			Pins: []landscape.Pin{{Local: "x", Repo: "IQVO/alpha", Path: "apis/openapi.yaml"}}}},
			bundles: []landscape.Bundle{{Application: "beta", Version: "1.0.0", Repository: "IQVO/beta", Ref: "develop", Commit: "b1",
				Path: "system/1.0.0", Files: map[string]landscape.Doc{
					landscape.BundleApplicationFile: {"application": landscape.Doc{"name": "Beta"}},
					landscape.BundleInteractionsFile: {"interactions": []any{landscape.Doc{"id": "call", "technology": "rest",
						"operation": landscape.Doc{"asset": "alpha/openapi", "id": "createItem"}}}},
				}}}},
		reg: &registry{r: landscape.Registry{Domains: []landscape.Domain{{ID: "ox", Name: "Operator Experience"}},
			Applications: []landscape.RegisteredApplication{{ID: "console", Kind: landscape.KindExperience, DomainID: "ox"}}}},
	}
	cfg := usecases.DefaultConfig()
	cfg.Retention = 2
	svc, err := usecases.New(cfg, usecases.Deps{Snapshots: w.store, Models: w.store, Fetcher: w.fetch, Registry: w.reg,
		Bundles: w.bundles, Decoder: jsonDecoder{}, Clock: w.clock, IDs: &ids{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		panic(err)
	}
	w.svc = svc
	return w
}

// imported runs one complete import and returns its snapshot id.
func (w *world) imported() string {
	ctx := context.Background()
	v, _, err := w.svc.RequestImport(ctx, "")
	if err != nil {
		panic(err)
	}
	w.clock.Advance(time.Second)
	if claimed, err := w.svc.RunNextImport(ctx); err != nil || !claimed {
		panic(err)
	}
	w.clock.Advance(time.Minute)
	return v.ID
}

// same fails the test when got and want differ (reflect.DeepEqual).
func same(t *testing.T, label string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %#v\nwant %#v", label, got, want)
	}
}
