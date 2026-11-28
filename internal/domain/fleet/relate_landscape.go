package fleet

import (
	"maps"
	"slices"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// callerKinds is the order in which a system's service is chosen as the sender of its calls.
var callerKinds = []string{ServiceAPI, ServiceEvents, ServiceMCP, ServiceA2A, ServiceWeb, ServiceWorker}

// callerService is the service of a system that sends the calls the system makes.
func (b *builder) callerService(system string) Ref {
	for _, k := range callerKinds {
		if _, ok := b.services[serviceID(system, k)]; ok {
			return b.serviceRef(serviceID(system, k))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(b.services)) { // a catalog service with another id (the smallest wins)
		if b.services[id].System.ID == system {
			return b.serviceRef(id)
		}
	}
	return b.serviceRef(b.ensureService(system, ServiceWorker).ID)
}

// operationMessage is the message a relation's operation names on the provider ("" when none).
func (b *builder) operationMessage(r *landscape.Relation) string {
	kind := map[string]string{landscape.TechREST: ServiceAPI, landscape.TechMCP: ServiceMCP, landscape.TechA2A: ServiceA2A}[r.Technology]
	if kind == "" || r.Operation.OperationID == "" {
		return ""
	}
	id := serviceID(r.To, kind) + "-" + r.Operation.OperationID
	if _, ok := b.messages[id]; ok {
		return id
	}
	return ""
}

// triggerMessage resolves a bundle trigger to the message that starts the use case.
func (b *builder) triggerMessage(system string, t landscape.Trigger) string {
	var candidates []string
	switch t.Kind {
	case "api":
		kind := map[string]string{"rest": ServiceAPI, "mcp": ServiceMCP, "a2a": ServiceA2A}[t.Via]
		candidates = []string{serviceID(system, kind) + "-" + t.Ref}
	case "agent":
		candidates = []string{serviceID(system, ServiceMCP) + "-" + t.Ref, serviceID(system, ServiceA2A) + "-" + t.Ref}
	case "event":
		candidates = []string{t.Ref}
	}
	for _, id := range candidates {
		if _, ok := b.messages[id]; ok {
			return id
		}
	}
	return ""
}

func (b *builder) relateLandscape() {
	b.relateSpecs()
	for i := range b.l.Relations {
		r := &b.l.Relations[i]
		if _, ok := b.systems[r.From]; !ok {
			continue
		}
		if _, ok := b.systems[r.To]; !ok {
			b.externalSystem(r.To, b.systems[r.From].Domain.ID)
		}
		msgs := b.relationMessages(r)
		for _, id := range msgs {
			b.relateMessage(r, id)
		}
		if len(msgs) > 0 {
			b.relMessages[r.ID] = msgs[0]
		}
		if r.From == r.To {
			continue
		}
		from, to := r.From, r.To
		if r.Technology == landscape.TechEvent { // the consumer depends on the producer
			from, to = r.To, r.From
		}
		b.relate(RelDependsOn, b.systemRef(from), b.systemRef(to), nil, r.Technology, r.Provenance, r.Evidence, r.Business)
	}
}

func (b *builder) relationMessages(r *landscape.Relation) []string {
	if r.Technology != landscape.TechEvent {
		if id := b.operationMessage(r); id != "" {
			return []string{id}
		}
		return nil
	}
	var out []string
	for _, t := range r.Operation.EventTypes {
		if _, ok := b.messages[t]; ok {
			out = append(out, t)
		}
	}
	return out
}

// relateMessage records the sends or receives a landscape relation proves for one message, and
// the triggers and actors of its business facet.
func (b *builder) relateMessage(r *landscape.Relation, id string) {
	m := b.messages[id]
	b.relateCarrier(r, m)
	if r.Business == nil {
		return
	}
	for _, t := range r.Business.Triggers {
		b.actor(r.From, t.Actor)
		if tid := b.triggerMessage(r.From, t); tid != "" && tid != id {
			b.relate(RelTriggers, b.messages[tid].Ref(), m.Ref(), nil, "", r.Provenance, r.Evidence, nil)
		}
	}
}

// relateCarrier records who sends or receives the message of a relation: an event subscription is
// received by the consumer's events service, a published event is sent by the producer's, and a
// call is sent by the caller's service.
func (b *builder) relateCarrier(r *landscape.Relation, m *Message) {
	if r.Technology != landscape.TechEvent {
		b.relate(RelSends, b.callerService(r.From), m.Ref(), nil, r.Technology, r.Provenance, r.Evidence, r.Business)
		return
	}
	var ch *Ref
	if c, ok := b.channelIDs[r.Operation.Channel]; ok {
		ref := b.channelRef(c)
		ch = &ref
	}
	if r.Kind == landscape.RelationSubscription {
		b.relate(RelReceives, m.Ref(), b.serviceRef(b.ensureService(r.To, ServiceEvents).ID), ch, r.Technology, r.Provenance, r.Evidence, r.Business)
		return
	}
	b.relate(RelSends, b.serviceRef(b.ensureService(r.From, ServiceEvents).ID), m.Ref(), ch, r.Technology, r.Provenance, r.Evidence, r.Business)
}

// relateSpecs records what the contract documents prove: a producer sends its event types on
// their channels (which transport them), and a provider receives its queries and commands.
func (b *builder) relateSpecs() {
	for i := range b.l.EventTypes {
		if e := &b.l.EventTypes[i]; b.systems[e.ProducerID] != nil {
			b.relateProduced(e)
		}
	}
	for i := range b.l.Applications {
		a := &b.l.Applications[i]
		for _, as := range a.Assets {
			kind, ok := assetServiceKind[as.Kind]
			if ok && kind != ServiceEvents && len(as.Documents) > 0 {
				b.relateProvided(a.ID, kind, as)
			}
		}
	}
}

// relateProduced: the producer's events service sends the type on each of its channels.
func (b *builder) relateProduced(e *landscape.EventType) {
	prov, ev := b.specEvidence(e.ProducerID, "specs/"+e.ProducerID+"/asyncapi.yaml")
	if spec, ok := b.in.Ecosystem.AsyncAPI[e.ProducerID]; ok && prov == ProvenanceDerived {
		ev = []landscape.Evidence{b.catalogEvidence(spec.Path)}
	}
	m := b.messages[e.Type]
	svc := b.serviceRef(b.ensureService(e.ProducerID, ServiceEvents).ID)
	for _, c := range m.Channels {
		ch := c
		b.relate(RelTransports, ch, m.Ref(), nil, landscape.TechEvent, prov, ev, nil)
		b.relate(RelSends, svc, m.Ref(), &ch, landscape.TechEvent, prov, ev, nil)
	}
	if len(m.Channels) == 0 {
		b.relate(RelSends, svc, m.Ref(), nil, landscape.TechEvent, prov, ev, nil)
	}
}

// relateProvided: a provider's service receives every query and command of one asset.
func (b *builder) relateProvided(app, kind string, as landscape.Asset) {
	prov, ev := b.specEvidence(app, as.Documents[0])
	svc := b.serviceRef(serviceID(app, kind))
	tech := map[string]string{ServiceAPI: landscape.TechREST, ServiceMCP: landscape.TechMCP, ServiceA2A: landscape.TechA2A}[kind]
	for _, op := range as.Operations {
		if m, ok := b.messages[svc.ID+"-"+op.ID]; ok {
			b.relate(RelReceives, m.Ref(), svc, nil, tech, prov, ev, nil)
		}
	}
}
