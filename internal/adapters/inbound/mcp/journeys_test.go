package mcp_test

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

// ADR 0012: list_journeys and get_journey answer exactly what the Reader answers REST, over the
// fixture journeys (parsed by the real config parser).

func journeyHarness(t *testing.T) *harness {
	t.Helper()
	js, err := appconfig.ParseJourneys(os.DirFS(fakegithub.JourneysDir()))
	if err != nil {
		t.Fatal(err)
	}
	w := newWorldWith(t, js)
	return &harness{t: t, session: connect(t, w.reader), world: w}
}

func TestListJourneysEqualsREST(t *testing.T) {
	h := journeyHarness(t)
	var got struct {
		Items []fleet.Journey `json:"items"`
	}
	h.structured("list_journeys", `{}`, &got)
	want, err := h.world.reader.ListJourneys(context.Background(), "latest")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || !reflect.DeepEqual(got.Items, want.Items) {
		t.Fatalf("list_journeys = %+v\nwant %+v", got.Items, want.Items)
	}
}

func TestGetJourneyEqualsREST(t *testing.T) {
	h := journeyHarness(t)
	var got fleet.Journey
	h.structured("get_journey", `{"id":"capacity-planning"}`, &got)
	want, err := h.world.reader.GetJourney(context.Background(), "latest", "capacity-planning")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || got.Health.Proven != 1 || got.Health.Manual != 1 || got.Health.Broken != 1 {
		t.Fatalf("get_journey = %+v\nwant %+v", got, want)
	}
	if msg := h.failure("get_journey", `{"id":"no-such-journey"}`); !strings.Contains(msg, "journey-not-found") {
		t.Fatalf("unknown journey = %s", msg)
	}
	if msg := h.failure("get_journey", `{"id":" "}`); !strings.Contains(msg, "invalid-parameter") {
		t.Fatalf("blank id = %s", msg)
	}
}
