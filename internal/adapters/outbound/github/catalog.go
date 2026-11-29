package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"time"

	"github.com/dop251/goja"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// exportRE matches the `export` keyword that starts a top-level declaration of an ES module.
// It only rewrites the module into a classic script; the data is read by EVALUATING it.
var exportRE = regexp.MustCompile(`(?m)^export\s+`)

// evalTimeout bounds the evaluation of catalog.contexts.mjs.
const evalTimeout = 5 * time.Second

type catalogDomainJS struct {
	Name        string `json:"name"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	TypeOrg     string `json:"typeOrg"`
}

type catalogContextJS struct {
	Subdomain      string   `json:"subdomain"`
	CESegment      string   `json:"ceSegment"`
	Classification string   `json:"classification"`
	Tier           string   `json:"tier"`
	Purpose        string   `json:"purpose"`
	Topics         []string `json:"topics"`
}

// EvaluateCatalog evaluates the ecosystem's catalog.contexts.mjs with goja (the `export`
// keywords stripped) and reads SUBDOMAINS and CONTEXTS back as JSON. The module is never
// regex-parsed.
func EvaluateCatalog(source []byte) (landscape.Catalog, error) {
	vm := goja.New()
	timer := time.AfterFunc(evalTimeout, func() { vm.Interrupt("catalog evaluation timed out") })
	defer timer.Stop()
	script := exportRE.ReplaceAllString(string(source), "") +
		"\n;JSON.stringify({SUBDOMAINS: SUBDOMAINS, CONTEXTS: CONTEXTS});\n"
	v, err := vm.RunScript("catalog.contexts.mjs", script)
	if err != nil {
		return landscape.Catalog{}, fmt.Errorf("evaluate catalog.contexts.mjs: %w", err)
	}
	var raw struct {
		Subdomains map[string]catalogDomainJS  `json:"SUBDOMAINS"`
		Contexts   map[string]catalogContextJS `json:"CONTEXTS"`
	}
	if err := json.Unmarshal([]byte(v.String()), &raw); err != nil {
		return landscape.Catalog{}, fmt.Errorf("read catalog.contexts.mjs exports: %w", err)
	}
	if len(raw.Contexts) == 0 {
		return landscape.Catalog{}, errors.New("catalog.contexts.mjs exports no CONTEXTS")
	}
	var c landscape.Catalog
	for id, d := range raw.Subdomains {
		c.Domains = append(c.Domains, landscape.CatalogDomain{ID: id, Name: d.Name, Summary: d.Summary,
			Description: d.Description, TypeOrg: d.TypeOrg})
	}
	for id, x := range raw.Contexts {
		c.Contexts = append(c.Contexts, landscape.CatalogContext{ID: id, Subdomain: x.Subdomain, CESegment: x.CESegment,
			Classification: x.Classification, Tier: x.Tier, Purpose: x.Purpose, Topics: x.Topics})
	}
	sort.Slice(c.Domains, func(i, j int) bool { return c.Domains[i].ID < c.Domains[j].ID })
	sort.Slice(c.Contexts, func(i, j int) bool { return c.Contexts[i].ID < c.Contexts[j].ID })
	return c, nil
}
