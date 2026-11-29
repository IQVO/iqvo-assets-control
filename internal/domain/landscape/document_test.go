package landscape

import (
	"reflect"
	"testing"
)

func TestTypeParts(t *testing.T) {
	cases := []struct {
		in                string
		seg, entity, name string
		ok                bool
	}{
		{"com.warehouse.wms.inventory-storage.stock.StockAdjusted", "inventory-storage", "stock", "StockAdjusted", true},
		{"com.retailnetwork.commerce.delivery-promise.promise.PromiseMade", "delivery-promise", "promise", "PromiseMade", true},
		// the fleet standard's breaking-version suffix stays in the type, not in the event's name
		{"com.warehouse.wes.network-fulfillment.networkorder.NetworkOrderAcknowledged.v2", "network-fulfillment", "networkorder", "NetworkOrderAcknowledged", true},
		{"com.warehouse.wms.a.b.Event.v10", "a", "b", "Event", true},
		{"com.warehouse.wms.a.b.Event.V2", "", "", "", false},
		{"com.warehouse.wms.a.b.Event.v", "", "", "", false},
		{"com.warehouse.wms.a.b.Event.v2x", "", "", "", false},
		{"com.warehouse.wms.a.b.Event.v2.v3", "", "", "", false},
		{"com.warehouse.wms.a.b.Event.2", "", "", "", false},
		{"com.warehouse.wms.a.b.lowercase", "", "", "", false},
		{"org.warehouse.wms.a.b.Event", "", "", "", false},
		{"com.warehouse.wms.a.b.Event.extra", "", "", "", false},
		{"xcom.warehouse.wms.a.b.Event", "", "", "", false},
		{"com.other.wms.a.b.Event", "", "", "", false},
	}
	for _, tc := range cases {
		seg, entity, name, ok := TypeParts(tc.in)
		if seg != tc.seg || entity != tc.entity || name != tc.name || ok != tc.ok {
			t.Fatalf("TypeParts(%q) = %q %q %q %v", tc.in, seg, entity, name, ok)
		}
	}
}

func TestResolveRef(t *testing.T) {
	doc := Doc{"a": Doc{"b/c": Doc{"d~e": 1}, "list": []any{1}}}
	if v, ok := resolveRef(doc, "#/a/b~1c/d~0e"); !ok || v != 1 {
		t.Fatalf("escaped pointer = %v %v", v, ok)
	}
	for _, ref := range []string{"#/a/missing", "other.yaml#/a", "#/a/list/0", "a/b"} {
		if _, ok := resolveRef(doc, ref); ok {
			t.Fatalf("%q resolved", ref)
		}
	}
	if got := deref(doc, Doc{"$ref": "#/a"}); got["list"] == nil {
		t.Fatalf("deref = %v", got)
	}
	if got := deref(doc, Doc{"x": 1}); got["x"] != 1 {
		t.Fatalf("deref of a plain object = %v", got)
	}
	if got := deref(doc, Doc{"$ref": "#/nope"}); got != nil {
		t.Fatalf("deref of a broken ref = %v", got)
	}
}

func TestStructuralTypes(t *testing.T) {
	doc := Doc{"components": Doc{
		"S":    Doc{"properties": Doc{"type": Doc{"const": tCreated}}},
		"Loop": Doc{"items": Doc{"$ref": "#/components/Loop"}, "type": tDeleted},
	}}
	msg := Doc{
		"description": tLost, "summary": tLost, "title": tLost,
		"payload":   Doc{"allOf": []any{Doc{"$ref": "#/components/S"}, Doc{"$ref": "#/components/S"}}},
		"headers":   Doc{"type": Doc{"enum": []any{tArchived, tShippedV2, "not-a-type", 3}}},
		"examples":  []any{Doc{"payload": Doc{"type": tCounted}}},
		"loop":      Doc{"$ref": "#/components/Loop"},
		"junk":      Doc{"type": Doc{"const": "com.warehouse.short"}},
		"plain":     Doc{"type": "string"},
		"malformed": Doc{"type": Doc{"const": "com.warehouse.wms.a.b.Event.v"}},
	}
	got := structuralTypes(msg, doc)
	want := []string{tArchived, tCounted, tCreated, tDeleted, tShippedV2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("structuralTypes = %v, want %v (prose skipped, refs followed once, cycles safe)", got, want)
	}
	if got := structuralTypes(nil, doc); len(got) != 0 {
		t.Fatalf("nil node = %v", got)
	}
}

func TestChannelMessages(t *testing.T) {
	doc := Doc{"components": Doc{"messages": Doc{"M": Doc{"name": "ref"}, "One": Doc{"oneOf": []any{Doc{"name": "nested"}}}}}}
	body := Doc{
		"publish":   Doc{"message": Doc{"oneOf": []any{Doc{"$ref": "#/components/messages/M"}, Doc{"name": "inline"}, "junk"}}},
		"subscribe": Doc{"message": Doc{"$ref": "#/components/messages/One"}},
		"messages":  Doc{"b": Doc{"name": "b"}, "a": Doc{"name": "a"}, "broken": Doc{"$ref": "#/nope"}},
	}
	var names []string
	for _, m := range channelMessages(body, doc) {
		if n, ok := m["name"].(string); ok {
			names = append(names, n)
		} else {
			names = append(names, "<oneOf>")
		}
	}
	// a $ref'd message is taken as is (its oneOf is not expanded), like the orphan sensor
	if want := []string{"ref", "inline", "<oneOf>", "a", "b"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("messages = %v, want %v", names, want)
	}
	if got := channelMessages(Doc{}, doc); len(got) != 0 {
		t.Fatalf("empty channel = %v", got)
	}
}

func TestChannelAddress(t *testing.T) {
	if got := channelAddress("key", Doc{"address": "topic"}); got != "topic" {
		t.Fatalf("address = %q", got)
	}
	if got := channelAddress("key", Doc{"address": nil}); got != "key" {
		t.Fatalf("null address = %q", got)
	}
	if got := channelAddress("key", Doc{}); got != "key" {
		t.Fatalf("no address = %q", got)
	}
}

func TestSmallHelpers(t *testing.T) {
	if got := strs([]any{"a", "", 1, "b"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("strs = %v", got)
	}
	if got := uniqueSorted([]string{"b", "a", "", "b"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("uniqueSorted = %v", got)
	}
	if !contains([]string{"a"}, "a") || contains([]string{"a"}, "b") || contains(nil, "") {
		t.Fatal("contains")
	}
	if str(1) != "" || obj("x") != nil || list(Doc{}) != nil {
		t.Fatal("typed accessors")
	}
}
