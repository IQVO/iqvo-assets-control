package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Codes of the findings the fleet model adds to the landscape's (package finding).
const (
	CatalogKindMismatch = "CATALOG_KIND_MISMATCH"
	CatalogDrift        = "CATALOG_DRIFT"
	UnownedResource     = "UNOWNED_RESOURCE"
)

// Severities.
const (
	SeverityInfo    = "info"
	SeverityWarning = "warning"
	SeverityError   = "error"
)

var severityRank = map[string]int{SeverityError: 0, SeverityWarning: 1, SeverityInfo: 2}

// examples is how many resource ids a summarising finding names.
const examples = 3

func newFinding(code, severity string, subject Ref, system *Ref, message string, ev []landscape.Evidence) Finding {
	sys := ""
	if system != nil {
		sys = system.ID
	}
	if ev == nil {
		ev = []landscape.Evidence{}
	}
	return Finding{ID: stableID("fnd-", code, subject.Key(), sys, message), Code: code, Severity: severity, Subject: subject,
		System: system, Message: message, Evidence: ev}
}

// findings converts the landscape's findings to resource subjects and adds the catalog rules.
func (b *builder) findings(m *Model) []Finding {
	out := []Finding{}
	for _, f := range b.l.Findings {
		var sys *Ref
		if f.ApplicationID != "" {
			ref := b.systemRef(f.ApplicationID)
			sys = &ref
		}
		out = append(out, newFinding(f.Code, f.Severity, b.findingSubject(f), sys, f.Message, f.Evidence))
	}
	out = append(out, kindMismatches(m)...)
	out = append(out, b.drift(m)...)
	out = append(out, unowned(m)...)
	if b.specs != nil {
		out = append(out, b.specs.findings...)
	}
	return sortFindings(dedupe(out))
}

// sortFindings orders findings by severity (errors first), code, subject and id.
func sortFindings(out []Finding) []Finding {
	slices.SortFunc(out, func(a, c Finding) int {
		return cmp.Or(cmp.Compare(severityRank[a.Severity], severityRank[c.Severity]), strings.Compare(a.Code, c.Code),
			strings.Compare(a.Subject.Key(), c.Subject.Key()), strings.Compare(a.ID, c.ID))
	})
	return out
}

// dedupe drops a finding identical (same id: code, subject, system and message) to an earlier
// one, keeping the evidence of both.
func dedupe(in []Finding) []Finding {
	at := map[string]int{}
	out := make([]Finding, 0, len(in))
	for _, f := range in {
		if i, seen := at[f.ID]; seen {
			for _, e := range f.Evidence {
				if !slices.Contains(out[i].Evidence, e) {
					out[i].Evidence = append(out[i].Evidence, e)
				}
			}
			continue
		}
		at[f.ID] = len(out)
		out = append(out, f)
	}
	return out
}

// findingSubject is the resource a landscape finding is about: a relation's finding is about the
// message it names, or else the system that declares it.
func (b *builder) findingSubject(f landscape.Finding) Ref {
	switch f.SubjectType {
	case "event":
		if m, ok := b.messages[f.SubjectID]; ok {
			return m.Ref()
		}
		return Ref{Type: TypeEvent, ID: f.SubjectID, Name: f.SubjectID}
	case "channel":
		if id, ok := b.channelIDs[f.SubjectID]; ok {
			return b.channelRef(id)
		}
		return Ref{Type: TypeChannel, ID: f.SubjectID, Name: f.SubjectID}
	case "relation":
		if id, ok := b.relMessages[f.SubjectID]; ok {
			return b.messages[id].Ref()
		}
		return b.systemRef(f.ApplicationID)
	}
	return b.systemRef(f.SubjectID)
}

// kindMismatches reports, once per service, the messages the catalog files under another kind
// than their HTTP method (or MCP/A2A effect) gives them.
func kindMismatches(m *Model) []Finding {
	by := map[string][]*Message{}
	for i := range m.Messages {
		if x := &m.Messages[i]; x.CatalogKind != "" && x.Service.ID != "" {
			by[x.Service.ID] = append(by[x.Service.ID], x)
		}
	}
	var out []Finding
	for i := range m.Services {
		s := &m.Services[i]
		msgs := by[s.ID]
		if len(msgs) == 0 {
			continue
		}
		var names []string
		for _, x := range msgs {
			names = append(names, x.Name+" ("+x.CatalogKind+" in the catalog, "+x.Kind+" by its operation)")
		}
		slices.Sort(names)
		sys := s.System
		out = append(out, newFinding(CatalogKindMismatch, SeverityInfo, Ref{Type: TypeService, ID: s.ID, Version: s.Version, Name: s.Name},
			&sys, fmt.Sprintf("the catalog files %d message(s) of %s under another kind, e.g. %s", len(msgs), s.ID,
				strings.Join(names[:min(len(names), examples)], "; ")), nil))
	}
	return out
}

// gap is what the catalog and the contracts of one system disagree on.
type gap struct {
	system                Ref
	catalogOnly, specOnly []string
}

// endpoints are the service and the message of a sends or receives relationship.
func endpoints(r *Relationship) (svc, msg Ref, ok bool) {
	switch r.Type {
	case RelSends:
		return r.From, r.To, true
	case RelReceives:
		return r.To, r.From, true
	}
	return Ref{}, Ref{}, false
}

