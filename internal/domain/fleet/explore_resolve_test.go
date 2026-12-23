package fleet

import (
	"errors"
	"testing"
)

// How the explorer resolves a target and finds the system it belongs to, at the edges the fixture
// does not take on its own.

func TestATargetResolvesByItsAliases(t *testing.T) {
	ix := index(t)
	cases := []struct{ typ, id, want string }{
		{TypeOwner, "claudioed", "user:claudioed"},
		{TypeOwner, "platform", "team:platform"},
		{TypeChannel, "warehouse.beta.events", "channel:warehouse.beta.events"},
		{TypeChannel, "warehouse.alpha.events", "channel:alphaEvents"},
		{TypeMessage, "beta-TaskDone", "event:" + tDone},
		{TypeEvent, "alpha-ItemShipped", "event:" + tShippedV2},
		{TypeCommand, "alpha-api-createItem", "command:alpha-api-createItem"},
	}
	for _, c := range cases {
		r, err := ix.ResolveTarget(c.typ, c.id)
		if err != nil || r.Key() != c.want {
			t.Errorf("%s:%s = %s %v, want %s", c.typ, c.id, r.Key(), err, c.want)
		}
	}
	for _, c := range [][2]string{{TypeOwner, "nobody"}, {TypeChannel, "warehouse.nowhere"}, {TypeEvent, "beta-nope"},
		{TypeQuery, "beta-TaskDone"}} {
		if _, err := ix.ResolveTarget(c[0], c[1]); !errors.Is(err, ErrUnknownTarget) {
			t.Errorf("%v: %v", c, err)
		}
	}
}

// A message without a system of its own belongs to its first producer's; a channel to its owning
// system, else to its first producer's when the owner is not a system of the snapshot.
func TestTheSystemOfAMessageOrAChannelFallsBackToItsProducers(t *testing.T) {
	m := fixture()
	for i := range m.Messages {
		if m.Messages[i].ID == tDone {
			m.Messages[i].System = Ref{}
		}
	}
	for i := range m.Channels {
		switch m.Channels[i].ID {
		case "warehouse.beta.events": // owned by a system that is not its producer
			m.Channels[i].Owner = &Ref{Type: TypeSystem, ID: "gamma", Name: "Gamma"}
		case "warehouse.work-planning.events": // owned by no system (a domain)
			m.Channels[i].Owner = &Ref{Type: TypeDomain, ID: "wes"}
		case "retailnetwork.gamma.events":
			m.Channels[i].Owner = nil
		}
	}
	ix := NewIndex(&m)
	for _, c := range []struct {
		typ, id, system string
	}{
		{TypeEvent, tDone, "beta"},
		{TypeChannel, "warehouse.beta.events", "gamma"},
		{TypeChannel, "warehouse.work-planning.events", "wes-work-planning"},
		{TypeChannel, "retailnetwork.gamma.events", "gamma"},
		{TypeChannel, "warehouse.alpha.analytics", "alpha"},
	} {
		r, err := ix.ResolveTarget(c.typ, c.id)
		if err != nil {
			t.Fatal(err)
		}
		sys, ok := ix.systemRefOf(r)
		if !ok || sys.ID != c.system {
			t.Errorf("%s:%s belongs to %+v %v, want %s", c.typ, c.id, sys, ok, c.system)
		}
	}
	if _, ok := ix.systemRefOf(Ref{Type: TypeChannel, ID: "legacy"}); ok {
		t.Error("a channel of no owner and no producer belongs to no system")
	}
	if _, ok := ix.systemRefOf(Ref{Type: TypeEvent, ID: "nope"}); ok {
		t.Error("an unknown message belongs to no system")
	}
}

// article reads an acronym letter by letter: its second letter is a capital (A through Z inclusive).
func TestArticleReadsAnAcronymLetterByLetter(t *testing.T) {
	for word, want := range map[string]string{"a": "an", "b": "a", "event": "an", "system": "a", "MCP": "an", "MAP": "an",
		"MZ": "an", "BZ": "a", "BA": "a", "Mcp": "a", "SQL": "an", "URL": "a", "Ux": "an", "": "a"} {
		if got := article(word); got != want {
			t.Errorf("article(%q) = %q, want %q", word, got, want)
		}
	}
}
