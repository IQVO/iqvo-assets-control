package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

type specItem struct {
	fleet.SpecificationRef
	URI string `json:"uri"`
}

type specPayload struct {
	Snapshot      usecases.SnapshotRef   `json:"snapshot"`
	Specification fleet.SpecificationRef `json:"specification"`
	Document      string                 `json:"document"`
	Truncated     bool                   `json:"truncated"`
	Notice        string                 `json:"notice"`
}

func TestListSpecifications(t *testing.T) {
	h := newHarness(t)
	var got list[specItem]
	h.structured("list_specifications", `{"system_id":"warehouse-planning"}`, &got)
	if got.Snapshot.ID != h.world.snapshot || len(got.Items) != 5 {
		t.Fatalf("list = %+v", got)
	}
	for _, it := range got.Items {
		if it.Integrity != fleet.IntegrityVerified || it.URI != "iqvo-assets-control://systems/warehouse-planning/specifications/"+it.Kind {
			t.Fatalf("item %+v", it)
		}
	}
	if msg := h.failure("list_specifications", `{"system_id":"nope"}`); !strings.HasPrefix(msg, "system-not-found") {
		t.Fatalf("unknown system: %s", msg)
	}
	if msg := h.failure("list_specifications", `{"system_id":" "}`); !strings.HasPrefix(msg, "invalid-parameter") {
		t.Fatalf("blank system: %s", msg)
	}
}

func TestGetSpecificationAnswersJSONText(t *testing.T) {
	h := newHarness(t)
	var card specPayload
	h.structured("get_specification", `{"system_id":"warehouse-planning","kind":"mcp-server-card"}`, &card)
	if card.Truncated || card.Notice != "" || !json.Valid([]byte(card.Document)) || card.Specification.Source != fleet.SourceBundle {
		t.Fatalf("card = %+v", card)
	}
	var api specPayload
	h.structured("get_specification", `{"system_id":"warehouse-planning","kind":"openapi","snapshot":"`+h.world.snapshot+`"}`, &api)
	var doc map[string]any
	if err := json.Unmarshal([]byte(api.Document), &doc); err != nil || doc["openapi"] == nil {
		t.Fatalf("a YAML document is converted to JSON: %v %.120s", err, api.Document)
	}
	// the ecosystem's AsyncAPI copy of product-master (~117 KiB as JSON) is over a 64 KiB cap
	defer inboundmcp.SetSpecificationCap(64 << 10)()
	var big specPayload
	h.structured("get_specification", `{"system_id":"product-master","kind":"asyncapi","source":"ecosystem"}`, &big)
	if !big.Truncated || len(big.Document) > 64<<10 || len(big.Document) < 64<<10-4 || !utf8.ValidString(big.Document) ||
		!strings.Contains(big.Notice, "GET /v1/systems/product-master/specifications/asyncapi") ||
		!strings.Contains(big.Notice, "iqvo-assets-control://systems/product-master/specifications/asyncapi") {
		t.Fatalf("truncated = %v, %d bytes, notice %q", big.Truncated, len(big.Document), big.Notice)
	}
	for args, slug := range map[string]string{
		`{"system_id":"warehouse-planning","kind":" "}`:                         "invalid-parameter",
		`{"system_id":"warehouse-planning","kind":"wsdl"}`:                      "invalid-parameter",
		`{"system_id":"warehouse-planning","kind":"openapi","source":"git"}`:    "invalid-parameter",
		`{"system_id":"warehouse-planning","kind":"openapi","path":"a\nb"}`:     "invalid-parameter",
		`{"system_id":"product-master","kind":"a2a-agent-card"}`:                "specification-not-found",
		`{"system_id":"warehouse-planning","kind":"openapi","snapshot":"nope"}`: "snapshot-not-found",
		`{"system_id":" ","kind":"openapi"}`:                                    "invalid-parameter",
	} {
		if msg := h.failure("get_specification", args); !strings.HasPrefix(msg, slug) {
			t.Errorf("%s: %s, want %s", args, msg, slug)
		}
	}
}

func TestTheSpecificationResource(t *testing.T) {
	h := newHarness(t)
	res, err := readResource(t, h.session, "iqvo-assets-control://systems/product-master/specifications/asyncapi")
	if err != nil || len(res.Contents) != 1 || res.Contents[0].MIMEType != "application/json" {
		t.Fatalf("read = %+v %v", res, err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Contents[0].Text), &doc); err != nil || doc["asyncapi"] == nil {
		t.Fatalf("the resource is the whole document as JSON: %v", err)
	}
	for uri, want := range map[string]string{
		"iqvo-assets-control://systems/product-master/specifications/a2a-agent-card": "specification-not-found",
		"iqvo-assets-control://systems/product-master/specifications/wsdl":           "invalid-parameter",
		"iqvo-assets-control://systems/nope/specifications/openapi":                  "system-not-found",
	} {
		if _, err := readResource(t, h.session, uri); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want %s", uri, err, want)
		}
	}
	for _, uri := range []string{"iqvo-assets-control://systems//specifications/openapi", "other://systems/x/specifications/openapi",
		"iqvo-assets-control://systems/x/specifications/"} {
		if _, err := readResource(t, h.session, uri); err == nil {
			t.Errorf("%s must not resolve", uri)
		}
	}
}

func (brokenReads) GetSpecification(context.Context, string, string, usecases.SpecificationQuery) (usecases.SpecificationDocument, error) {
	return usecases.SpecificationDocument{}, errInfra
}

func TestTheSpecificationResourceWithABrokenStore(t *testing.T) {
	if _, err := readResource(t, connect(t, brokenReads{}), "iqvo-assets-control://systems/x/specifications/openapi"); err == nil ||
		!strings.Contains(err.Error(), "internal-error") || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("a broken store = %v", err)
	}
}
