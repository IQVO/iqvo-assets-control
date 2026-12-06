package fleet

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// systemFacts are the counts of what a system offers and uses.
type systemFacts struct {
	publishes, eventConsumers, consumes, operations, restOperations, surfaces, containers int
}

func (ix *Index) systemFactsOf(s *System) systemFacts {
	var f systemFacts
	f.publishes, f.eventConsumers, f.operations, f.restOperations = ix.offeredCounts(s.ID)
	f.consumes = ix.consumedEvents(s)
	for i := range ix.M.AgentSurfaces {
		if ix.M.AgentSurfaces[i].System.ID == s.ID {
			f.surfaces++
		}
	}
	for i := range ix.M.Containers {
		if ix.M.Containers[i].System.ID == s.ID {
			f.containers++
		}
	}
	return f
}

// offeredCounts counts the events a system publishes, the other systems consuming them, and the
// commands and queries it offers (in all, and over REST).
func (ix *Index) offeredCounts(id string) (publishes, eventConsumers, operations, rest int) {
	consumers := map[string]bool{}
	for i := range ix.M.Messages {
		x := &ix.M.Messages[i]
		if x.System.ID != id {
			continue
		}
		if x.Kind == TypeEvent {
			publishes++
			for _, c := range ix.systemsOfRefs(x.Consumers) {
				consumers[c] = c != "" && c != id
			}
			continue
		}
		operations++
		if ix.operationTechnology(x) == landscape.TechREST {
			rest++
		}
	}
	for _, other := range consumers {
		if other {
			eventConsumers++
		}
	}
	return publishes, eventConsumers, operations, rest
}

// consumedEvents counts the distinct events of other systems a system's services receive.
func (ix *Index) consumedEvents(s *System) int {
	consumed := map[string]bool{}
	for _, svc := range s.Services {
		for _, r := range ix.in[svc.Key()] {
			if r.Type == RelReceives && r.From.Type == TypeEvent && ix.messageSystem(r.From.ID) != s.ID {
				consumed[r.From.ID] = true
			}
		}
	}
	return len(consumed)
}

func (w *briefing) system() {
	s := w.sys
	f := w.ix.systemFactsOf(s)
	w.b.Description = cmp.Or(s.Description, s.Summary)
	where := fmt.Sprintf("in the %s domain", name(s.Domain))
	if s.Subdomain != nil {
		where = fmt.Sprintf("in the %s subdomain of %s", name(*s.Subdomain), name(s.Domain))
	}
	scope := cmp.Or(s.Scope, ScopeInternal)
	sentences := []string{fmt.Sprintf("%s is %s %s system %s%s.", s.Name, article(scope), scope, where, ownedBy(s.Owners))}
	var offers []string
	if f.publishes > 0 {
		offers = append(offers, fmt.Sprintf("publishes %s consumed by %s", plural(f.publishes, "event", ""),
			plural(f.eventConsumers, "system", "")))
	}
	if f.consumes > 0 {
		offers = append(offers, fmt.Sprintf("consumes %s of other systems", plural(f.consumes, "event", "")))
	}
	if f.restOperations > 0 {
		offers = append(offers, fmt.Sprintf("offers %s", plural(f.restOperations, "REST operation", "")))
	}
	if f.surfaces > 0 {
		offers = append(offers, fmt.Sprintf("exposes %s to agents", plural(f.surfaces, "MCP tool or A2A skill", "MCP tools and A2A skills")))
	}
	if len(offers) > 0 {
		sentences = append(sentences, "It "+joinWords(offers)+".")
	}
	sentences = append(sentences, dependencySentence(len(w.b.Upstream), len(w.b.Downstream)))
	w.b.Summary = strings.Join(sentences, " ")
	w.fact("scope", "Scope", scope)
	w.fact("services", "Services", len(s.Services))
	w.fact("containers", "Containers", f.containers)
	w.fact("publishes", "Events published", f.publishes)
	w.fact("eventConsumers", "Systems consuming its events", f.eventConsumers)
	w.fact("consumes", "Events consumed", f.consumes)
	w.fact("restOperations", "REST operations", f.restOperations)
	w.fact("operations", "Commands and queries", f.operations)
	w.fact("agentSurfaces", "Agent surfaces", f.surfaces)
	w.fact("dependsOn", "Depends on", len(w.b.Upstream))
	w.fact("dependedOnBy", "Depended on by", len(w.b.Downstream))
}

// dependencySentence is "It depends on 2 systems and 14 systems depend on it."
func dependencySentence(up, down int) string {
	if up == 0 && down == 0 {
		return "It has no dependency on another system and no system depends on it."
	}
	if down == 0 {
		return fmt.Sprintf("It depends on %s and no system depends on it.", plural(up, "system", ""))
	}
	if up == 0 {
		return fmt.Sprintf("It depends on no other system; %s on it.", dependOn(down))
	}
	return fmt.Sprintf("It depends on %s and %s on it.", plural(up, "system", ""), dependOn(down))
}

func dependOn(n int) string {
	if n == 1 {
		return "1 system depends"
	}
	return fmt.Sprintf("%d systems depend", n)
}

func (w *briefing) service() {
	s := w.ix.services[w.b.Subject.ID]
	w.b.Description = s.Summary
	w.b.Owners = nonNilRefs(s.Owners)
	kinds := make([]string, 0, len(s.Interfaces))
	for _, i := range s.Interfaces {
		kinds = addString(kinds, i.Kind)
	}
	w.b.Summary = fmt.Sprintf("%s is the %s service of %s (%s domain)%s. It has %s (%s), sends %s and receives %s, and runs on %s.",
		s.Name, s.Kind, name(s.System), name(s.Domain), ownedBy(s.Owners), plural(len(s.Interfaces), "interface", ""),
		cmp.Or(joinWords(kinds), "none"), plural(len(s.Sends), "message", ""), plural(len(s.Receives), "message", ""),
		plural(len(s.Containers), "container", ""))
	w.fact("kind", "Kind", s.Kind)
	w.fact("interfaces", "Interfaces", len(s.Interfaces))
	w.fact("sends", "Messages sent", len(s.Sends))
	w.fact("receives", "Messages received", len(s.Receives))
	w.fact("containers", "Containers", len(s.Containers))
}

func (w *briefing) container() {
	c := w.ix.containers[w.b.Subject.ID]
	runtime := c.Runtime
	if c.Technology != "" {
		runtime += ", " + c.Technology
	}
	serves := "no interface"
	if len(c.Serves) > 0 {
		serves = "the " + joinWords(c.Serves) + " " + pluralWord(len(c.Serves), "interface")
	}
	w.b.Summary = fmt.Sprintf("%s is %s %s container (%s) of %s, serving %s. %s", c.Name, article(c.Kind), c.Kind, runtime,
		name(c.System), serves, dependencySentence(len(w.b.Upstream), len(w.b.Downstream)))
	w.b.Summary = strings.Replace(w.b.Summary, ". It ", ". Its system ", 1)
	w.fact("kind", "Kind", c.Kind)
	w.fact("runtime", "Runtime", c.Runtime)
	if c.Technology != "" {
		w.fact("technology", "Technology", c.Technology)
	}
	w.fact("ports", "Ports", len(c.Ports))
	w.fact("serves", "Interfaces served", len(c.Serves))
}

func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}
