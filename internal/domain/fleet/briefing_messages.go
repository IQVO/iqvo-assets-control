package fleet

import (
	"cmp"
	"fmt"
	"slices"
)

func (w *briefing) message() {
	x := w.ix.messages[w.b.Subject.ID]
	w.b.Description = cmp.Or(x.Summary, x.Description)
	if len(x.Owners) > 0 {
		w.b.Owners = x.Owners
	}
	producers, consumers := w.ix.systemsOfRefs(x.Producers), w.ix.systemsOfRefs(x.Consumers)
	w.b.Upstream = w.ix.parties(x, producers, RelSends)
	w.b.Downstream = w.ix.parties(x, consumers, RelReceives)
	owner := name(x.System)
	var s string
	if x.Kind == TypeEvent {
		s = fmt.Sprintf("%s is an event of %s (%s domain), published by %s and consumed by %s", x.Name, owner, name(x.Domain),
			plural(len(producers), "system", ""), plural(len(consumers), "system", ""))
		if len(x.Channels) > 0 {
			s += " on " + channelNames(x.Channels)
		}
		s += "."
	} else {
		tech := w.ix.operationTechnology(x)
		over := cmp.Or(tech, "an unnamed technology")
		if x.HTTP != nil {
			over += fmt.Sprintf(" (%s %s)", x.HTTP.Method, x.HTTP.Path)
		}
		callers := slices.DeleteFunc(slices.Clone(producers), func(id string) bool { return id == x.System.ID })
		s = fmt.Sprintf("%s is %s %s %s offers over %s, called by %s.", x.Name, article(x.Kind), x.Kind, owner, over,
			plural(len(callers), "other system", ""))
	}
	if n := len(x.Flows); n > 0 {
		s += fmt.Sprintf(" It appears in %s.", plural(n, "flow", ""))
	}
	w.b.Summary = s
	w.fact("kind", "Kind", x.Kind)
	if x.Version != "" {
		w.fact("version", "Version", x.Version)
	}
	w.fact("producers", "Producing systems", len(producers))
	w.fact("consumers", "Consuming systems", len(consumers))
	w.fact("channels", "Channels", len(x.Channels))
	w.fact("triggers", "Messages it triggers", len(x.Triggers))
	w.fact("flows", "Flows", len(x.Flows))
}

func channelNames(cs []Ref) string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, name(c))
	}
	return pluralWord(len(cs), "channel") + " " + joinWords(names)
}

// parties summarise the producing (or consuming) systems of a message, each carrying the message
// over the technologies of its relationships.
func (ix *Index) parties(x *Message, systems []string, relType string) []DependencySummary {
	out := []DependencySummary{}
	for _, id := range systems {
		s, ok := ix.systems[id]
		if !ok {
			continue
		}
		d := DependencySummary{System: s.ref(), Technologies: []string{}, Messages: []DependencyMessage{}}
		for _, r := range ix.relationsOf(x.Ref(), relType) {
			if ix.systemOf(r.service) == id && r.technology != "" {
				d.Technologies = addString(d.Technologies, r.technology)
			}
		}
		for _, t := range d.Technologies {
			d.Messages = append(d.Messages, DependencyMessage{Ref: x.Ref(), Technology: t})
		}
		out = append(out, capMessages(d))
	}
	sortSummaries(out)
	return out
}

// serviceEnd is the service end of a sends or receives relationship of a message.
type serviceEnd struct {
	service    Ref
	technology string
}

func (ix *Index) relationsOf(msg Ref, relType string) []serviceEnd {
	var out []serviceEnd
	if relType == RelSends {
		for _, r := range ix.in[msg.Key()] {
			if r.Type == RelSends {
				out = append(out, serviceEnd{r.From, r.Technology})
			}
		}
		return out
	}
	for _, r := range ix.out[msg.Key()] {
		if r.Type == RelReceives {
			out = append(out, serviceEnd{r.To, r.Technology})
		}
	}
	return out
}

func (w *briefing) channel() {
	c := w.ix.channels[w.b.Subject.ID]
	producers, consumers := w.ix.systemsOfRefs(c.Producers), w.ix.systemsOfRefs(c.Consumers)
	w.b.Upstream, w.b.Downstream = w.ix.systemList(producers), w.ix.systemList(consumers)
	owner := "no declared owner"
	if c.Owner != nil {
		owner = name(*c.Owner)
	}
	w.b.Summary = fmt.Sprintf("%s is %s %s channel (%s) owned by %s that carries %s from %s to %s.", c.Name,
		article(cmp.Or(c.Protocol, "message")), cmp.Or(c.Protocol, "message"), c.Address, owner,
		plural(len(c.Messages), "message", ""), plural(len(producers), "producing system", ""),
		plural(len(consumers), "consuming system", ""))
	w.fact("address", "Address", c.Address)
	w.fact("messages", "Messages", len(c.Messages))
	w.fact("producers", "Producing systems", len(producers))
	w.fact("consumers", "Consuming systems", len(consumers))
}

// systemList summarises systems with nothing carried (a channel's producers and consumers).
func (ix *Index) systemList(ids []string) []DependencySummary {
	out := []DependencySummary{}
	for _, id := range ids {
		if s, ok := ix.systems[id]; ok {
			out = append(out, DependencySummary{System: s.ref(), Technologies: []string{}, Messages: []DependencyMessage{}})
		}
	}
	return out
}
