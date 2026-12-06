package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Integration options (ADR 0015): "I need data or behaviour from system B: how do I integrate?".
// The provider's published events (and who already consumes them), its operations (REST, MCP,
// A2A), its agent surfaces, and — for a named consumer — whether it already depends on the
// provider and on what. The recommendations are fixed sentences over those counts.

// IntegrationEvent is one event the provider publishes.
type IntegrationEvent struct {
	Message Ref    `json:"message"`
	Summary string `json:"summary,omitempty"`
	// Consumers counts the systems (other than the provider) that consume it.
	Consumers          int   `json:"consumers"`
	ConsumedByConsumer bool  `json:"consumedByConsumer"`
	Channels           []Ref `json:"channels"`
}

// IntegrationOperation is one command or query the provider offers.
type IntegrationOperation struct {
	Message        Ref    `json:"message"`
	Technology     string `json:"technology"`
	UsedByConsumer bool   `json:"usedByConsumer"`
}

// IntegrationSurface is one MCP tool or A2A skill of the provider.
type IntegrationSurface struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Authority string `json:"authority"`
}

// ExistingIntegration is the consumer's dependency on the provider, when it has one.
type ExistingIntegration struct {
	Technologies []string            `json:"technologies"`
	MessageCount int                 `json:"messageCount"`
	Messages     []DependencyMessage `json:"messages"`
}

// IntegrationOptions answers how to integrate with a provider system.
type IntegrationOptions struct {
	Provider        Ref                    `json:"provider"`
	Consumer        *Ref                   `json:"consumer,omitempty"`
	Existing        *ExistingIntegration   `json:"existing,omitempty"`
	Events          []IntegrationEvent     `json:"events"`
	Operations      []IntegrationOperation `json:"operations"`
	AgentSurfaces   []IntegrationSurface   `json:"agentSurfaces"`
	Recommendations []string               `json:"recommendations"`
	Summary         string                 `json:"summary"`
}

// operationTechnologies are the technologies an operation is offered over.
var operationTechnologies = []string{landscape.TechREST, landscape.TechMCP, landscape.TechA2A}

