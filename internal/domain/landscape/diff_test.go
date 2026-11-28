package landscape

import (
	"reflect"
	"testing"
)

func TestDiff(t *testing.T) {
	before := fixture()
	before.Findings = []Finding{{ID: "f-kept"}, {ID: "f-resolved"}}
	after := fixture()
	after.Findings = []Finding{{ID: "f-kept"}, {ID: "f-opened"}}
	// alpha changes its tier, console disappears, delta appears
	for i := range after.Applications {
		if after.Applications[i].ID == "alpha" {
			after.Applications[i].Tier = "WMS, changed"
		}
	}
	var apps []Application
	for _, a := range after.Applications {
		if a.ID != "console" {
			apps = append(apps, a)
		}
	}
	apps = append(apps, Application{ID: "delta"})
	after.Applications = apps
	after.EventTypes = append(append([]EventType{}, after.EventTypes[1:]...), EventType{Type: "com.warehouse.wms.delta.x.Y"})
	removedRel := after.Relations[0]
	after.Relations = append(append([]Relation{}, after.Relations[1:]...), Relation{ID: "rel-new"})

	c := Diff(&before, &after)
	if !reflect.DeepEqual(c.Applications, ApplicationChanges{Added: []string{"delta"}, Removed: []string{"console"}, Changed: []string{"alpha"}}) {
		t.Fatalf("applications = %+v", c.Applications)
	}
	if !reflect.DeepEqual(c.EventTypes, EventTypeChanges{Added: []string{"com.warehouse.wms.delta.x.Y"}, Removed: []string{tOffer}}) {
		t.Fatalf("event types = %+v", c.EventTypes)
	}
	if len(c.Relations.Added) != 1 || c.Relations.Added[0].ID != "rel-new" || len(c.Relations.Removed) != 1 || c.Relations.Removed[0].ID != removedRel.ID {
		t.Fatalf("relations = %+v", c.Relations)
	}
	if len(c.Findings.Opened) != 1 || c.Findings.Opened[0].ID != "f-opened" || len(c.Findings.Resolved) != 1 || c.Findings.Resolved[0].ID != "f-resolved" {
		t.Fatalf("findings = %+v", c.Findings)
	}
}

func TestDiffOfEqualLandscapesIsEmptyNotNil(t *testing.T) {
	a, b := fixture(), fixture()
	c := Diff(&a, &b)
	if c.Applications.Added == nil || c.Applications.Removed == nil || c.Applications.Changed == nil || c.EventTypes.Added == nil ||
		c.EventTypes.Removed == nil || c.Relations.Added == nil || c.Relations.Removed == nil || c.Findings.Opened == nil || c.Findings.Resolved == nil {
		t.Fatalf("every list is non-nil: %+v", c)
	}
	if len(c.Applications.Changed)+len(c.Applications.Added)+len(c.Relations.Added)+len(c.EventTypes.Added) != 0 {
		t.Fatalf("equal landscapes differ: %+v", c)
	}
}

func TestFingerprintSeesEveryFact(t *testing.T) {
	base := Application{ID: "a", Assets: []Asset{{ID: "a/x", Operations: []Operation{{ID: "op", EventTypes: []string{"t"}}}}}}
	mutations := []func(*Application){
		func(a *Application) { a.Name = "n" }, func(a *Application) { a.Kind = "k" }, func(a *Application) { a.DomainID = "d" },
		func(a *Application) { a.Classification = "c" }, func(a *Application) { a.Tier = "t" }, func(a *Application) { a.Purpose = "p" },
		func(a *Application) { a.Description = "d" }, func(a *Application) { a.Standard.Level = "bundle" },
		func(a *Application) { a.Standard.BundleVersion = "1.0.0" }, func(a *Application) { a.Tags = []string{"x"} },
		func(a *Application) { a.Owners = []string{"o"} }, func(a *Application) { a.Publishes = []string{"p"} },
		func(a *Application) { a.Assets[0].Version = "2" }, func(a *Application) { a.Assets[0].SpecVersion = "3" },
		func(a *Application) { a.Assets[0].Exposure = "kong" }, func(a *Application) { a.Assets[0].ID = "a/y" },
		func(a *Application) { a.Assets[0].Operations[0].ID = "op2" }, func(a *Application) { a.Assets[0].Operations[0].Kind = "http" },
		func(a *Application) { a.Assets[0].Operations[0].Method = "GET" }, func(a *Application) { a.Assets[0].Operations[0].Path = "/x" },
		func(a *Application) { a.Assets[0].Operations[0].Channel = "c" },
		func(a *Application) { a.Assets[0].Operations[0].EventTypes = []string{"u"} },
		func(a *Application) { a.Assets[0].Operations[0].Effect = "read" },
	}
	for i, m := range mutations {
		changed := base
		changed.Assets = []Asset{{ID: "a/x", Operations: []Operation{{ID: "op", EventTypes: []string{"t"}}}}}
		m(&changed)
		if fingerprint(&changed) == fingerprint(&base) {
			t.Fatalf("mutation %d is not a change", i)
		}
	}
}
