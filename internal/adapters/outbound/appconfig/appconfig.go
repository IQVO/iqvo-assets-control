// Package appconfig reads config/applications.yaml (embedded) into the application registry. It
// implements ports.ApplicationRegistry.
package appconfig

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

var kinds = map[string]bool{landscape.KindBoundedContext: true, landscape.KindExperience: true,
	landscape.KindAgent: true, landscape.KindPlatform: true, landscape.KindTestDouble: true}

type file struct {
	APIVersion string `yaml:"apiVersion"`
	Domains    []struct {
		ID          string   `yaml:"id"`
		Name        string   `yaml:"name"`
		Summary     string   `yaml:"summary"`
		Description string   `yaml:"description"`
		TypeOrg     string   `yaml:"typeOrg"`
		Owners      []string `yaml:"owners"`
	} `yaml:"domains"`
	Applications []struct {
		ID         string   `yaml:"id"`
		Name       string   `yaml:"name"`
		Kind       string   `yaml:"kind"`
		Domain     string   `yaml:"domain"`
		Purpose    string   `yaml:"purpose"`
		Repository string   `yaml:"repository"`
		Tags       []string `yaml:"tags"`
		Owners     []string `yaml:"owners"`
	} `yaml:"applications"`
	AgentGovernance struct {
		MCPOnly []struct {
			ID     string `yaml:"id"`
			Reason string `yaml:"reason"`
		} `yaml:"mcpOnly"`
	} `yaml:"agentGovernance"`
}

// Registry is a parsed, validated config/applications.yaml.
type Registry struct{ r landscape.Registry }

// Parse validates the file: every application has an id, a known kind and a domain, and no id
// repeats. The owners of a domain or an application are the catalog's user or team ids, trimmed,
// without a blank or a repeat.
func Parse(content []byte) (*Registry, error) {
	var f file
	if err := yaml.Unmarshal(content, &f); err != nil {
		return nil, fmt.Errorf("config/applications.yaml: %w", err)
	}
	var r landscape.Registry
	for _, d := range f.Domains {
		if d.ID == "" || d.Name == "" {
			return nil, fmt.Errorf("config/applications.yaml: every domain needs an id and a name")
		}
		r.Domains = append(r.Domains, landscape.Domain{ID: d.ID, Name: d.Name, Summary: d.Summary,
			Description: d.Description, TypeOrg: d.TypeOrg, Owners: owners(d.Owners)})
	}
	seen := map[string]bool{}
	for _, a := range f.Applications {
		if a.ID == "" || !kinds[a.Kind] || a.Domain == "" {
			return nil, fmt.Errorf("config/applications.yaml: application %q needs an id, a known kind and a domain", a.ID)
		}
		if seen[a.ID] {
			return nil, fmt.Errorf("config/applications.yaml: application %q is listed twice", a.ID)
		}
		seen[a.ID] = true
		r.Applications = append(r.Applications, landscape.RegisteredApplication{ID: a.ID, Name: a.Name, Kind: a.Kind,
			DomainID: a.Domain, Purpose: a.Purpose, Repository: a.Repository, Tags: a.Tags, Owners: owners(a.Owners)})
	}
	mcpOnly, err := mcpOnlyContexts(f)
	if err != nil {
		return nil, err
	}
	r.MCPOnly = mcpOnly
	return &Registry{r: r}, nil
}

// mcpOnlyContexts reads agentGovernance.mcpOnly (ADR 0011): every entry names a system and the
// reason (an ADR) it has no A2A agent on purpose, and no system repeats.
func mcpOnlyContexts(f file) ([]landscape.MCPOnly, error) {
	var out []landscape.MCPOnly
	for _, e := range f.AgentGovernance.MCPOnly {
		id, reason := strings.TrimSpace(e.ID), strings.TrimSpace(e.Reason)
		if id == "" || reason == "" {
			return nil, fmt.Errorf("config/applications.yaml: agentGovernance.mcpOnly entry %q needs an id and a reason", id)
		}
		if slices.ContainsFunc(out, func(x landscape.MCPOnly) bool { return x.ID == id }) {
			return nil, fmt.Errorf("config/applications.yaml: agentGovernance.mcpOnly lists %q twice", id)
		}
		out = append(out, landscape.MCPOnly{ID: id, Reason: reason})
	}
	return out, nil
}

// owners normalises an `owners` list: trimmed, no blank, no repeat, nil when nothing is left.
func owners(ids []string) []string {
	var out []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || slices.Contains(out, id) {
			continue
		}
		out = append(out, id)
	}
	return out
}

// Registry returns the parsed registry.
func (r *Registry) Registry(context.Context) (landscape.Registry, error) { return r.r, nil }