// drift reports, once per system with a catalog page that publishes contracts (spec copies or a bundle),
// the sends and receives the catalog and those contracts disagree on, for the messages the
// catalog documents (events and REST operations; see catalogued). A system with no contract
// has nothing to disagree with (MISSING_BUNDLE already says it is described by the catalog only).
func (b *builder) drift(m *Model) []Finding {
	contracts := map[string]bool{}
	for i := range m.Relationships {
		r := &m.Relationships[i]
		if svc, _, ok := endpoints(r); ok && r.Provenance[len(r.Provenance)-1] != ProvenanceCatalog {
			contracts[b.services[svc.ID].System.ID] = true
		}
	}
	gaps := map[string]*gap{}
	for i := range m.Relationships {
		r := &m.Relationships[i]
		svc, msg, ok := endpoints(r)
		if !ok {
			continue
		}
		s := b.services[svc.ID]
		if b.catalogued(s.System.ID) == nil || !contracts[s.System.ID] {
			continue
		}
		catalogOnly := slices.Equal(r.Provenance, []string{ProvenanceCatalog})
		if !driftItem(r, catalogOnly, b.messages[msg.ID], s) {
			continue
		}
		g := gaps[s.System.ID]
		if g == nil {
			g = &gap{system: s.System}
			gaps[s.System.ID] = g
		}
		if catalogOnly {
			g.catalogOnly = append(g.catalogOnly, r.Type+" "+msg.ID)
		} else {
			g.specOnly = append(g.specOnly, r.Type+" "+msg.ID)
		}
	}
	var out []Finding
	for id, g := range gaps {
		slices.Sort(g.catalogOnly)
		slices.Sort(g.specOnly)
		out = append(out, newFinding(CatalogDrift, SeverityWarning, g.system, &g.system, fmt.Sprintf(
			"the catalog and the contracts of %s disagree: %d sends/receives only in the catalog%s, %d only in the specs or bundle%s",
			id, len(g.catalogOnly), sample(g.catalogOnly), len(g.specOnly), sample(g.specOnly)), nil))
	}
	return out
}

// selfConsumed tells a catalog receive of an event of the service's own system: the catalog
// generator records it from an AsyncAPI receive operation on the context's own channel, which
// the derivation does not count as integration (check-orphan-events.mjs).
func selfConsumed(r *Relationship, m *Message, s *Service) bool {
	return r.Type == RelReceives && m != nil && m.Kind == TypeEvent && m.System.ID == s.System.ID
}

// catalogued is the service of a system that has a catalog page, nil when none has. A one-service
// catalog context (ADR 0009) has one page; the interfaces its REST, MCP and A2A contracts belong
// to have none of their own.
func (b *builder) catalogued(system string) *Service {
	for _, s := range b.services {
		if s.System.ID == system && s.CatalogURL != "" {
			return s
		}
	}
	return nil
}

// driftItem tells whether a sends or receives relationship of a catalogued system with contracts
// is a disagreement: a catalog-only fact that is not the system consuming its own event, or a
// contract-only fact about a message the catalog pages.
func driftItem(r *Relationship, catalogOnly bool, msg *Message, s *Service) bool {
	if catalogOnly {
		return !selfConsumed(r, msg, s)
	}
	return r.Provenance[0] != ProvenanceCatalog && msg != nil && catalogued(msg)
}

// catalogued tells the messages the catalog has a page for: events (with or without a channel)
// and REST operations (an HTTP method). A bundle's MCP tools and A2A calls are catalogued
// nowhere, so a contract-only relationship to one of them is no drift.
func catalogued(m *Message) bool {
	return m.Kind == TypeEvent || m.HTTP != nil
}

func sample(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return " (e.g. " + strings.Join(ids[:min(len(ids), examples)], ", ") + ")"
}

// unowned reports every domain, internal system, service and message with no owner.
func unowned(m *Model) []Finding {
	var out []Finding
	add := func(subject Ref, system *Ref, owners []Ref) {
		if len(owners) == 0 {
			out = append(out, newFinding(UnownedResource, SeverityInfo, subject, system, subject.Type+" "+subject.ID+" has no owner", nil))
		}
	}
	for i := range m.Domains {
		d := &m.Domains[i]
		add(Ref{Type: TypeDomain, ID: d.ID, Version: d.Version, Name: d.Name}, nil, d.Owners)
	}
	for i := range m.Systems {
		if s := &m.Systems[i]; s.Scope == ScopeInternal {
			ref := Ref{Type: TypeSystem, ID: s.ID, Name: s.Name}
			add(ref, &ref, s.Owners)
		}
	}
	for i := range m.Services {
		s := &m.Services[i]
		sys := s.System
		add(Ref{Type: TypeService, ID: s.ID, Version: s.Version, Name: s.Name}, &sys, s.Owners)
	}
	for i := range m.Messages {
		x := &m.Messages[i]
		if x.System.ID == "" {
			add(x.Ref(), nil, x.Owners)
			continue
		}
		sys := x.System
		add(x.Ref(), &sys, x.Owners)
	}
	return out
}
