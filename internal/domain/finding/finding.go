// Package finding holds the drift and consistency rules evaluated over a landscape at the end of
// an import (ADR 0002 section 5). Each rule is one row of the Rules table and unit-tested alone.
package finding

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Severities.
const (
	Info    = "info"
	Warning = "warning"
	Error   = "error"
)

// Finding codes.
const (
	OrphanEvent          = "ORPHAN_EVENT"
	OrphanEventReasoned  = "ORPHAN_EVENT_REASONED"
	DanglingSubscription = "DANGLING_SUBSCRIPTION"
	CrossOrgEvent        = "CROSS_ORG_EVENT"
	MissingBundle        = "MISSING_BUNDLE"
	UndeclaredDependency = "UNDECLARED_DEPENDENCY"
	UnresolvedInteract   = "UNRESOLVED_INTERACTION"
	ForbiddenSiblingCall = "FORBIDDEN_SIBLING_CALL"
)

// Subject types.
const (
	SubjectApplication = "application"
	SubjectEvent       = "event"
	SubjectRelation    = "relation"
	SubjectChannel     = "channel"
)

// noSiblingCalls are the contexts whose AGENTS.md forbid rest/mcp/a2a calls (standard C-5).
var noSiblingCalls = []string{"process-path-management", "labor-performance"}

// Rule is one finding rule.
type Rule struct {
	Code     string
	Severity string
	Check    func(l *landscape.Landscape) []landscape.Finding
}

// Rules is the rule table, in evaluation order.
var Rules = []Rule{
	{OrphanEvent, Warning, orphans(false)},
	{OrphanEventReasoned, Info, orphans(true)},
	{DanglingSubscription, Warning, dangling},
	{CrossOrgEvent, Error, crossOrg},
	{MissingBundle, Info, missingBundle},
	{UndeclaredDependency, Info, undeclared},
	{UnresolvedInteract, Warning, unresolved},
	{ForbiddenSiblingCall, Error, forbiddenSibling},
}

// Evaluate runs every rule and returns the findings sorted by severity, code and subject, each
// with a stable id.
func Evaluate(l *landscape.Landscape) []landscape.Finding {
	out := []landscape.Finding{}
	seen := map[string]int{}
	for _, r := range Rules {
		for _, f := range r.Check(l) {
			f.Code, f.Severity = r.Code, r.Severity
			f.ID = id(f)
			if i, dup := seen[f.ID]; dup {
				out[i].Evidence = append(out[i].Evidence, f.Evidence...)
				continue
			}
			if f.Evidence == nil {
				f.Evidence = []landscape.Evidence{}
			}
			seen[f.ID] = len(out)
			out = append(out, f)
		}
	}
	rank := map[string]int{Error: 0, Warning: 1, Info: 2}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Severity != b.Severity {
			return rank[a.Severity] < rank[b.Severity]
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.SubjectID+a.ApplicationID < b.SubjectID+b.ApplicationID
	})
	return out
}

func id(f landscape.Finding) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{f.Code, f.SubjectType, f.SubjectID, f.ApplicationID}, "|")))
	return "fnd-" + hex.EncodeToString(sum[:8])
}

func orphans(reasoned bool) func(l *landscape.Landscape) []landscape.Finding {
	return func(l *landscape.Landscape) []landscape.Finding {
		var out []landscape.Finding
		for _, e := range l.EventTypes {
			if !hasEventsChannel(e) || len(e.ConsumerIDs) > 0 || (e.NoConsumerReason != "") != reasoned {
				continue
			}
			msg := fmt.Sprintf("%s is published by %s on %s and no application consumes it", e.Type, e.ProducerID, e.Channel)
			if reasoned {
				msg += "; reason: " + e.NoConsumerReason
			}
			out = append(out, landscape.Finding{SubjectType: SubjectEvent, SubjectID: e.Type, ApplicationID: e.ProducerID,
				Message: msg})
		}
		return out
	}
}

func hasEventsChannel(e landscape.EventType) bool {
	for _, c := range e.Channels {
		if strings.HasSuffix(c, ".events") {
			return true
		}
	}
	return false
}

func dangling(l *landscape.Landscape) []landscape.Finding {
	var out []landscape.Finding
	for _, d := range l.Declarations {
		for _, t := range d.EventTypes {
			if _, ok := l.EventType(t); ok {
				continue
			}
			owner := d.Owner
			if owner == "" {
				owner = "no application"
			}
			out = append(out, landscape.Finding{SubjectType: SubjectEvent, SubjectID: t, ApplicationID: d.ApplicationID,
				Message: fmt.Sprintf("%s declares %s on %s (owned by %s), but no application publishes that type",
					d.ApplicationID, t, d.Channel, owner),
				Evidence: []landscape.Evidence{d.Evidence}})
		}
	}
	return out
}

