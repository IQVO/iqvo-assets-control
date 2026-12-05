package fleet

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The architecture explorer (ADR 0015): three deterministic reads an architect asks an
// architecture assistant — "explain this element" (BriefingOf), "how is A connected to B"
// (PathsBetween) and "how do I integrate with B" (IntegrationOptionsOf). Each is a pure function
// of one snapshot's model: no model, no runtime traffic, every sentence provable from the
// relationships it summarises. This file holds what the three share.

// TypeOwner is the explorer's alias of a user or a team (`owner:<id>`).
const TypeOwner = "owner"

// TypeMessage is the explorer's alias of any message kind (`message:<id>`).
const TypeMessage = "message"

// ExploreTypes are the target types the explorer reads resolve.
var ExploreTypes = []string{TypeSystem, TypeService, TypeContainer, TypeEvent, TypeCommand, TypeQuery, TypeMessage,
	TypeChannel, TypeFlow, TypeJourney, TypeEntity, TypeOwner, TypeUser, TypeTeam, TypeDomain, TypeSubdomain,
	TypeAgentSurface}

// ErrInvalidExploreType is a target type the explorer does not read.
var ErrInvalidExploreType = errors.New("type must be one of " + strings.Join(ExploreTypes, ", "))

// maxDependencyMessages bounds the messages listed per dependency (messageCount counts them all).
const maxDependencyMessages = 5

// DependencySummary is one system a subject depends on (upstream) or that depends on it
// (downstream), with what the dependency carries.
type DependencySummary struct {
	System       Ref                 `json:"system"`
	Technologies []string            `json:"technologies"`
	MessageCount int                 `json:"messageCount"`
	Messages     []DependencyMessage `json:"messages"`
}

// ResolveTarget finds the resource a `<type>:<id>` target of the explorer names: `owner` is a
// user or a team, `message` any message kind, a message is also found by its EventCatalog id, a
// channel by its address and a service by an interface id (ADR 0009).
func (ix *Index) ResolveTarget(typ, id string) (Ref, error) {
	if !slices.Contains(ExploreTypes, typ) {
		return Ref{}, ErrInvalidExploreType
	}
	r, ok := ix.resolveTarget(typ, id)
	if !ok {
		return Ref{}, ErrUnknownTarget
	}
	return r, nil
}

func (ix *Index) resolveTarget(typ, id string) (Ref, bool) {
	switch typ {
	case TypeOwner:
		if r, ok := ix.refs[TypeUser+":"+id]; ok {
			return r, true
		}
		r, ok := ix.refs[TypeTeam+":"+id]
		return r, ok
	case TypeAgentSurface:
		if s, ok := ix.surfaces[id]; ok {
			return s.Ref(), true
		}
		return Ref{}, false
	case TypeMessage, TypeEvent, TypeCommand, TypeQuery:
		x, ok := ix.messageOrCatalog(id)
		if !ok || (typ != TypeMessage && x.Kind != typ) {
			return Ref{}, false
		}
		return x.Ref(), true
	case TypeChannel:
		if _, ok := ix.channels[id]; !ok {
			for i := range ix.M.Channels {
				if ix.M.Channels[i].Address == id {
					id = ix.M.Channels[i].ID
					break
				}
			}
		}
	}
	return ix.Resolve(typ, id)
}

// messageOrCatalog finds a message by its id or its EventCatalog id.
func (ix *Index) messageOrCatalog(id string) (*Message, bool) {
	if x, ok := ix.messages[id]; ok {
		return x, true
	}
	for i := range ix.M.Messages {
		if ix.M.Messages[i].CatalogID == id {
			return &ix.M.Messages[i], true
		}
	}
	return nil, false
}

// systemRefOf is the system a resource belongs to: itself for a system; the system of a service,
// container, message, entity or agent surface; the owning system of a channel (else the system of
// its first producer). None for domains, owners, flows and journeys.
func (ix *Index) systemRefOf(r Ref) (Ref, bool) {
	id := ""
	switch r.Type {
	case TypeSystem:
		id = r.ID
	case TypeService:
		if s, ok := ix.services[r.ID]; ok {
			id = s.System.ID
		}
	case TypeContainer:
		if c, ok := ix.containers[r.ID]; ok {
			id = c.System.ID
		}
	case TypeEvent, TypeCommand, TypeQuery:
		id = ix.messageSystem(r.ID)
	case TypeChannel:
		id = ix.channelSystem(r.ID)
	case TypeEntity:
		if e, ok := ix.entities[r.ID]; ok {
			id = e.System.ID
		}
	case TypeAgentSurface:
		if s, ok := ix.surfaces[r.ID]; ok {
			id = s.System.ID
		}
	}
	s, ok := ix.systems[id]
	if !ok {
		return Ref{}, false
	}
	return s.ref(), true
}

