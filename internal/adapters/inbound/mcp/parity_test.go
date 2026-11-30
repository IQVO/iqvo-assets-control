package mcp_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// The read-parity tools of ADR 0007 answer what the REST reads answer, page like them and fail with
// the same slugs.

type page struct {
	Collection string           `json:"collection"`
	Relation   string           `json:"relation"`
	Of         map[string]any   `json:"of"`
	Snapshot   map[string]any   `json:"snapshot"`
	Items      []map[string]any `json:"items"`
	NextCursor string           `json:"nextCursor"`
	Page       *struct {
		Limit int `json:"limit"`
	} `json:"page"`
}

func itemIDs(items []map[string]any) []string {
	out := []string{}
	for _, it := range items {
		switch {
		case it["id"] != nil:
			out = append(out, it["id"].(string))
		case it["version"] != nil:
			out = append(out, it["version"].(string))
		case it["relationshipId"] != nil:
			out = append(out, it["relationshipId"].(string)+"|"+it["direction"].(string))
		}
	}
	return out
}

func (h *harness) page(name, args string) page {
	h.t.Helper()
	var p page
	h.structured(name, args, &p)
	return p
}

// walkMessages walks list_resources(messages) limit at a time and answers the ids in order.
func walkMessages(h *harness, limit int) []string {
	h.t.Helper()
	var walked []string
	cursor := ""
	for {
		p := h.page("list_resources", `{"collection":"messages","limit":`+strconv.Itoa(limit)+`,"cursor":"`+cursor+`"}`)
		if p.Page == nil || p.Page.Limit != limit || len(p.Items) > limit {
			h.t.Fatalf("page = %+v", p.Page)
		}
		walked = append(walked, itemIDs(p.Items)...)
		if cursor = p.NextCursor; cursor == "" {
			return walked
		}
	}
}

func TestListResourcesCoversEveryCollection(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	counts := map[string]int{}
	for _, c := range []string{"domains", "systems", "services", "messages", "channels", "flows", "entities", "owners", "findings", "snapshots"} {
		p := h.page("list_resources", `{"collection":"`+c+`"}`)
		if p.Collection != c || len(p.Items) == 0 || p.Page != nil || p.NextCursor != "" {
			t.Fatalf("%s = %d items, page %+v", c, len(p.Items), p.Page)
		}
		counts[c] = len(p.Items)
	}
	msgs, _ := h.world.reader.ListMessages(ctx, "", usecases.MessageFilter{})
	if counts["messages"] != len(msgs.Items) || counts["snapshots"] != 1 {
		t.Fatalf("counts = %v, %d messages", counts, len(msgs.Items))
	}
	filtered := h.page("list_resources", `{"collection":"services","system":"product-master","kind":"api"}`)
	if strings.Join(itemIDs(filtered.Items), ",") != "product-master" {
		t.Fatalf("filtered services = %v", itemIDs(filtered.Items))
	}
	// a walk 7 at a time visits every message once, in order
	walked := walkMessages(h, 7)
	all := h.page("list_resources", `{"collection":"messages"}`)
	if strings.Join(walked, ",") != strings.Join(itemIDs(all.Items), ",") {
		t.Fatalf("walk %d ids, list %d", len(walked), len(all.Items))
	}
	if s := h.page("list_resources", `{"collection":"snapshots","limit":1}`); len(s.Items) != 1 || s.Items[0]["id"] != h.world.snapshot {
		t.Fatalf("snapshots page = %+v", s)
	}
}

