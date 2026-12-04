package fleet

import (
	"slices"
	"strings"
)

// backfill fills every derived list (a service's sends and receives, a message's producers,
// consumers, triggers and flows, a channel's messages, a system's services and dependencies,
// the counts) from the relationships, so a read is a lookup.
func (m *Model) backfill() {
	ix := lists{services: indexByID(m.Services, func(s *Service) string { return s.ID }),
		messages: indexByID(m.Messages, func(x *Message) string { return x.ID }),
		channels: indexByID(m.Channels, func(c *Channel) string { return c.ID }),
		systems:  indexByID(m.Systems, func(s *System) string { return s.ID })}
	for i := range m.Relationships {
		ix.add(&m.Relationships[i])
	}
	for i := range m.Flows {
		ix.addFlow(&m.Flows[i])
	}
	for i := range m.Channels {
		ix.channelEnds(&m.Channels[i])
	}
	m.linkJourneys()
	m.systemDependencies(ix.systems)
	m.LinkDependencyMessages()
	m.counts(ix.services, ix.systems)
	m.sortLists()
}

// lists are the resources whose derived lists backfill fills, by id.
type lists struct {
	services map[string]*Service
	messages map[string]*Message
	channels map[string]*Channel
	systems  map[string]*System
}

// add fills the lists one relationship proves.
func (ix lists) add(r *Relationship) {
	switch r.Type {
	case RelSends:
		if s, ok := ix.services[r.From.ID]; ok {
			s.Sends = append(s.Sends, MessagePointer{Message: r.To, Channel: r.Channel, Via: r.Via, Provenance: r.Provenance})
		}
		if x, ok := ix.messages[r.To.ID]; ok {
			x.Producers = addRef(x.Producers, r.From)
		}
	case RelReceives:
		if s, ok := ix.services[r.To.ID]; ok {
			s.Receives = append(s.Receives, MessagePointer{Message: r.From, Channel: r.Channel, Via: r.Via, Provenance: r.Provenance})
		}
		if x, ok := ix.messages[r.From.ID]; ok {
			x.Consumers = addRef(x.Consumers, r.To)
		}
	case RelTransports:
		if c, ok := ix.channels[r.From.ID]; ok {
			c.Messages = addRef(c.Messages, r.To)
		}
		if x, ok := ix.messages[r.To.ID]; ok {
			x.Channels = addRef(x.Channels, r.From)
		}
	case RelTriggers:
		ix.addTrigger(r)
	case RelContains:
		if s, ok := ix.systems[r.From.ID]; ok && r.From.Type == TypeSystem {
			s.Services = addRef(s.Services, r.To)
		}
	}
}

func (ix lists) addTrigger(r *Relationship) {
	if x, ok := ix.messages[r.From.ID]; ok {
		x.Triggers = addRef(x.Triggers, r.To)
	}
	if x, ok := ix.messages[r.To.ID]; ok {
		x.TriggeredBy = addRef(x.TriggeredBy, r.From)
	}
}

// addFlow lists a flow on every message that appears in it.
func (ix lists) addFlow(f *Flow) {
	for _, res := range f.Resources {
		if x, ok := ix.messages[res.ID]; ok && res.Type == x.Kind {
			x.Flows = addRef(x.Flows, Ref{Type: TypeFlow, ID: f.ID, Name: f.Name})
		}
	}
}

// channelEnds are the producers and consumers of the messages a channel transports.
func (ix lists) channelEnds(c *Channel) {
	for _, msg := range c.Messages {
		if x, ok := ix.messages[msg.ID]; ok {
			c.Producers = mergeRefs(c.Producers, x.Producers)
			c.Consumers = mergeRefs(c.Consumers, x.Consumers)
		}
	}
}

func indexByID[T any](items []T, id func(*T) string) map[string]*T {
	out := make(map[string]*T, len(items))
	for i := range items {
		out[id(&items[i])] = &items[i]
	}
	return out
}

func mergeRefs(dst, src []Ref) []Ref {
	for _, r := range src {
		dst = addRef(dst, r)
	}
	return dst
}

// systemDependencies aggregates the dependsOn relationships of each system pair.
func (m *Model) systemDependencies(systems map[string]*System) {
	type pair struct{ from, to string }
	agg := map[pair]*SystemRelationship{}
	var order []pair
	for i := range m.Relationships {
		r := &m.Relationships[i]
		if r.Type != RelDependsOn {
			continue
		}
		p := pair{r.From.ID, r.To.ID}
		sr, ok := agg[p]
		if !ok {
			sr = &SystemRelationship{Technologies: []string{}, Provenance: []string{}, RelationshipIDs: []string{}}
			agg[p] = sr
			order = append(order, p)
		}
		sr.Technologies = addString(sr.Technologies, r.Technology)
		for _, pv := range r.Provenance {
			sr.Provenance = addString(sr.Provenance, pv)
		}
		sr.RelationshipIDs = append(sr.RelationshipIDs, r.ID)
	}
	for _, p := range order {
		sr := agg[p]
		slices.Sort(sr.Technologies)
		sortProvenance(sr.Provenance)
		labels := make([]string, 0, len(sr.Technologies))
		for _, t := range sr.Technologies {
			labels = append(labels, dependsOnLabels[t])
		}
		sr.Label = strings.Join(labels, ", ")
		from, fok := systems[p.from]
		to, tok := systems[p.to]
		if !fok || !tok {
			continue
		}
		out := *sr
		out.System = Ref{Type: TypeSystem, ID: to.ID, Name: to.Name}
		from.DependsOn = append(from.DependsOn, out)
		in := *sr
		in.System = Ref{Type: TypeSystem, ID: from.ID, Name: from.Name}
		to.DependedOnBy = append(to.DependedOnBy, in)
	}
}