// IntegrationOptionsOf answers how consumer (optional, "" for none) can integrate with provider;
// ok is false when either system is not in the snapshot (the caller names which).
func (ix *Index) IntegrationOptionsOf(providerID, consumerID string) (IntegrationOptions, bool) {
	p, ok := ix.systems[providerID]
	if !ok {
		return IntegrationOptions{}, false
	}
	out := IntegrationOptions{Provider: p.ref(), Events: []IntegrationEvent{}, Operations: []IntegrationOperation{},
		AgentSurfaces: []IntegrationSurface{}, Recommendations: []string{}}
	var c *System
	if consumerID != "" {
		if c, ok = ix.systems[consumerID]; !ok {
			return IntegrationOptions{}, false
		}
		ref := c.ref()
		out.Consumer = &ref
		if sums := summarize(dependencyOn(c, p.ID), nil); len(sums) > 0 {
			out.Existing = &ExistingIntegration{Technologies: sums[0].Technologies, MessageCount: sums[0].MessageCount,
				Messages: sums[0].Messages}
		}
	}
	ix.offered(&out, p, consumerID)
	for i := range ix.M.AgentSurfaces {
		s := &ix.M.AgentSurfaces[i]
		if s.System.ID == p.ID {
			out.AgentSurfaces = append(out.AgentSurfaces, IntegrationSurface{ID: s.ID, Kind: s.Kind, Name: s.Name, Authority: s.Authority})
		}
	}
	slices.SortFunc(out.AgentSurfaces, func(a, b IntegrationSurface) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	out.Recommendations = ix.recommend(out)
	out.Summary = integrationSummary(out)
	return out, true
}

// offered lists the provider's events and operations, marking what the consumer already uses.
func (ix *Index) offered(out *IntegrationOptions, p *System, consumer string) {
	for i := range ix.M.Messages {
		x := &ix.M.Messages[i]
		if x.System.ID != p.ID {
			continue
		}
		if x.Kind == TypeEvent {
			consumers := slices.DeleteFunc(ix.systemsOfRefs(x.Consumers), func(s string) bool { return s == p.ID })
			out.Events = append(out.Events, IntegrationEvent{Message: x.Ref(), Summary: x.Summary, Consumers: len(consumers),
				ConsumedByConsumer: consumer != "" && slices.Contains(consumers, consumer), Channels: nonNilRefs(x.Channels)})
			continue
		}
		tech := ix.operationTechnology(x)
		if !slices.Contains(operationTechnologies, tech) {
			continue
		}
		out.Operations = append(out.Operations, IntegrationOperation{Message: x.Ref(), Technology: tech,
			UsedByConsumer: consumer != "" && slices.Contains(ix.systemsOfRefs(x.Producers), consumer)})
	}
	slices.SortFunc(out.Events, func(a, b IntegrationEvent) int {
		return cmp.Or(cmp.Compare(b.Consumers, a.Consumers), strings.Compare(a.Message.ID, b.Message.ID))
	})
	slices.SortFunc(out.Operations, func(a, b IntegrationOperation) int {
		return cmp.Or(cmp.Compare(kindOrder(a.Message.Type), kindOrder(b.Message.Type)), strings.Compare(a.Message.ID, b.Message.ID))
	})
}

// kindOrder puts queries before commands.
func kindOrder(kind string) int {
	if kind == TypeQuery {
		return 0
	}
	return 1
}

// operationTechnology is the technology the provider receives an operation over (its receives
// relationship), else rest for an HTTP operation.
func (ix *Index) operationTechnology(x *Message) string {
	for _, r := range ix.out[x.Ref().Key()] {
		if r.Type == RelReceives && r.Technology != "" {
			return r.Technology
		}
	}
	if x.HTTP != nil {
		return landscape.TechREST
	}
	return ""
}

func nonNilRefs(r []Ref) []Ref {
	if r == nil {
		return []Ref{}
	}
	return r
}

// recommend states the integration options in fixed sentences, most decisive first.
func (ix *Index) recommend(o IntegrationOptions) []string {
	var out []string
	if o.Consumer != nil && o.Existing != nil {
		out = append(out, fmt.Sprintf("Already integrated: %s %s of %s over %s.", name(*o.Consumer), uses(o),
			name(o.Provider), techWords(o.Existing.Technologies)))
	}
	if n := len(o.Events); n > 0 {
		top := o.Events[0]
		line := fmt.Sprintf("React to its events instead of polling: %s published", plural(n, "event", ""))
		if top.Consumers > 0 {
			line += fmt.Sprintf(", %s is already consumed by %s.", name(top.Message), plural(top.Consumers, "system", ""))
		} else {
			line += ", none consumed by another system yet."
		}
		out = append(out, line)
	}
	if q, c := countKinds(o.Operations); q+c > 0 {
		out = append(out, fmt.Sprintf("Call its operations for what events do not carry: %s and %s over %s.",
			plural(q, "query", "queries"), plural(c, "command", ""), techWords(operationTechs(o.Operations))))
	}
	if n := len(o.AgentSurfaces); n > 0 {
		l1 := 0
		for _, s := range o.AgentSurfaces {
			if s.Authority == AuthorityL1 {
				l1++
			}
		}
		out = append(out, fmt.Sprintf("Delegate to its agent surfaces: %s, %d of them L1 reads.", plural(n, "MCP tool or A2A skill",
			"MCP tools and A2A skills"), l1))
	}
	if len(o.Events)+len(o.Operations)+len(o.AgentSurfaces) == 0 {
		line := fmt.Sprintf("%s publishes no contract in this snapshot", name(o.Provider))
		if owners := ix.ownerNames(o.Provider.ID); owners != "" {
			line += "; ask its owners (" + owners + ")"
		}
		out = append(out, line+".")
	}
	return out
}

// uses is "consumes 3 events and calls 2 operations" for the consumer's existing dependency.
func uses(o IntegrationOptions) string {
	events, ops := 0, 0
	for _, e := range o.Events {
		if e.ConsumedByConsumer {
			events++
		}
	}
	for _, x := range o.Operations {
		if x.UsedByConsumer {
			ops++
		}
	}
	if events+ops == 0 {
		return fmt.Sprintf("depends on it (%s)", carried(o.Existing.Technologies, o.Existing.MessageCount))
	}
	return fmt.Sprintf("consumes %s and calls %s", plural(events, "event", ""), plural(ops, "operation", ""))
}

func countKinds(ops []IntegrationOperation) (queries, commands int) {
	for _, x := range ops {
		if x.Message.Type == TypeQuery {
			queries++
		} else {
			commands++
		}
	}
	return queries, commands
}

func operationTechs(ops []IntegrationOperation) []string {
	var out []string
	for _, x := range ops {
		out = addString(out, x.Technology)
	}
	slices.Sort(out)
	return out
}

// ownerNames are the names of a system's owners.
func (ix *Index) ownerNames(id string) string {
	s, ok := ix.systems[id]
	if !ok {
		return ""
	}
	names := make([]string, 0, len(s.Owners))
	for _, o := range s.Owners {
		names = append(names, name(o))
	}
	return joinWords(names)
}

func integrationSummary(o IntegrationOptions) string {
	q, c := countKinds(o.Operations)
	consumed := 0
	for _, e := range o.Events {
		if e.Consumers > 0 {
			consumed++
		}
	}
	s := fmt.Sprintf("%s publishes %s (%d consumed by other systems), offers %s (%s, %s) and %s.", name(o.Provider),
		plural(len(o.Events), "event", ""), consumed, plural(len(o.Operations), "operation", ""), plural(q, "query", "queries"),
		plural(c, "command", ""), plural(len(o.AgentSurfaces), "agent surface", ""))
	if o.Consumer == nil {
		return s
	}
	if o.Existing == nil {
		return s + fmt.Sprintf(" %s does not depend on it yet.", name(*o.Consumer))
	}
	return s + fmt.Sprintf(" %s already depends on it over %s (%s).", name(*o.Consumer), techWords(o.Existing.Technologies),
		carried(o.Existing.Technologies, o.Existing.MessageCount))
}