func TestParityToolsRefuseBadArguments(t *testing.T) {
	h := newHarness(t)
	for args, want := range map[string]string{
		`{"collection":"galaxies"}`:                    "invalid-parameter: collection: must be one of",
		`{"collection":"domains","kind":"api"}`:        "invalid-parameter: kind: does not filter domains",
		`{"collection":"systems","scope":"bogus"}`:     "invalid-parameter: scope: must be one of internal, external",
		`{"collection":"messages","kind":"bogus"}`:     "invalid-parameter: kind: must be one of event, command, query",
		`{"collection":"findings","severity":"loud"}`:  "invalid-parameter: severity:",
		`{"collection":"systems","limit":501}`:         "invalid-parameter: limit: must be between 1 and 500",
		`{"collection":"systems","cursor":"%%"}`:       "invalid-parameter: cursor:",
		`{"collection":"systems","snapshot":"nope"}`:   "snapshot-not-found",
		`{"collection":"systems","q":"a\u0000b"}`:      "invalid-parameter: q: holds a control character",
		`{"collection":"snapshots","cursor":"bm9wZQ"}`: "invalid-parameter: cursor:",
	} {
		if got := h.failure("list_resources", args); !strings.HasPrefix(got, want) {
			t.Errorf("list_resources %s = %q, want %q", args, got, want)
		}
	}
	for args, want := range map[string]string{
		`{"collection":"galaxies","id":"x"}`:                                                  "invalid-parameter: collection:",
		`{"collection":"systems","id":" "}`:                                                   "invalid-parameter: id: is required",
		`{"collection":"systems","id":"x","version":"1"}`:                                     "invalid-parameter: version: does not filter systems",
		`{"collection":"messages","id":"x","version":"a\u0007"}`:                              "invalid-parameter: version:",
		`{"collection":"systems","id":"nope"}`:                                                "system-not-found",
		`{"collection":"snapshots","id":"nope"}`:                                              "snapshot-not-found",
		`{"collection":"owners","id":"nope"}`:                                                 "owner-not-found",
		`{"collection":"channels","id":"nope"}`:                                               "channel-not-found",
		`{"collection":"messages","id":"product-master-ProductClassified","version":"9.9.9"}`: "message-not-found",
	} {
		if got := h.failure("get_resource", args); !strings.HasPrefix(got, want) {
			t.Errorf("get_resource %s = %q, want %q", args, got, want)
		}
	}
}

func TestGetResourceReadsEveryCollection(t *testing.T) {
	h := newHarness(t)
	for c, id := range map[string]string{"domains": "wms", "systems": "product-master", "services": "product-master",
		"messages": "product-master-ProductClassified", "channels": "warehouse.product-master.events", "flows": "",
		"entities": "product-master.product", "owners": "claudioed", "snapshots": h.world.snapshot} {
		if c == "flows" {
			id = h.page("list_resources", `{"collection":"flows","limit":1}`).Items[0]["id"].(string)
		}
		var out struct {
			Collection string         `json:"collection"`
			Resource   map[string]any `json:"resource"`
		}
		h.structured("get_resource", `{"collection":"`+c+`","id":"`+id+`"}`, &out)
		if out.Collection != c || out.Resource["id"] == nil {
			t.Fatalf("%s/%s = %+v", c, id, out)
		}
	}
	var msg struct {
		Resource map[string]any `json:"resource"`
	}
	h.structured("get_resource", `{"collection":"messages","id":"product-master-ProductClassified","version":"1.0.0"}`, &msg)
	if msg.Resource["id"] != pmClassified {
		t.Fatalf("by catalog id and version = %v", msg.Resource["id"])
	}
}

func TestListRelatedCoversEverySubCollection(t *testing.T) {
	h := newHarness(t)
	cases := map[string]string{
		`{"collection":"systems","id":"product-master","relation":"services"}`:                     "product-master",
		`{"collection":"systems","id":"product-master","relation":"services","kind":"api"}`:        "product-master",
		`{"collection":"services","id":"product-master-api","relation":"interfaces"}`:              "product-master,product-master-api",
		`{"collection":"messages","id":"product-master-ProductClassified","relation":"versions"}`:  "1.0.0,1.1.0",
		`{"collection":"messages","id":"product-master-ProductClassified","relation":"producers"}`: "product-master",
	}
	for args, want := range cases {
		if got := strings.Join(itemIDs(h.page("list_related", args).Items), ","); got != want {
			t.Errorf("list_related %s = %q, want %q", args, got, want)
		}
	}
	v := h.page("list_related", `{"collection":"messages","id":"product-master-ProductClassified","relation":"consumers"}`)
	if v.Of["id"] != pmClassified || v.Relation != "consumers" || len(v.Items) == 0 {
		t.Fatalf("consumers = %+v", v)
	}
	for _, args := range []string{`{"collection":"domains","id":"wms","relation":"systems","scope":"internal"}`,
		`{"collection":"owners","id":"claudioed","relation":"systems"}`,
		`{"collection":"channels","id":"warehouse.product-master.events","relation":"messages","kind":"event"}`,
		`{"collection":"systems","id":"warehouse-planning","relation":"findings","severity":"warning"}`} {
		if p := h.page("list_related", args); len(p.Items) == 0 || p.Snapshot["id"] != h.world.snapshot {
			t.Errorf("list_related %s = %+v", args, p)
		}
	}
	whole := h.page("list_related", `{"collection":"systems","id":"product-master","relation":"relationships"}`)
	first := h.page("list_related", `{"collection":"systems","id":"product-master","relation":"relationships","limit":2}`)
	rest := h.page("list_related", `{"collection":"systems","id":"product-master","relation":"relationships","cursor":"`+first.NextCursor+`"}`)
	if first.Of["id"] != "product-master" || len(first.Items) != 2 ||
		strings.Join(append(itemIDs(first.Items), itemIDs(rest.Items)...), ",") != strings.Join(itemIDs(whole.Items), ",") {
		t.Fatalf("relationships pages = %d + %d of %d", len(first.Items), len(rest.Items), len(whole.Items))
	}
	for args, want := range map[string]string{
		`{"collection":"galaxies","id":"x","relation":"systems"}`:                             "invalid-parameter: collection:",
		`{"collection":"flows","id":"x","relation":"systems"}`:                                "invalid-parameter: relation: flows has relationships",
		`{"collection":"systems","id":"x","relation":"services","scope":"a"}`:                 "invalid-parameter: scope: does not filter systems/services",
		`{"collection":"systems","id":"nope","relation":"services"}`:                          "system-not-found",
		`{"collection":"messages","id":"nope","relation":"producers"}`:                        "message-not-found",
		`{"collection":"systems","id":"nope","relation":"relationships"}`:                     "system-not-found",
		`{"collection":"systems","id":"x","relation":"services","limit":-1}`:                  "invalid-parameter: limit:",
		`{"collection":"channels","id":"nope","relation":"messages"}`:                         "channel-not-found",
		`{"collection":"systems","id":"product-master","relation":"findings","severity":"x"}`: "invalid-parameter: severity:",
	} {
		if got := h.failure("list_related", args); !strings.HasPrefix(got, want) {
			t.Errorf("list_related %s = %q, want %q", args, got, want)
		}
	}
}

