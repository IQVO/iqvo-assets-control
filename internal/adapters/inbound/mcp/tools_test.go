package mcp_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The thirteen tools over one import of the fakegithub fixture fleet, through the SAME
// usecases.Reader the REST adapter reads through.

const (
	pmRegistered = "com.warehouse.wms.product-master.product.ProductRegistered"
	pmClassified = "com.warehouse.wms.product-master.product.ProductClassified"
)

type list[T any] struct {
	Snapshot usecases.SnapshotRef `json:"snapshot"`
	Items    []T                  `json:"items"`
}

func ids[T any](items []T, id func(T) string) []string {
	out := []string{}
	for _, x := range items {
		out = append(out, id(x))
	}
	return out
}

func contains(t *testing.T, label string, got []string, want ...string) {
	t.Helper()
	for _, w := range want {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			t.Fatalf("%s: %v does not hold %s", label, got, w)
		}
	}
}

func TestListDomainsAndSystems(t *testing.T) {
	h := newHarness(t)
	var domains list[fleet.Domain]
	h.structured("list_domains", `{}`, &domains)
	if domains.Snapshot.ID != h.world.snapshot {
		t.Fatalf("answered from snapshot %q, want the latest %q", domains.Snapshot.ID, h.world.snapshot)
	}
	contains(t, "domains", ids(domains.Items, func(d fleet.Domain) string { return d.ID }), "wms", "wes", "storefront", "platform")
	var wms list[fleet.System]
	h.structured("list_systems", `{"domain":"wms"}`, &wms)
	for _, s := range wms.Items {
		if s.Domain.ID != "wms" {
			t.Fatalf("domain filter leaked %s of %s", s.ID, s.Domain.ID)
		}
	}
	contains(t, "wms systems", ids(wms.Items, func(s fleet.System) string { return s.ID }), "product-master")
	var q list[fleet.System]
	h.structured("list_systems", `{"q":"  product-ma ","scope":"internal"}`, &q)
	if got := ids(q.Items, func(s fleet.System) string { return s.ID }); strings.Join(got, ",") != "product-master" {
		t.Fatalf("q filter = %v", got)
	}
	var external list[fleet.System]
	h.structured("list_systems", `{"scope":"external"}`, &external)
	for _, s := range external.Items {
		if s.Scope != fleet.ScopeExternal {
			t.Fatalf("scope filter leaked %s (%s)", s.ID, s.Scope)
		}
	}
}

func TestGetSystemServiceAndFlow(t *testing.T) {
	h := newHarness(t)
	var s fleet.System
	h.structured("get_system", `{"id":"product-master"}`, &s)
	if s.ID != "product-master" || s.Domain.ID != "wms" || len(s.DependedOnBy) == 0 || s.DependedOnBy[0].System.ID != "slotting-optimization" {
		t.Fatalf("get_system = %+v", s)
	}
	var svc fleet.Service
	h.structured("get_service", `{"id":"product-master-api"}`, &svc)
	if svc.ID != "product-master" || svc.Kind != fleet.ServiceContext || svc.System.ID != "product-master" || len(svc.Receives) == 0 ||
		len(svc.Interfaces) != 2 {
		t.Fatalf("get_service = %+v", svc)
	}
	var f fleet.Flow
	h.structured("get_flow", `{"id":"capacity-plan-publication"}`, &f)
	if f.ID != "capacity-plan-publication" || len(f.Steps) != 6 || f.Source != "derived" ||
		f.Steps[0].Title != "Capacity planner calls publish a DRAFT CapacityPlan on Warehouse Planning" || f.Steps[0].UseCase != "PublishCapacityPlan" {
		t.Fatalf("get_flow = %+v", f)
	}
}

func TestGetMessageByTypeCatalogIDAndVersion(t *testing.T) {
	h := newHarness(t)
	var m fleet.Message
	h.structured("get_message", `{"id":"`+pmRegistered+`"}`, &m)
	if m.Kind != fleet.TypeEvent || m.System.ID != "product-master" || len(m.Channels) == 0 {
		t.Fatalf("get_message = %+v", m)
	}
	var byCatalog fleet.Message
	h.structured("get_message", `{"id":"product-master-ProductRegistered","version":"1.1.0"}`, &byCatalog)
	if byCatalog.ID != pmRegistered {
		t.Fatalf("the catalog id resolves to %q", byCatalog.ID)
	}
	if got := h.failure("get_message", `{"id":"`+pmRegistered+`","version":"9.9.9"}`); !strings.HasPrefix(got, "message-not-found: ") {
		t.Fatalf("an unknown version = %q", got)
	}
}

