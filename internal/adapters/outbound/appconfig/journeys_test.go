package appconfig_test

import (
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Every committed journey parses: a broken one fails here before it can stop the binary booting.
func TestTheCommittedJourneysParse(t *testing.T) {
	sub, err := fs.Sub(config.Journeys, "journeys")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appconfig.ParseJourneys(sub); err != nil {
		t.Fatal(err)
	}
}

const valid = `id: order-to-doorstep
name: " Order to doorstep "
summary: A shopper orders.
actor: human:shopper
outcome: Delivered.
owners: [claudioed, " claudioed "]
stages:
  - id: place-order
    name: Place the order
    flows: [order-placement, " order-placement ", promise-confirmation]
  - id: source-to-node
    name: Source the order
    summary: To a node.
    flows: [node-release]
`

func TestParseJourneys(t *testing.T) {
	got, err := appconfig.ParseJourneys(fstest.MapFS{
		"order-to-doorstep.yaml": {Data: []byte(valid)},
		"README.md":              {Data: []byte("# not a journey")},
		"drafts/x.yaml":          {Data: []byte("not: read")},
		"other.yml":              {Data: []byte("not: read")},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []landscape.Journey{{ID: "order-to-doorstep", Name: "Order to doorstep", Summary: "A shopper orders.",
		Actor: "human:shopper", Outcome: "Delivered.", Owners: []string{"claudioed"}, Path: "config/journeys/order-to-doorstep.yaml",
		Stages: []landscape.JourneyStage{
			{ID: "place-order", Name: "Place the order", Flows: []string{"order-placement", "promise-confirmation"}},
			{ID: "source-to-node", Name: "Source the order", Summary: "To a node.", Flows: []string{"node-release"}},
		}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("journeys =\n%#v\nwant\n%#v", got, want)
	}
	none, err := appconfig.ParseJourneys(fstest.MapFS{"README.md": {Data: []byte("x")}})
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("no journey = %v, %v (want an empty list)", none, err)
	}
}

func TestParseJourneysRejects(t *testing.T) {
	stage2 := "  - id: b\n    name: B\n    flows: [y]\n"
	head := "id: j\nname: J\nstages:\n  - id: a\n    name: A\n    flows: [x]\n"
	for name, tc := range map[string]struct{ file, body, want string }{
		"yaml":            {"j.yaml", "id: [j", "yaml"},
		"empty":           {"j.yaml", "", "empty"},
		"unknown key":     {"j.yaml", head + stage2 + "colour: red\n", "colour"},
		"no id":           {"j.yaml", "name: J\nstages: []\n", "kebab-case"},
		"id not kebab":    {"J_1.yaml", "id: J_1\nname: J\n", "kebab-case"},
		"id != file":      {"k.yaml", head + stage2, "file name"},
		"no name":         {"j.yaml", "id: j\nstages:\n  - id: a\n    name: A\n    flows: [x]\n" + stage2, "name"},
		"bad actor":       {"j.yaml", "id: j\nname: J\nactor: shopper\n", "actor"},
		"one stage":       {"j.yaml", head, "two stages"},
		"no stage id":     {"j.yaml", head + "  - name: B\n    flows: [y]\n", "stage 2"},
		"stage id repeat": {"j.yaml", head + "  - id: a\n    name: B\n    flows: [y]\n", "repeats"},
		"no flow":         {"j.yaml", head + "  - id: b\n    name: B\n    flows: [\" \"]\n", "names no flow"},
		"no stage name":   {"j.yaml", head + "  - id: b\n    flows: [y]\n", "needs a name"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := appconfig.ParseJourneys(fstest.MapFS{tc.file: {Data: []byte(tc.body)}})
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "config/journeys/"+tc.file) {
				t.Fatalf("err = %v, want one naming the file and %q", err, tc.want)
			}
		})
	}
}

func TestWithJourneysKeepsTheRegistry(t *testing.T) {
	r, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	js := []landscape.Journey{{ID: "j"}}
	reg, _ := r.WithJourneys(js).Registry(t.Context())
	base, _ := r.Registry(t.Context())
	if !reflect.DeepEqual(reg.Journeys, js) || len(reg.Applications) != len(base.Applications) || base.Journeys != nil {
		t.Fatalf("with journeys = %+v", reg)
	}
}
