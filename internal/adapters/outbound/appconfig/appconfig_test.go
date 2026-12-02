package appconfig_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
)

func TestTheCommittedRegistryParses(t *testing.T) {
	r, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(context.Background())
	if len(reg.Domains) != 2 || len(reg.Applications) != 11 {
		t.Fatalf("registry = %d domains, %d applications", len(reg.Domains), len(reg.Applications))
	}
	ids := map[string]string{}
	for _, a := range reg.Applications {
		ids[a.ID] = a.Kind + "/" + a.DomainID
		if a.Purpose == "" {
			t.Fatalf("%s has no purpose", a.ID)
		}
	}
	if ids["iqvo-assets-control"] != "platform/platform" || ids["warehouse-ops-agent"] != "agent/operator-experience" ||
		ids["payment-provider-simulator"] != "test-double/storefront" {
		t.Fatalf("ids = %v", ids)
	}
}

// Every entry of the committed registry names its owner, mirroring the catalog's OWNERS: an entry
// without one would be an UNOWNED_RESOURCE finding of the fleet it is served from.
func TestEveryCommittedEntryHasAnOwner(t *testing.T) {
	r, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(context.Background())
	for _, d := range reg.Domains {
		if !reflect.DeepEqual(d.Owners, []string{"claudioed"}) {
			t.Fatalf("domain %s owners = %v, want [claudioed]", d.ID, d.Owners)
		}
	}
	for _, a := range reg.Applications {
		if !reflect.DeepEqual(a.Owners, []string{"claudioed"}) {
			t.Fatalf("application %s owners = %v, want [claudioed]", a.ID, a.Owners)
		}
	}
}

func TestParseOwners(t *testing.T) {
	src := `
domains:
  - id: d
    name: D
    owners: [" claudioed ", "", "claudioed", platform]
applications:
  - id: a
    kind: agent
    domain: d
    owners: [someone]
  - id: b
    kind: agent
    domain: d
    owners: [" "]
  - id: c
    kind: agent
    domain: d
`
	r, err := appconfig.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(context.Background())
	want := []string{"claudioed", "platform"} // trimmed, no blank, no repeat
	if !reflect.DeepEqual(reg.Domains[0].Owners, want) {
		t.Fatalf("domain owners = %v, want %v", reg.Domains[0].Owners, want)
	}
	got := map[string][]string{}
	for _, a := range reg.Applications {
		got[a.ID] = a.Owners
	}
	if !reflect.DeepEqual(got["a"], []string{"someone"}) || got["b"] != nil || got["c"] != nil {
		t.Fatalf("application owners = %v: a blank or an absent list is no owner", got)
	}
}

func TestParseRejects(t *testing.T) {
	for name, src := range map[string]string{
		"yaml":         "applications: [",
		"domain":       "domains: [{id: x}]",
		"kind":         "applications: [{id: a, kind: service, domain: d}]",
		"no domain":    "applications: [{id: a, kind: agent}]",
		"no id":        "applications: [{kind: agent, domain: d}]",
		"listed twice": "applications: [{id: a, kind: agent, domain: d}, {id: a, kind: agent, domain: d}]",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := appconfig.Parse([]byte(src)); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}
