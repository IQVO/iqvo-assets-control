package appconfig_test

import (
	"context"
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
