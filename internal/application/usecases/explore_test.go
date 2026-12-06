package usecases_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// ADR 0015: the explorer reads resolve the snapshot like every read and name the parameter or the
// resource they refuse.

func TestBriefingRead(t *testing.T) {
	w := newWorld()
	id := w.imported()
	b, err := w.svc.Briefing(ctx, "", fleet.TypeSystem, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if b.Snapshot != id || b.Subject.ID != "alpha" || b.Summary == "" || b.Specifications == nil || len(b.Downstream) != 1 {
		t.Fatalf("briefing = %+v", b)
	}
	if m, err := w.svc.Briefing(ctx, id, "message", tCreated); err != nil || m.Subject.Type != fleet.TypeEvent {
		t.Fatalf("message briefing = %+v, %v", m.Subject, err)
	}
	cases := map[string][3]string{
		"system-not-found":  {fleet.TypeSystem, "nope", ""},
		"message-not-found": {fleet.TypeEvent, "nope", ""},
		"type":              {"galaxy", "x", ""},
		"id":                {fleet.TypeSystem, " ", ""},
		"snapshot":          {fleet.TypeSystem, "alpha", "nope"},
	}
	for want, c := range cases {
		_, err := w.svc.Briefing(ctx, c[2], c[0], c[1])
		checkExploreError(t, want, err)
	}
}

// checkExploreError: want is a <resource>-not-found, an invalid parameter's name, or snapshot.
func checkExploreError(t *testing.T, want string, err error) {
	t.Helper()
	var nf *usecases.NotFoundError
	var ip *usecases.InvalidParameterError
	switch {
	case want == "snapshot":
		if !errors.Is(err, usecases.ErrSnapshotNotFound) {
			t.Errorf("%s: %v", want, err)
		}
	case strings.HasSuffix(want, "-not-found"):
		if !errors.As(err, &nf) || nf.Resource+"-not-found" != want {
			t.Errorf("%s: %v", want, err)
		}
	default:
		if !errors.As(err, &ip) || ip.Name != want {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestPathsRead(t *testing.T) {
	w := newWorld()
	w.imported()
	p, err := w.svc.Paths(ctx, "", "system:beta", "event:"+tCreated, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Connected || !p.Direct || p.ToSystem.ID != "alpha" || len(p.Paths) != 1 {
		t.Fatalf("paths = %+v", p)
	}
	cases := map[string][3]any{
		"maxHops":          {"system:beta", "system:alpha", 7},
		"from":             {"beta", "system:alpha", 0},
		"to":               {"system:beta", "domain:wms", 0},
		"system-not-found": {"system:nope", "system:alpha", 0},
	}
	for want, c := range cases {
		_, err := w.svc.Paths(ctx, "", c[0].(string), c[1].(string), c[2].(int))
		checkExploreError(t, want, err)
	}
}

func TestIntegrationOptionsRead(t *testing.T) {
	w := newWorld()
	w.imported()
	o, err := w.svc.IntegrationOptions(ctx, "", "alpha", "beta")
	if err != nil {
		t.Fatal(err)
	}
	if o.Provider.ID != "alpha" || o.Consumer == nil || o.Existing == nil || len(o.Recommendations) == 0 {
		t.Fatalf("options = %+v", o)
	}
	cases := map[string][2]string{"provider": {"", ""}, "consumer": {"alpha", "alpha"}, "system-not-found": {"alpha", "nope"}}
	for want, c := range cases {
		_, err := w.svc.IntegrationOptions(ctx, "", c[0], c[1])
		checkExploreError(t, want, err)
	}
	_, err = w.svc.IntegrationOptions(ctx, "nope", "alpha", "")
	checkExploreError(t, "snapshot", err)
}