func (ix *Index) messageSystem(id string) string {
	x, ok := ix.messages[id]
	if !ok {
		return ""
	}
	if x.System.ID != "" {
		return x.System.ID
	}
	for _, p := range x.Producers {
		if sys := ix.systemOf(p); sys != "" {
			return sys
		}
	}
	return ""
}

func (ix *Index) channelSystem(id string) string {
	c, ok := ix.channels[id]
	if !ok {
		return ""
	}
	if c.Owner != nil {
		if sys := ix.systemOf(*c.Owner); sys != "" {
			return sys
		}
	}
	for _, p := range c.Producers {
		if sys := ix.systemOf(p); sys != "" {
			return sys
		}
	}
	return ""
}

func (s *System) ref() Ref { return Ref{Type: TypeSystem, ID: s.ID, Name: s.Name} }

// systemsOfRefs are the distinct systems a list of service (or system) refs belongs to, by id.
func (ix *Index) systemsOfRefs(refs []Ref) []string {
	var out []string
	for _, r := range refs {
		out = addString(out, ix.systemOf(r))
	}
	slices.Sort(out)
	return out
}

// summarize merges system relationships into one summary per system, leaving out the systems in
// skip; ordered by the number of messages carried (most first), then id.
func summarize(rels []SystemRelationship, skip map[string]bool) []DependencySummary {
	byID := map[string]*DependencySummary{}
	order := []string{}
	for _, r := range rels {
		if skip[r.System.ID] {
			continue
		}
		d, ok := byID[r.System.ID]
		if !ok {
			d = &DependencySummary{System: r.System, Technologies: []string{}, Messages: []DependencyMessage{}}
			byID[r.System.ID] = d
			order = append(order, r.System.ID)
		}
		for _, t := range r.Technologies {
			d.Technologies = addString(d.Technologies, t)
		}
		for _, m := range r.Messages {
			if !slices.Contains(d.Messages, m) {
				d.Messages = append(d.Messages, m)
			}
		}
	}
	out := make([]DependencySummary, 0, len(order))
	for _, id := range order {
		out = append(out, capMessages(*byID[id]))
	}
	sortSummaries(out)
	return out
}

// capMessages sorts a summary's lists, counts its messages and keeps the first few.
func capMessages(d DependencySummary) DependencySummary {
	slices.Sort(d.Technologies)
	slices.SortFunc(d.Messages, func(a, b DependencyMessage) int {
		return cmp.Or(cmp.Compare(a.Technology, b.Technology), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	d.MessageCount = len(d.Messages)
	d.Messages = d.Messages[:min(len(d.Messages), maxDependencyMessages)]
	return d
}

func sortSummaries(out []DependencySummary) {
	slices.SortFunc(out, func(a, b DependencySummary) int {
		return cmp.Or(cmp.Compare(b.MessageCount, a.MessageCount), strings.Compare(a.System.ID, b.System.ID))
	})
}

// name is a resource's display name (its id when it has none).
func name(r Ref) string {
	if r.Name != "" {
		return r.Name
	}
	return r.ID
}

// plural is "1 event", "3 events" (many is the plural noun; "" adds an s).
func plural(n int, one, many string) string {
	if many == "" {
		many = one + "s"
	}
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// joinWords is "a", "a and b", "a, b and c".
func joinWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// article is "a" or "an" before a word; an acronym is read letter by letter ("an MCP tool").
func article(word string) string {
	if word == "" {
		return "a"
	}
	vowels := "aeiouAEIOU"
	if len(word) > 1 && word[1] >= 'A' && word[1] <= 'Z' {
		vowels = "AEFHILMNORSX"
	}
	if strings.ContainsRune(vowels, rune(word[0])) {
		return "an"
	}
	return "a"
}

// carried describes what a dependency carries from its technologies: "3 events" (event only),
// "2 operations" (rest, mcp or a2a only), "4 messages" (both) or "no message named".
func carried(technologies []string, count int) string {
	if count == 0 {
		return "no message named"
	}
	if len(technologies) == 1 && technologies[0] == landscape.TechEvent {
		return plural(count, "event", "")
	}
	if !slices.Contains(technologies, landscape.TechEvent) {
		return plural(count, "operation", "")
	}
	return plural(count, "message", "")
}