func TestListChannels(t *testing.T) {
	h := newHarness(t)
	var channels list[fleet.Channel]
	h.structured("list_channels", `{}`, &channels)
	contains(t, "channels", ids(channels.Items, func(c fleet.Channel) string { return c.ID }), "warehouse.product-master.events")
}

func TestFindProducersAndConsumers(t *testing.T) {
	h := newHarness(t)
	var p struct {
		Message   fleet.Ref   `json:"message"`
		Producers []fleet.Ref `json:"producers"`
	}
	h.structured("find_producers", `{"message_id":"`+pmRegistered+`"}`, &p)
	if p.Message.ID != pmRegistered || len(p.Producers) != 1 || p.Producers[0].ID != "product-master" {
		t.Fatalf("find_producers = %+v", p)
	}
	var c struct {
		Message   fleet.Ref   `json:"message"`
		Consumers []fleet.Ref `json:"consumers"`
	}
	h.structured("find_consumers", `{"message_id":"`+pmClassified+`"}`, &c)
	contains(t, "consumers", ids(c.Consumers, func(r fleet.Ref) string { return r.ID }), "slotting-optimization")
	h.structured("find_consumers", `{"message_id":"`+pmRegistered+`"}`, &c)
	if c.Consumers == nil || len(c.Consumers) != 0 {
		t.Fatalf("an orphan event has an empty consumer list, got %#v", c.Consumers)
	}
	if got := h.failure("find_producers", `{"message_id":"com.nope.Nothing"}`); !strings.HasPrefix(got, "message-not-found: ") {
		t.Fatalf("an unknown message = %q", got)
	}
}

func TestGetResourcesAndImpact(t *testing.T) {
	h := newHarness(t)
	var rv usecases.ResourcesView
	h.structured("get_resources", `{"type":"system","id":"product-master"}`, &rv)
	rels := ids(rv.Items, func(r fleet.ResourcesRow) string { return r.Relationship + " " + r.Resource.ID })
	contains(t, "resources", rels, "Contains product-master", "Depended on by slotting-optimization")
	var near, far usecases.ImpactView
	h.structured("get_impact", `{"target":"system:product-master","depth":1}`, &near)
	h.structured("get_impact", `{"target":"system:product-master"}`, &far)
	affected := func(v usecases.ImpactView) []string {
		return ids(v.Affected, func(a fleet.Affected) string { return a.Resource.ID })
	}
	if strings.Join(affected(near), ",") != "slotting-optimization" ||
		strings.Join(affected(far), ",") != "slotting-optimization,pick-face-replenishment" {
		t.Fatalf("impact depth 1 = %v, default = %v", affected(near), affected(far))
	}
}

func TestListFindingsAndSearch(t *testing.T) {
	h := newHarness(t)
	var fs list[fleet.Finding]
	h.structured("list_findings", `{"system":"product-master","severity":"warning","code":"ORPHAN_EVENT"}`, &fs)
	if len(fs.Items) == 0 {
		t.Fatal("product-master has orphan events")
	}
	for _, f := range fs.Items {
		if f.Code != "ORPHAN_EVENT" || f.Severity != fleet.SeverityWarning || f.System == nil || f.System.ID != "product-master" {
			t.Fatalf("filters leaked %+v", f)
		}
	}
	var hits list[fleet.SearchHit]
	h.structured("search", `{"q":"product-master"}`, &hits)
	if len(hits.Items) == 0 || hits.Items[0].Type+":"+hits.Items[0].ID != "system:product-master" {
		t.Fatalf("search = %+v", hits.Items)
	}
}

func TestSnapshotSelector(t *testing.T) {
	h := newHarness(t)
	for _, sel := range []string{h.world.snapshot, "latest", " latest "} {
		var s fleet.System
		h.structured("get_system", `{"id":"product-master","snapshot":"`+sel+`"}`, &s)
	}
	for _, tool := range []string{"list_domains", "list_channels", "list_systems", "list_findings"} {
		if got := h.failure(tool, `{"snapshot":"no-such-snapshot"}`); !strings.HasPrefix(got, "snapshot-not-found: ") {
			t.Fatalf("%s on an unknown snapshot = %q", tool, got)
		}
	}
}

