package landscape

import (
	"cmp"
	"slices"
	"sort"
	"strings"
)

// reasonKey is the producer-side extension explaining why a type has no consumer.
const reasonKey = "x-no-consumer-reason"

// segmentAliases maps the CloudEvents context segments that differ from the context id
// (scripts/check-orphan-events.mjs SEGMENT_TO_CTX): wes-work-planning publishes `work-planning`.
var segmentAliases = map[string]string{"work-planning": "wes-work-planning"}

type produced struct {
	ctx           string
	channels      map[string]bool
	messageReason string
	channelReason string
	message       Doc
	doc           Doc
	path          string
}

// eventDerivation is the outcome of reading every ecosystem AsyncAPI copy.
type eventDerivation struct {
	produced     map[string]*produced
	declarations []Declaration
}

// deriveEvents mirrors derive() of the ecosystem orphan sensor: a type declared on a channel the
// context owns is produced by it (when its context segment is the context); a type declared on a
// channel it does not own is a consumer declaration.
func deriveEvents(eco Ecosystem, publishes map[string][]string) eventDerivation {
	owners := map[string]string{}
	for _, ctx := range sortedPublishers(publishes) {
		for _, topic := range publishes[ctx] {
			if _, taken := owners[topic]; !taken {
				owners[topic] = ctx
			}
		}
	}
	segToCtx := map[string]string{}
	for ctx := range publishes {
		segToCtx[ctx] = ctx
	}
	for seg, ctx := range segmentAliases {
		segToCtx[seg] = ctx
	}
	out := eventDerivation{produced: map[string]*produced{}}
	for _, ctx := range sortedSpecs(eco.AsyncAPI) {
		spec := eco.AsyncAPI[ctx]
		channels := obj(spec.Doc["channels"])
		for _, key := range sortedKeys(channels) {
			out.scanChannel(eco, ctx, key, obj(channels[key]), spec, publishes, owners, segToCtx)
		}
	}
	return out
}

func (d *eventDerivation) scanChannel(eco Ecosystem, ctx, key string, body Doc, spec SpecFile,
	publishes map[string][]string, owners, segToCtx map[string]string) {
	ch := channelAddress(key, body)
	isOwned := contains(publishes[ctx], ch)
	var consumed []string
	for _, msg := range channelMessages(body, spec.Doc) {
		for _, t := range structuralTypes(msg, spec.Doc) {
			seg, _, _, _ := TypeParts(t)
			if !isOwned {
				consumed = append(consumed, t)
			} else if segToCtx[seg] == ctx { // a foreign type quoted on an owned channel is not production
				d.record(t, ctx, ch, msg, body, spec)
			}
		}
	}
	if len(consumed) > 0 {
		d.declarations = append(d.declarations, Declaration{ApplicationID: ctx, Channel: ch,
			Owner: owners[ch], EventTypes: uniqueSorted(consumed),
			Evidence: Evidence{Repository: eco.Repository, Commit: eco.Commit, Path: spec.Path,
				Note: ctx + " declares channel " + ch}})
	}
}

func (d *eventDerivation) record(t, ctx, ch string, msg, channel Doc, spec SpecFile) {
	e := d.produced[t]
	if e == nil {
		e = &produced{ctx: ctx, channels: map[string]bool{}, message: msg, doc: spec.Doc, path: spec.Path}
		d.produced[t] = e
	}
	e.channels[ch] = true
	if e.messageReason == "" {
		e.messageReason = str(msg[reasonKey])
	}
	if e.channelReason == "" {
		e.channelReason = str(channel[reasonKey])
	}
	if strings.HasSuffix(ch, ".events") {
		e.message = msg // the integration declaration describes the type best
	}
}

func sortedSpecs(m map[string]SpecFile) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedPublishers(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// eventTypes turns the produced map into EventTypes (consumers are filled in from relations).
func (d *eventDerivation) eventTypes(allowlist map[string]string, domainOf map[string]string) []EventType {
	out := make([]EventType, 0, len(d.produced))
	for t, e := range d.produced {
		_, entity, name, _ := TypeParts(t)
		channels := setToSorted(e.channels)
		primary, stream := channels[0], StreamAnalytics
		for _, c := range channels {
			if strings.HasSuffix(c, ".events") {
				primary, stream = c, StreamEvents
				break
			}
		}
		reason := e.messageReason
		if reason == "" {
			reason = e.channelReason
		}
		if reason == "" {
			reason = strings.TrimSpace(allowlist[t])
		}
		summary := str(e.message["summary"])
		if summary == "" {
			summary = str(e.message["title"])
		}
		out = append(out, EventType{Type: t, Name: name, Entity: entity, DomainID: domainOf[e.ctx], ProducerID: e.ctx,
			Channel: primary, Channels: channels, Stream: stream, NoConsumerReason: reason, Summary: summary,
			Version: str(obj(e.doc["info"])["version"]), Description: str(e.message["description"]),
			Schema: deref(e.doc, e.message["payload"]), SpecPath: e.path})
	}
	slices.SortFunc(out, func(a, b EventType) int { return cmp.Compare(a.Type, b.Type) })
	return out
}

// derivedRelations turns consumer declarations of produced types into derived subscriptions, one
// per producer, consumer and channel.
func (d *eventDerivation) derivedRelations(eco Ecosystem) []Relation {
	var out []Relation
	for _, decl := range d.declarations {
		byProducer := map[string][]string{}
		for _, t := range decl.EventTypes {
			if e, ok := d.produced[t]; ok && e.ctx != decl.ApplicationID {
				byProducer[e.ctx] = append(byProducer[e.ctx], t)
			}
		}
		for _, producer := range sortedPublishers(byProducer) {
			out = append(out, Relation{
				ID:   stableID("rel-", ProvenanceDerived, RelationSubscription, producer, decl.ApplicationID, decl.Channel),
				Kind: RelationSubscription, Technology: TechEvent, From: producer, To: decl.ApplicationID,
				Operation:  OperationRef{AssetID: producer + "/" + AssetAsyncAPI, Channel: decl.Channel, EventTypes: byProducer[producer]},
				Provenance: ProvenanceDerived,
				Evidence: []Evidence{decl.Evidence, {Repository: eco.Repository, Commit: eco.Commit,
					Path: d.produced[byProducer[producer][0]].path, Note: producer + " produces the types"}},
			})
		}
	}
	return out
}
