package fleet

import (
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// ADR 0011 (AC-F2): governance findings over the agent surfaces of the bundles. Report-only: every
// rule is a warning or an info, none is an error, and an import never fails on one.

// AgentRule is one agent-surface governance rule: its kebab-case id (Finding.Rule), its code
// (Finding.Code, the id in UPPER_SNAKE) and its strongest severity.
type AgentRule struct {
	ID, Code, Severity string
}

func agentRule(id, severity string) AgentRule {
	return AgentRule{ID: id, Code: strings.ToUpper(strings.ReplaceAll(id, "-", "_")), Severity: severity}
}

// The rules, in evaluation order. The severity is the strongest a rule raises; the write rules
// raise info when only a heuristic (a name) supports the finding.
var (
	ruleNoAuthority       = agentRule("agent-surface-no-authority", SeverityWarning)
	ruleWriteBelowL3      = agentRule("agent-write-below-l3", SeverityWarning)
	ruleTooManySkills     = agentRule("a2a-too-many-skills", SeverityWarning)
	ruleSkillWithoutWrite = agentRule("a2a-skill-without-mcp-write", SeverityWarning)
	ruleMCPWithoutAgent   = agentRule("context-mcp-without-agent", SeverityInfo)

	// AgentRules lists every rule.
	AgentRules = []AgentRule{ruleNoAuthority, ruleWriteBelowL3, ruleTooManySkills, ruleSkillWithoutWrite, ruleMCPWithoutAgent}
)

// maxSkills is the fleet rule's limit of goal-shaped skills per agent card (a2a.md).
const maxSkills = 2

// agentFinding builds a finding of a rule (its code, rule id and report-only severity).
func agentFinding(r AgentRule, severity string, subject Ref, system Ref, message string, ev landscape.Evidence) Finding {
	f := newFinding(r.Code, severity, subject, &system, message, []landscape.Evidence{ev})
	f.Rule = r.ID
	return f
}

// agentFindings evaluates every rule over the surfaces and descriptors the model was built from.
func (b *builder) agentFindings(m *Model, facts *agentFacts) []Finding {
	var out []Finding
	byService := map[string][]*AgentSurface{}
	for i := range m.AgentSurfaces {
		s := &m.AgentSurfaces[i]
		byService[s.System.ID] = append(byService[s.System.ID], s)
		fact := facts.surface[s.ID]
		out = append(out, noAuthority(s, fact)...)
		out = append(out, writeBelowL3(s, fact)...)
	}
	for i := range m.Services {
		svc := &m.Services[i]
		out = append(out, tooManySkills(svc, facts)...)
		out = append(out, skillsWithoutWrite(byService[svc.System.ID], facts)...)
		out = append(out, b.mcpWithoutAgent(svc, facts)...)
	}
	return out
}

// subjectOf is the surface as a finding subject; the release the bundle carries rides in Version
// (never in the id, so the finding keeps its id from release to release).
func subjectOf(s *AgentSurface) Ref {
	ref := s.Ref()
	ref.Version = s.Release
	return ref
}

func evidenceAt(base landscape.Evidence, field, note string) landscape.Evidence {
	base.Field, base.Note = field, note
	return base
}

// noAuthority: a tool or skill that declares no authority level (or one outside L1 to L4).
func noAuthority(s *AgentSurface, fact surfaceFact) []Finding {
	if s.Authority != AuthorityUnknown {
		return nil
	}
	return []Finding{agentFinding(ruleNoAuthority, SeverityWarning, subjectOf(s), s.System, fmt.Sprintf(
		"%s %s of %s declares no authority level (L1 to L4)", s.Kind, s.Name, s.System.ID), evidenceAt(fact.evidence, fact.authorityField, ""))}
}

// writeBelowL3: a surface the bundle marks as a write, declared L1 or L2.
func writeBelowL3(s *AgentSurface, fact surfaceFact) []Finding {
	if rank := AuthorityRank(s.Authority); rank < 1 || rank >= 3 {
		return nil
	}
	sev, field, note := writeSignal(s, fact)
	if sev == "" {
		return nil
	}
	return []Finding{agentFinding(ruleWriteBelowL3, sev, subjectOf(s), s.System, fmt.Sprintf(
		"%s %s of %s declares authority %s but reads as a write (%s)", s.Kind, s.Name, s.System.ID, s.Authority, note), evidenceAt(fact.evidence, field, note))}
}

// writeSignal is the strongest sign that a surface writes, and "" when none: an explicit one
// (destructiveHint=true, readOnlyHint=false, the `write` tag) is a warning; only a write verb in the
// name is an info, and an explicit read-only hint or `read` tag beats the name.
func writeSignal(s *AgentSurface, f surfaceFact) (severity, field, note string) {
	// an if per signal, not a tagless switch: coverage does not instrument case expressions (HARNESS.md)
	if f.destructive != nil && *f.destructive {
		return SeverityWarning, f.pointer + "/annotations/destructiveHint", "destructiveHint=true"
	}
	if f.readOnly != nil && !*f.readOnly {
		return SeverityWarning, f.pointer + "/annotations/readOnlyHint", "readOnlyHint=false"
	}
	if f.tagWrite {
		return SeverityWarning, f.pointer + "/tags", "tag " + writeTag
	}
	if (f.readOnly != nil && *f.readOnly) || f.tagRead {
		return "", "", ""
	}
	if verb := firstToken(s.Name); slices.Contains(writeVerbs, verb) {
		field := f.pointer + "/name"
		if s.Kind == SurfaceA2ASkill {
			field = f.pointer + "/id"
		}
		return SeverityInfo, field, "the name starts with the write verb " + verb
	}
	return "", "", ""
}

// tooManySkills: an agent card that lists more than two skills (the fleet a2a rule).
func tooManySkills(svc *Service, facts *agentFacts) []Finding {
	card, ok := facts.cards[svc.System.ID]
	if !ok || card.skills <= maxSkills {
		return nil
	}
	return []Finding{agentFinding(ruleTooManySkills, SeverityWarning, serviceRef(svc, card.release), svc.System, fmt.Sprintf(
		"the agent card of %s lists %d skills; the fleet rule allows at most %d goal-shaped skills", svc.System.ID, card.skills, maxSkills),
		evidenceAt(card.evidence, "/skills", fmt.Sprintf("%d skills", card.skills)))}
}

// serviceRef is the service as a finding subject, carrying the release of the descriptor.
func serviceRef(svc *Service, release string) Ref {
	return Ref{Type: TypeService, ID: svc.ID, Version: release, Name: svc.Name}
}