// orgOf is the CloudEvents type org of an application's domain.
func orgOf(l *landscape.Landscape, appID string) string {
	a, ok := l.Application(appID)
	if !ok {
		return ""
	}
	d, _ := l.Domain(a.DomainID)
	return d.TypeOrg
}

func crossOrg(l *landscape.Landscape) []landscape.Finding {
	var out []landscape.Finding
	for _, d := range l.Declarations {
		org := orgOf(l, d.ApplicationID)
		channelOrg, _, _ := strings.Cut(d.Channel, ".")
		if org == "" || (channelOrg != "warehouse" && channelOrg != "retailnetwork") || org == channelOrg {
			continue
		}
		out = append(out, landscape.Finding{SubjectType: SubjectChannel, SubjectID: d.Channel, ApplicationID: d.ApplicationID,
			Message: fmt.Sprintf("%s (%s organisation) consumes %s: the org boundary forbids consuming another organisation's topics",
				d.ApplicationID, org, d.Channel),
			Evidence: []landscape.Evidence{d.Evidence}})
	}
	return out
}

func missingBundle(l *landscape.Landscape) []landscape.Finding {
	var out []landscape.Finding
	for i := range l.Applications {
		a := &l.Applications[i]
		if a.Standard.Level == landscape.LevelBundle {
			continue
		}
		out = append(out, landscape.Finding{SubjectType: SubjectApplication, SubjectID: a.ID, ApplicationID: a.ID,
			Message: a.ID + " publishes no system/<version>/ System Assets bundle: it is described by the catalog only"})
	}
	return out
}

func undeclared(l *landscape.Landscape) []landscape.Finding {
	declared := map[string]bool{}
	for _, r := range l.Relations {
		if r.Provenance == landscape.ProvenanceDeclared && r.Technology == landscape.TechREST {
			declared[r.From+">"+r.To] = true
		}
	}
	var out []landscape.Finding
	for _, r := range l.Relations {
		if r.Provenance != landscape.ProvenancePinned || r.Technology != landscape.TechREST || declared[r.From+">"+r.To] {
			continue
		}
		if a, ok := l.Application(r.From); !ok || a.Standard.Level != landscape.LevelBundle {
			continue
		}
		out = append(out, landscape.Finding{SubjectType: SubjectRelation, SubjectID: r.ID, ApplicationID: r.From,
			Message:  fmt.Sprintf("%s pins %s but its bundle declares no rest interaction with %s", r.From, r.Operation.AssetID, r.To),
			Evidence: r.Evidence})
	}
	return out
}

// unresolvedProblem is what a declared relation points at that the landscape does not have ("" when
// nothing): an asset that is not in it, or an operation its asset does not list (an asset that lists
// no operation is not checked). Ifs, not a tagless switch: coverage does not instrument case
// expressions (HARNESS.md).
func unresolvedProblem(l *landscape.Landscape, r landscape.Relation) string {
	asset, ok := l.Asset(r.Operation.AssetID)
	if !ok {
		return "asset " + r.Operation.AssetID + " is not in the landscape"
	}
	if r.Operation.OperationID != "" && len(asset.Operations) > 0 && !hasOperation(asset, r.Operation.OperationID) {
		return "operation " + r.Operation.OperationID + " is not an operation of " + asset.ID
	}
	return ""
}

func unresolved(l *landscape.Landscape) []landscape.Finding {
	var out []landscape.Finding
	for _, r := range l.Relations {
		if r.Provenance != landscape.ProvenanceDeclared {
			continue
		}
		problem := unresolvedProblem(l, r)
		if problem == "" {
			continue
		}
		app := r.From
		if r.Kind == landscape.RelationSubscription {
			app = r.To
		}
		out = append(out, landscape.Finding{SubjectType: SubjectRelation, SubjectID: r.ID, ApplicationID: app,
			Message: "declared " + r.Kind + " of " + app + ": " + problem, Evidence: r.Evidence})
	}
	return out
}

func hasOperation(a landscape.Asset, id string) bool {
	for _, op := range a.Operations {
		if op.ID == id {
			return true
		}
	}
	return false
}

func forbiddenSibling(l *landscape.Landscape) []landscape.Finding {
	var out []landscape.Finding
	for _, r := range l.Relations {
		if r.Technology == landscape.TechEvent || r.From == r.To || !contains(noSiblingCalls, r.From) {
			continue
		}
		out = append(out, landscape.Finding{SubjectType: SubjectRelation, SubjectID: r.ID, ApplicationID: r.From,
			Message: fmt.Sprintf("%s makes a %s call to %s, but its hard rules forbid sibling calls (standard C-5)",
				r.From, r.Technology, r.To),
			Evidence: r.Evidence})
	}
	return out
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}
