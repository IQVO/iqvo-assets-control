package appconfig_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/config"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func TestTheCommittedRegistryParses(t *testing.T) {
	r, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(context.Background())
	if len(reg.Domains) != 3 || len(reg.Applications) != 11 {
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
		ids["payment-provider-simulator"] != "test-double/storefront" || ids["equipment-emulator"] != "test-double/wcs" {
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

// ADR 0011: the systems that are MCP-only on purpose are listed, each with the ADR that says why.
func TestTheCommittedRegistryExemptsTheMCPOnlyContextsWithTheirReason(t *testing.T) {
	r, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(context.Background())
	got := map[string]string{}
	for _, e := range reg.MCPOnly {
		got[e.ID] = e.Reason
	}
	if len(got) != 2 || !strings.Contains(got["equipment-emulator"], "ADR 0007") || !strings.Contains(got["payment-provider-simulator"], "ADR 0006") {
		t.Fatalf("mcpOnly = %v", got)
	}
}

func TestParseMCPOnly(t *testing.T) {
	head := "applications:\n  - id: a\n    kind: agent\n    domain: d\ndomains:\n  - id: d\n    name: D\n"
	r, err := appconfig.Parse([]byte(head + "agentGovernance:\n  mcpOnly:\n    - id: \" a \"\n      reason: \" ADR 1 \"\n"))
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := r.Registry(context.Background())
	if !reflect.DeepEqual(reg.MCPOnly, []landscape.MCPOnly{{ID: "a", Reason: "ADR 1"}}) {
		t.Fatalf("mcpOnly = %#v", reg.MCPOnly)
	}
	for name, body := range map[string]string{
		"no id":     "agentGovernance:\n  mcpOnly:\n    - reason: r\n",
		"no reason": "agentGovernance:\n  mcpOnly:\n    - id: a\n",
		"repeated":  "agentGovernance:\n  mcpOnly:\n    - {id: a, reason: r}\n    - {id: a, reason: s}\n",
	} {
		if _, err := appconfig.Parse([]byte(head + body)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if r, err := appconfig.Parse([]byte(head)); err != nil {
		t.Fatal(err)
	} else if reg, _ := r.Registry(context.Background()); len(reg.MCPOnly) != 0 {
		t.Fatalf("no section, no exemption: %v", reg.MCPOnly)
	}
}
