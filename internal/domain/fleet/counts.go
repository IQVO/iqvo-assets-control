package fleet

import (
	"slices"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// counts fills the counts of systems and domains.
func (m *Model) counts(services map[string]*Service, systems map[string]*System) {
	sent, received := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, s := range services {
		sys := s.System.ID
		if sent[sys] == nil {
			sent[sys], received[sys] = map[string]bool{}, map[string]bool{}
		}
		for _, p := range s.Sends {
			sent[sys][p.Message.ID] = true
		}
		for _, p := range s.Receives {
			received[sys][p.Message.ID] = true
		}
	}
	findings, domainFindings := m.findingCounts(systems)
	for _, s := range systems {
		s.Counts = SystemCounts{Sends: len(sent[s.ID]), Receives: len(received[s.ID]), Findings: findings[s.ID]}
	}
	m.domainCounts(systems, domainFindings)
}

// findingCounts counts the findings of each system and of each domain (its systems' and its own).
func (m *Model) findingCounts(systems map[string]*System) (bySystem, byDomain map[string]int) {
	bySystem, byDomain = map[string]int{}, map[string]int{}
	for i := range m.Findings {
		f := &m.Findings[i]
		if f.System != nil {
			bySystem[f.System.ID]++
			if s, ok := systems[f.System.ID]; ok {
				byDomain[s.Domain.ID]++
			}
		} else if f.Subject.Type == TypeDomain {
			byDomain[f.Subject.ID]++
		}
	}
	return bySystem, byDomain
}

// messageCount is the domain counter a message kind bumps.
func messageCount(c *DomainCounts, kind string) *int {
	switch kind {
	case TypeEvent:
		return &c.Events
	case TypeCommand:
		return &c.Commands
	}
	return &c.Queries
}

func (m *Model) domainCounts(systems map[string]*System, findings map[string]int) {
	counts := map[string]*DomainCounts{}
	for i := range m.Domains {
		counts[m.Domains[i].ID] = &m.Domains[i].Counts
	}
	bump := func(domain string, field func(c *DomainCounts) *int, n int) {
		if c, ok := counts[domain]; ok {
			*field(c) += n
		}
	}
	for i := range m.Systems {
		bump(m.Systems[i].Domain.ID, func(c *DomainCounts) *int { return &c.Systems }, 1)
	}
	for i := range m.Services {
		bump(m.Services[i].Domain.ID, func(c *DomainCounts) *int { return &c.Services }, 1)
	}
	for i := range m.Messages {
		kind := m.Messages[i].Kind
		bump(m.Messages[i].Domain.ID, func(c *DomainCounts) *int { return messageCount(c, kind) }, 1)
	}
	for i := range m.Channels {
		if o := m.Channels[i].Owner; o != nil && systems[o.ID] != nil {
			bump(systems[o.ID].Domain.ID, func(c *DomainCounts) *int { return &c.Channels }, 1)
		}
	}
	for i := range m.Flows {
		for _, d := range m.Flows[i].Domains {
			bump(d.ID, func(c *DomainCounts) *int { return &c.Flows }, 1)
		}
	}
	for i := range m.Journeys {
		for _, d := range m.Journeys[i].Domains {
			bump(d.ID, func(c *DomainCounts) *int { return &c.Journeys }, 1)
		}
	}
	for id, n := range findings {
		bump(id, func(c *DomainCounts) *int { return &c.Findings }, n)
	}
}

func sortPointers(ps []MessagePointer) []MessagePointer {
	if ps == nil {
		return []MessagePointer{}
	}
	sortBy(ps, func(x MessagePointer) string { return x.Message.ID })
	return ps
}

func sortSystemRels(rs []SystemRelationship) []SystemRelationship {
	if rs == nil {
		return []SystemRelationship{}
	}
	sortBy(rs, func(x SystemRelationship) string { return x.System.ID })
	return rs
}

// sortLists orders every list of the model so equal models serialise equally.
func (m *Model) sortLists() {
	for i := range m.Domains {
		d := &m.Domains[i]
		d.Subdomains, d.Owners = sortRefs(d.Subdomains), sortRefs(d.Owners)
	}
	for i := range m.Systems {
		s := &m.Systems[i]
		s.Owners, s.Services, s.Entities = sortRefs(s.Owners), sortRefs(s.Services), sortRefs(s.Entities)
		s.DependsOn, s.DependedOnBy = sortSystemRels(s.DependsOn), sortSystemRels(s.DependedOnBy)
		sortBy(s.Actors, func(x Actor) string { return x.ID })
	}
	for i := range m.Services {
		s := &m.Services[i]
		s.Owners, s.Sends, s.Receives = sortRefs(s.Owners), sortPointers(s.Sends), sortPointers(s.Receives)
		slices.Sort(s.Badges)
		sortBy(s.Specifications, func(x Specification) string { return x.Path })
	}
	for i := range m.Messages {
		x := &m.Messages[i]
		x.Channels, x.Producers, x.Consumers = sortRefs(x.Channels), sortRefs(x.Producers), sortRefs(x.Consumers)
		x.Triggers, x.TriggeredBy, x.Flows, x.Owners = sortRefs(x.Triggers), sortRefs(x.TriggeredBy), sortRefs(x.Flows), sortRefs(x.Owners)
		slices.SortFunc(x.Versions, landscape.CompareVersions)
	}
	for i := range m.Channels {
		c := &m.Channels[i]
		c.Messages, c.Producers, c.Consumers = sortRefs(c.Messages), sortRefs(c.Producers), sortRefs(c.Consumers)
	}
	for i := range m.Entities {
		m.Entities[i].Messages = sortRefs(m.Entities[i].Messages)
	}
	for i := range m.Flows {
		m.Flows[i].Journeys = sortRefs(m.Flows[i].Journeys)
	}
	for i := range m.Owners {
		if m.Owners[i].Members != nil {
			m.Owners[i].Members = sortRefs(m.Owners[i].Members)
		}
	}
}
