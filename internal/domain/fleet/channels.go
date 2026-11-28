package fleet

import (
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func (b *builder) channelRef(id string) Ref {
	c := b.channels[id]
	return Ref{Type: TypeChannel, ID: c.ID, Name: c.Name}
}

// ensureChannel returns the channel of an id or address, recording an uncatalogued address.
func (b *builder) ensureChannel(idOrAddress string) *Channel {
	if id, ok := b.channelIDs[idOrAddress]; ok {
		return b.channels[id]
	}
	c := &Channel{ID: idOrAddress, Name: idOrAddress, Address: idOrAddress, Protocol: "kafka",
		Stream: landscape.StreamOf(idOrAddress), Messages: []Ref{}, Producers: []Ref{}, Consumers: []Ref{}}
	b.channels[c.ID] = c
	b.channelIDs[c.ID] = c.ID
	return c
}

func (b *builder) buildChannels() {
	entries, _ := b.catalogEntries(landscape.EntryChannel)
	for _, e := range entries {
		f := e.Front
		id := str(f["id"])
		address := str(f["address"])
		if address == "" {
			address = id
		}
		c := &Channel{ID: id, Name: str(f["name"]), Address: address, Protocol: "kafka", Stream: landscape.StreamOf(address),
			Messages: []Ref{}, Producers: []Ref{}, Consumers: []Ref{}}
		if c.Name == "" {
			c.Name = id
		}
		b.channels[id] = c
		b.channelIDs[id], b.channelIDs[address] = id, id
	}
	owners := b.topicOwners()
	for i := range b.l.EventTypes {
		e := &b.l.EventTypes[i]
		m := b.messages[e.Type]
		for _, address := range e.Channels {
			c := b.ensureChannel(address)
			m.Channels = addRef(m.Channels, b.channelRef(c.ID))
			if _, ok := owners[c.Address]; !ok && e.ProducerID != "" {
				owners[c.Address] = e.ProducerID
			}
		}
	}
	for _, c := range b.channels {
		if _, known := b.systems[owners[c.Address]]; known {
			ref := b.systemRef(owners[c.Address])
			c.Owner = &ref
		}
	}
}

// topicOwners maps a catalogue topic to the first application that publishes it.
func (b *builder) topicOwners() map[string]string {
	owners := map[string]string{}
	for i := range b.l.Applications {
		for _, t := range b.l.Applications[i].Publishes {
			if _, taken := owners[t]; !taken {
				owners[t] = b.l.Applications[i].ID
			}
		}
	}
	return owners
}

func (b *builder) buildEntities() {
	for i := range b.l.EventTypes {
		e := &b.l.EventTypes[i]
		m := b.messages[e.Type]
		if e.Entity == "" || m.System.ID == "" {
			continue
		}
		id := m.System.ID + "." + e.Entity
		ent, ok := b.entities[id]
		if !ok {
			ent = &Entity{ID: id, Name: e.Entity, System: m.System, Domain: m.Domain, Messages: []Ref{}}
			b.entities[id] = ent
			sys := b.systems[m.System.ID]
			sys.Entities = addRef(sys.Entities, Ref{Type: TypeEntity, ID: id, Name: e.Entity})
		}
		ent.Messages = addRef(ent.Messages, m.Ref())
		ref := Ref{Type: TypeEntity, ID: id, Name: e.Entity}
		m.Entity = &ref
	}
}
