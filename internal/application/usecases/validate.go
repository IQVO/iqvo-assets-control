package usecases

import (
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Strict validation (ADR 0006): every enum or format value a read takes is checked here, in the
// use case, so the REST adapter and the MCP adapter refuse the same values with the same
// invalid-parameter error naming the parameter. An empty value is "no filter".

// The enumerations of apis/openapi.yaml.
var (
	scopes       = []string{fleet.ScopeInternal, fleet.ScopeExternal}
	serviceKinds = []string{fleet.ServiceAPI, fleet.ServiceEvents, fleet.ServiceMCP, fleet.ServiceA2A, fleet.ServiceWeb,
		fleet.ServiceWorker, fleet.ServiceContext}
	messageKinds = []string{fleet.TypeEvent, fleet.TypeCommand, fleet.TypeQuery}
	severities   = []string{fleet.SeverityInfo, fleet.SeverityWarning, fleet.SeverityError}
	provenances  = []string{fleet.ProvenanceCatalog, fleet.ProvenanceDeclared, fleet.ProvenanceDerived, fleet.ProvenancePinned}
	streams      = []string{landscape.StreamEvents, landscape.StreamAnalytics}
	// graphTypes are the resource types a graph can show.
	graphTypes = []string{fleet.TypeDomain, fleet.TypeSubdomain, fleet.TypeSystem, fleet.TypeService, fleet.TypeEvent,
		fleet.TypeCommand, fleet.TypeQuery, fleet.TypeChannel, fleet.TypeFlow, fleet.TypeEntity, fleet.TypeUser,
		fleet.TypeTeam, fleet.TypeActor, fleet.TypeContainer}
	// ResourceTypes are the types the Resources table resolves (`message` is any message kind).
	ResourceTypes = append(slices.Clone(graphTypes), "message", fleet.TypeJourney)
)

// oneOf refuses a value outside allowed ("" is fine: the filter is off).
func oneOf(name, v string, allowed ...string) error {
	if v == "" || slices.Contains(allowed, v) {
		return nil
	}
	return &InvalidParameterError{Name: name, Reason: "must be one of " + strings.Join(allowed, ", ")}
}

// eachOneOf refuses a list holding a value outside allowed.
func eachOneOf(name string, vs []string, allowed ...string) error {
	for _, v := range vs {
		if err := oneOf(name, v, allowed...); err != nil {
			return err
		}
	}
	return nil
}

// validFilters checks every enum filter of the list reads at once.
func (f SystemFilter) valid() error  { return oneOf("scope", f.Scope, scopes...) }
func (f ServiceFilter) valid() error { return oneOf("kind", f.Kind, serviceKinds...) }
func (f MessageFilter) valid() error { return oneOf("kind", f.Kind, messageKinds...) }
func (f FindingFilter) valid() error {
	if err := oneOf("severity", f.Severity, severities...); err != nil {
		return err
	}
	return ruleShape(f.Rule)
}

// maxRuleLength bounds a rule id filter.
const maxRuleLength = 64

// ruleShape accepts a rule id or prefix: lower-case letters, digits and hyphens ("" included).
func ruleShape(v string) error {
	if len(v) > maxRuleLength || strings.ContainsFunc(v, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' }) {
		return &InvalidParameterError{Name: "rule", Reason: "must be a rule id or a prefix of one, such as agent- or a2a-skill-without-mcp-write"}
	}
	return nil
}

// valid checks the graph's enum and list values (lens and detail are checked where they are read).
func (p GraphParams) valid() error {
	if p.Depth < 0 || p.Depth > 3 {
		return &InvalidParameterError{Name: "depth", Reason: "must be between 1 and 3"}
	}
	if p.Focus != "" {
		if _, _, ok := fleet.ParseTarget(p.Focus); !ok {
			return &InvalidParameterError{Name: "focus", Reason: "must be <type>:<id>, e.g. system:inventory-storage"}
		}
	}
	if err := eachOneOf("types", p.Types, graphTypes...); err != nil {
		return err
	}
	if err := eachOneOf("provenance", p.Provenances, provenances...); err != nil {
		return err
	}
	return eachOneOf("streams", p.Streams, streams...)
}
