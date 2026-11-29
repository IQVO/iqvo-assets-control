package fleet

import (
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// A catalog sends/receives entry names no technology: it is derived from the message and its owner.
func TestCatalogTechnology(t *testing.T) {
	b := &builder{services: map[string]*Service{
		"x-api": {ID: "x-api", Kind: ServiceAPI}, "x-mcp": {ID: "x-mcp", Kind: ServiceMCP},
		"x-a2a": {ID: "x-a2a", Kind: ServiceA2A}, "x": {ID: "x", Kind: ServiceEvents},
		"x-web": {ID: "x-web", Kind: ServiceWeb},
	}}
	msg := func(kind, owner string) *Message { return &Message{Kind: kind, Service: Ref{ID: owner}} }
	cases := []struct {
		name      string
		m         *Message
		onChannel bool
		want      string
	}{
		{"event", msg(TypeEvent, "x-api"), false, landscape.TechEvent},
		{"command on a channel", msg(TypeCommand, "x-api"), true, landscape.TechEvent},
		{"rest query", msg(TypeQuery, "x-api"), false, landscape.TechREST},
		{"mcp command", msg(TypeCommand, "x-mcp"), false, landscape.TechMCP},
		{"a2a command", msg(TypeCommand, "x-a2a"), false, landscape.TechA2A},
		{"events-side command", msg(TypeCommand, "x"), false, landscape.TechEvent},
		{"web owner: none invented", msg(TypeQuery, "x-web"), false, ""},
		{"unknown owner: none invented", msg(TypeQuery, "nope"), false, ""},
	}
	for _, c := range cases {
		if got := b.catalogTechnology(c.m, c.onChannel); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