func TestUnknownIDsAreNotFound(t *testing.T) {
	h := newHarness(t)
	for _, c := range []struct{ tool, args, slug string }{
		{"get_system", `{"id":"nope"}`, "system-not-found"},
		{"get_service", `{"id":"nope"}`, "service-not-found"},
		{"get_flow", `{"id":"nope"}`, "flow-not-found"},
		{"get_message", `{"id":"nope"}`, "message-not-found"},
		{"find_consumers", `{"message_id":"nope"}`, "message-not-found"},
		{"get_resources", `{"type":"service","id":"nope"}`, "service-not-found"},
		{"get_impact", `{"target":"system:nope"}`, "system-not-found"},
		{"list_systems", `{"domain":"nope"}`, "domain-not-found"},
		{"list_findings", `{"system":"nope"}`, "system-not-found"},
	} {
		if got := h.failure(c.tool, c.args); !strings.HasPrefix(got, c.slug+": ") {
			t.Errorf("%s %s = %q, want %s", c.tool, c.args, got, c.slug)
		}
	}
}

func TestInvalidArgumentsAreRefused(t *testing.T) {
	h := newHarness(t)
	long := strings.Repeat("x", 513)
	for _, c := range []struct{ tool, args, want string }{
		{"get_system", `{"id":"  "}`, "id: is required"},
		{"get_system", `{"id":"a\u0007b"}`, "id: holds a control character"},
		{"get_system", `{"id":"` + long + `"}`, "id: is longer than 512 characters"},
		{"get_system", `{"id":"x","snapshot":"` + long + `"}`, "snapshot: is longer"},
		{"get_message", `{"id":"x","version":"a\nb"}`, "version: holds a control character"},
		{"find_producers", `{"message_id":""}`, "message_id: is required"},
		{"list_systems", `{"scope":"public"}`, "scope: must be one of internal, external"},
		{"list_systems", `{"domain":"` + long + `"}`, "domain: is longer"},
		{"list_findings", `{"severity":"fatal"}`, "severity: must be one of error, warning, info"},
		{"list_findings", `{"code":"orphan"}`, "code: must be a finding code"},
		{"list_findings", `{"system":"a\tb"}`, "system: holds a control character"},
		{"get_resources", `{"type":"","id":"x"}`, "type: is required"},
		{"get_resources", `{"type":"bogus","id":"x"}`, "type: must be one of domain"},
		{"get_resources", `{"type":"system","id":""}`, "id: is required"},
		{"get_impact", `{"target":"nope"}`, "target: "},
		{"get_impact", `{"target":"flow:x"}`, "target: "},
		{"get_impact", `{"target":"system:a","depth":7}`, "depth: must be between 1 and 6"},
		{"get_impact", `{"target":"system:a","depth":-1}`, "depth: must be between 1 and 6"},
		{"search", `{"q":" "}`, "q: is required"},
	} {
		got := h.failure(c.tool, c.args)
		if !strings.HasPrefix(got, "invalid-parameter: ") || !strings.Contains(got, c.want) {
			t.Errorf("%s %s = %q, want invalid-parameter with %q", c.tool, c.args, got, c.want)
		}
	}
}

// brokenReads fails every read with an infrastructure error carrying secrets.
type brokenReads struct{ inboundmcp.Reads }

var errInfra = errors.New("dial tcp 10.0.0.7:5432: password=hunter2\nforged line")

func (brokenReads) GetSystem(context.Context, string, string) (fleet.System, error) {
	return fleet.System{}, errInfra
}

func (brokenReads) ListDomains(context.Context, string) (usecases.List[fleet.Domain], error) {
	return usecases.List[fleet.Domain]{}, errInfra
}

func TestAnUnexpectedErrorLeaksNothing(t *testing.T) {
	h := &harness{t: t, session: connect(t, brokenReads{})}
	for _, c := range [][2]string{{"get_system", `{"id":"x"}`}, {"list_domains", `{}`}, {"list_findings", `{"system":"x"}`}} {
		got := h.failure(c[0], c[1])
		if got != "internal-error: an unexpected internal error occurred" {
			t.Fatalf("%s = %q", c[0], got)
		}
	}
}