func TestContextMapAndDiff(t *testing.T) {
	h := newHarness(t)
	var cm map[string]any
	h.structured("get_context_map", `{"system_id":"product-master"}`, &cm)
	if cm["system"].(map[string]any)["id"] != "product-master" || len(cm["downstream"].([]any)) == 0 {
		t.Fatalf("context map = %v", cm)
	}
	var d map[string]any
	h.structured("diff_snapshots", `{"snapshot_id":"`+h.world.snapshot+`","against":"`+h.world.snapshot+`"}`, &d)
	if d["from"].(map[string]any)["id"] != h.world.snapshot {
		t.Fatalf("diff = %v", d)
	}
}

func TestGraphSummary(t *testing.T) {
	h := newHarness(t)
	g, _ := h.world.reader.Graph(context.Background(), "", usecases.GraphParams{Lens: "systems"})
	var s struct {
		Lens      string           `json:"lens"`
		Nodes     int              `json:"nodes"`
		Edges     int              `json:"edges"`
		NodeTypes map[string]int   `json:"nodeTypes"`
		EdgeTypes map[string]int   `json:"edgeTypes"`
		Top       []map[string]any `json:"top"`
	}
	h.structured("get_graph_summary", `{"lens":"systems","top":3}`, &s)
	if s.Lens != "systems" || s.Nodes != len(g.Nodes) || s.Edges != len(g.Edges) || s.NodeTypes["system"] == 0 ||
		s.EdgeTypes["dependsOn"] == 0 || len(s.Top) != 3 {
		t.Fatalf("summary = %+v (graph %d nodes)", s, len(g.Nodes))
	}
	first := s.Top[0]
	if first["inbound"].(float64)+first["outbound"].(float64) < s.Top[2]["inbound"].(float64)+s.Top[2]["outbound"].(float64) {
		t.Fatalf("top is not the most connected first: %v", s.Top)
	}
	h.structured("get_graph_summary", `{"focus":"system:product-master","depth":2}`, &s)
	if len(s.Top) == 0 || len(s.Top) > 15 {
		t.Fatalf("default top = %d", len(s.Top))
	}
}

func TestViewsRefuseBadArguments(t *testing.T) {
	h := newHarness(t)
	for tool, cases := range map[string]map[string]string{
		"get_context_map":   {`{"system_id":"nope"}`: "system-not-found", `{"system_id":""}`: "invalid-parameter: system_id"},
		"get_graph_summary": {`{"top":51}`: "invalid-parameter: top", `{"depth":4}`: "invalid-parameter: depth", `{"lens":"galaxy"}`: "invalid-parameter: lens", `{"types":["bogus"]}`: "invalid-parameter: types", `{"focus":"a\u0001"}`: "invalid-parameter: focus", `{"snapshot":"a\u0001"}`: "invalid-parameter: snapshot"},
		"diff_snapshots":    {`{"snapshot_id":""}`: "invalid-parameter: snapshot_id", `{"snapshot_id":"` + h.world.snapshot + `"}`: "snapshot-not-found", `{"snapshot_id":"x","against":"a\u0001"}`: "invalid-parameter: against"},
	} {
		for args, want := range cases {
			if got := h.failure(tool, args); !strings.HasPrefix(got, want) {
				t.Errorf("%s %s = %q, want %q", tool, args, got, want)
			}
		}
	}
}

