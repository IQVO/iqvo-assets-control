package fleet

import (
	"reflect"
	"testing"
)

func TestLinkDependencyMessages(t *testing.T) {
	sys := func(id string) Ref { return Ref{Type: TypeSystem, ID: id, Name: id} }
	svc := func(id, system string) Service { return Service{ID: id, System: sys(system)} }
	ref := func(typ, id string) Ref { return Ref{Type: typ, ID: id, Name: id} }
	created, booked, create, list := ref(TypeEvent, "Created"), ref(TypeEvent, "Booked"), ref(TypeCommand, "create"), ref(TypeQuery, "list")
	rel := func(typ string, from, to Ref, tech string) Relationship {
		return Relationship{Type: typ, From: from, To: to, Technology: tech}
	}
	s := func(id string) Ref { return Ref{Type: TypeService, ID: id} }
	m := Model{
		Services: []Service{svc("prod", "producer"), svc("cons", "consumer"), svc("cons-caller", "consumer")},
		Systems: []System{
			{ID: "consumer", DependsOn: []SystemRelationship{{System: sys("producer"), Technologies: []string{"event", "rest"}}}},
			{ID: "producer", DependedOnBy: []SystemRelationship{{System: sys("consumer"), Technologies: []string{"event", "rest"}}}},
		},
		Relationships: []Relationship{
			rel(RelSends, s("prod"), created, "event"), rel(RelReceives, created, s("cons"), "event"),
			rel(RelSends, s("prod"), booked, "event"), rel(RelReceives, booked, s("cons"), "event"),
			rel(RelReceives, booked, s("cons"), "event"), // the same fact from a second source: listed once
			rel(RelReceives, booked, s("prod"), "event"), // a system consuming its own event depends on nobody
			rel(RelSends, s("cons-caller"), create, "rest"), rel(RelReceives, create, s("prod"), "rest"),
			rel(RelSends, s("cons-caller"), list, "mcp"), rel(RelReceives, list, s("prod"), "rest"), // the ends disagree: none
			rel(RelSends, s("unknown"), created, "event"), // a service of no system proves nothing
		},
	}
	m.LinkDependencyMessages()
	want := []DependencyMessage{{Ref: booked, Technology: "event"}, {Ref: created, Technology: "event"}, {Ref: create, Technology: "rest"}}
	if got := m.Systems[0].DependsOn[0].Messages; !reflect.DeepEqual(got, want) {
		t.Errorf("dependsOn messages = %+v, want %+v", got, want)
	}
	if got := m.Systems[1].DependedOnBy[0].Messages; !reflect.DeepEqual(got, want) {
		t.Errorf("dependedOnBy messages = %+v, want %+v", got, want)
	}

	m.Systems[0].DependsOn[0].Technologies = []string{"mcp"} // a technology the messages do not travel over
	m.LinkDependencyMessages()
	if got := m.Systems[0].DependsOn[0].Messages; got == nil || len(got) != 0 {
		t.Errorf("messages over an unrelated technology = %#v, want an empty, non-nil list", got)
	}
}
