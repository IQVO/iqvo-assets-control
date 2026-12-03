package fleet

import (
	"cmp"
	"slices"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// LinkDependencyMessages lists, on every system dependency (both sides: dependsOn and
// dependedOnBy), the messages it carries: for an event dependency the events the dependent
// system receives that the provider sends; for a REST, MCP or A2A dependency the commands and
// queries the dependent sends that the provider receives. A message counts only over the
// technology both of its ends name and only for a technology the dependency has, so nothing is
// invented. It reads the sends and receives relationships alone, so a model stored before the
// field existed gets the same lists when it is loaded.
func (m *Model) LinkDependencyMessages() {
	carried := m.dependencyMessages()
	for i := range m.Systems {
		s := &m.Systems[i]
		for j := range s.DependsOn {
			d := &s.DependsOn[j]
			d.Messages = carriedBy(carried, s.ID, d.System.ID, d.Technologies)
		}
		for j := range s.DependedOnBy {
			d := &s.DependedOnBy[j]
			d.Messages = carriedBy(carried, d.System.ID, s.ID, d.Technologies)
		}
	}
}

// messageEnd is one system at one end of a message, over one technology.
type messageEnd struct{ system, technology string }

// dependencyKey names a dependency of one system on another over one technology.
func dependencyKey(from, to, technology string) string { return from + "|" + to + "|" + technology }

// messageEnds are, per message (Ref.Key), the systems that send it and the systems that receive
// it, each over the technology the relationship names; a relationship without a technology, or
// whose service belongs to no system, proves nothing.
type messageEnds struct {
	senders, receivers map[string][]messageEnd
	refs               map[string]Ref
}

func (m *Model) messageEnds() messageEnds {
	systemOf := make(map[string]string, len(m.Services))
	for i := range m.Services {
		systemOf[m.Services[i].ID] = m.Services[i].System.ID
	}
	e := messageEnds{senders: map[string][]messageEnd{}, receivers: map[string][]messageEnd{}, refs: map[string]Ref{}}
	for i := range m.Relationships {
		r := &m.Relationships[i]
		if r.Technology == "" {
			continue
		}
		if r.Type == RelSends && systemOf[r.From.ID] != "" {
			e.senders[r.To.Key()] = append(e.senders[r.To.Key()], messageEnd{systemOf[r.From.ID], r.Technology})
			e.refs[r.To.Key()] = r.To
		}
		if r.Type == RelReceives && systemOf[r.To.ID] != "" {
			e.receivers[r.From.Key()] = append(e.receivers[r.From.Key()], messageEnd{systemOf[r.To.ID], r.Technology})
		}
	}
	return e
}

// dependencyMessages are the messages each dependency (dependencyKey) carries.
func (m *Model) dependencyMessages() map[string][]DependencyMessage {
	e := m.messageEnds()
	out := map[string][]DependencyMessage{}
	for key, ss := range e.senders {
		for _, s := range ss {
			for _, r := range e.receivers[key] {
				k, ok := carriedOn(s, r)
				msg := DependencyMessage{Ref: e.refs[key], Technology: s.technology}
				if ok && !slices.Contains(out[k], msg) {
					out[k] = append(out[k], msg)
				}
			}
		}
	}
	return out
}

// carriedOn is the dependency a message sent by s and received by r proves: the consumer of an
// event depends on its producer, the caller of a command or query on the callee. None when both
// ends are one system or name different technologies.
func carriedOn(s, r messageEnd) (string, bool) {
	if s.system == r.system || s.technology != r.technology {
		return "", false
	}
	if s.technology == landscape.TechEvent {
		return dependencyKey(r.system, s.system, s.technology), true
	}
	return dependencyKey(s.system, r.system, s.technology), true
}

// carriedBy is the sorted list of messages one system pair's dependency carries over its
// technologies (never nil).
func carriedBy(carried map[string][]DependencyMessage, from, to string, technologies []string) []DependencyMessage {
	out := []DependencyMessage{}
	for _, t := range technologies {
		out = append(out, carried[dependencyKey(from, to, t)]...)
	}
	slices.SortFunc(out, func(a, b DependencyMessage) int {
		return cmp.Or(cmp.Compare(a.Technology, b.Technology), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out
}