// failingRefresh is a refresher whose store is down.
type failingRefresh struct{}

func (failingRefresh) RequestImportInitiatedBy(context.Context, string, snapshot.Initiator) (usecases.SnapshotView, bool, error) {
	return usecases.SnapshotView{}, false, errors.New("dial tcp 10.0.0.7:5432: password=hunter2")
}

func TestRequestSnapshotRefreshQueuesAnAttributedImport(t *testing.T) {
	w := newWorld(t)
	requests, err := usecases.NewSnapshotRequester(w.store, system.Clock{}, system.IDs{})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, session: connectDeps(t, inboundmcp.Deps{Reads: w.reader, Refresh: requests, Version: testVersion}), world: w}
	var out struct {
		Snapshot struct {
			ID          string            `json:"id"`
			Status      string            `json:"status"`
			InitiatedBy map[string]string `json:"initiatedBy"`
		} `json:"snapshot"`
		Replayed bool   `json:"replayed"`
		Location string `json:"location"`
	}
	h.structured("request_snapshot_refresh", `{"idempotency_key":"refresh-1","initiated_by":"agent:ops-agent"}`, &out)
	if out.Snapshot.Status != "pending" || out.Replayed || out.Location != "/v1/snapshots/"+out.Snapshot.ID ||
		out.Snapshot.InitiatedBy["name"] != "agent:ops-agent" || out.Snapshot.InitiatedBy["via"] != "mcp" {
		t.Fatalf("refresh = %+v", out)
	}
	first := out.Snapshot.ID
	h.structured("request_snapshot_refresh", `{"idempotency_key":"refresh-1"}`, &out)
	if !out.Replayed || out.Snapshot.ID != first {
		t.Fatalf("replay = %+v", out)
	}
	h.structured("request_snapshot_refresh", `{"idempotency_key":"refresh-2"}`, &out)
	if out.Replayed || out.Snapshot.ID != first || out.Snapshot.InitiatedBy["name"] != "agent:ops-agent" {
		t.Fatalf("a request while one is pending joins it: %+v", out)
	}
	var listed page
	h.structured("list_resources", `{"collection":"snapshots"}`, &listed)
	if listed.Items[0]["id"] != first || listed.Items[0]["status"] != "pending" {
		t.Fatalf("the snapshot list shows it: %v", listed.Items[0])
	}
}

func TestRequestSnapshotRefreshFailsSafely(t *testing.T) {
	w := newWorld(t)
	requests, err := usecases.NewSnapshotRequester(w.store, system.Clock{}, system.IDs{})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, session: connectDeps(t, inboundmcp.Deps{Reads: w.reader, Refresh: requests, Version: testVersion}), world: w}
	for args, want := range map[string]string{
		`{"idempotency_key":""}`:                                 "invalid-parameter: idempotency_key: is required",
		`{"idempotency_key":"` + strings.Repeat("k", 129) + `"}`: "invalid-parameter: idempotency_key: is longer",
		`{"idempotency_key":"é"}`:                                "invalid-parameter: idempotency_key: must be printable ASCII",
		`{"idempotency_key":"k","initiated_by":"a\nb"}`:          "invalid-parameter: initiated_by",
	} {
		if got := h.failure("request_snapshot_refresh", args); !strings.HasPrefix(got, want) {
			t.Errorf("request_snapshot_refresh %s = %q, want %q", args, got, want)
		}
	}
	unwired := newHarness(t)
	if got := unwired.failure("request_snapshot_refresh", `{"idempotency_key":"k"}`); !strings.HasPrefix(got, "internal-error") {
		t.Fatalf("without the import queue = %q", got)
	}
	broken := &harness{t: t, session: connectDeps(t, inboundmcp.Deps{Reads: w.reader, Refresh: failingRefresh{}, Version: testVersion})}
	if got := broken.failure("request_snapshot_refresh", `{"idempotency_key":"k"}`); got != "internal-error: an unexpected internal error occurred" {
		t.Fatalf("a store failure leaks: %q", got)
	}
}
