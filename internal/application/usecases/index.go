package usecases

import (
	"sort"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// indexed is a loaded landscape with the per-application read models precomputed once.
type indexed struct {
	l         *landscape.Landscape
	summaries map[string]ApplicationSummary
	consumed  map[string][]string
}

var assetKindOrder = map[string]int{landscape.AssetOpenAPI: 0, landscape.AssetAsyncAPI: 1, landscape.AssetMCP: 2, landscape.AssetA2A: 3}

func newIndexed(l *landscape.Landscape) *indexed {
	ix := &indexed{l: l, summaries: map[string]ApplicationSummary{}, consumed: map[string][]string{}}
	normalize(l)
	counts := map[string]*ApplicationCounts{}
	for i := range l.Applications {
		counts[l.Applications[i].ID] = &ApplicationCounts{}
	}
	for _, e := range l.EventTypes {
		if c, ok := counts[e.ProducerID]; ok {
			c.Publishes++
		}
	}
	consumed := countRelations(l, counts)
	for _, f := range l.Findings {
		if c, ok := counts[f.ApplicationID]; ok {
			c.Findings++
		}
	}
	for i := range l.Applications {
		a := &l.Applications[i]
		types := keys(consumed[a.ID])
		ix.consumed[a.ID] = types
		c := counts[a.ID]
		c.Consumes = len(types)
		ix.summaries[a.ID] = summaryOf(a, *c)
	}
	return ix
}

// countRelations counts each application's inbound and outbound relations and returns the event
// types each one consumes.
func countRelations(l *landscape.Landscape, counts map[string]*ApplicationCounts) map[string]map[string]bool {
	consumed := map[string]map[string]bool{}
	for _, r := range l.Relations {
		if r.From == r.To {
			continue
		}
		if c, ok := counts[r.From]; ok {
			c.Outbound++
		}
		if c, ok := counts[r.To]; ok {
			c.Inbound++
		}
		if r.Kind != landscape.RelationSubscription {
			continue
		}
		if consumed[r.To] == nil {
			consumed[r.To] = map[string]bool{}
		}
		for _, t := range r.Operation.EventTypes {
			consumed[r.To][t] = true
		}
	}
	return consumed
}

// normalize gives every list of the landscape a non-nil value, so JSON never carries null.
func normalize(l *landscape.Landscape) {
	for i := range l.Applications {
		a := &l.Applications[i]
		a.Tags, a.Owners, a.Publishes, a.Assets = nonNil(a.Tags), nonNil(a.Owners), nonNil(a.Publishes), nonNil(a.Assets)
		for j := range a.Assets {
			a.Assets[j].Documents, a.Assets[j].Operations = nonNil(a.Assets[j].Documents), nonNil(a.Assets[j].Operations)
		}
	}
	for i := range l.EventTypes {
		l.EventTypes[i].ConsumerIDs = nonNil(l.EventTypes[i].ConsumerIDs)
	}
	for i := range l.Relations {
		l.Relations[i].Evidence = nonNil(l.Relations[i].Evidence)
	}
	for i := range l.Findings {
		l.Findings[i].Evidence = nonNil(l.Findings[i].Evidence)
	}
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func summaryOf(a *landscape.Application, c ApplicationCounts) ApplicationSummary {
	kinds := map[string]bool{}
	for _, as := range a.Assets {
		kinds[as.Kind] = true
	}
	ak := keys(kinds)
	sort.SliceStable(ak, func(i, j int) bool { return assetKindOrder[ak[i]] < assetKindOrder[ak[j]] })
	return ApplicationSummary{ID: a.ID, Name: a.Name, Kind: a.Kind, DomainID: a.DomainID, Classification: a.Classification,
		Tier: a.Tier, Purpose: a.Purpose, Repository: a.Repository, Tags: nonNil(a.Tags), AssetKinds: ak,
		Standard: a.Standard, Counts: c}
}

func eventSummary(e *landscape.EventType) EventSummary {
	return EventSummary{Type: e.Type, Name: e.Name, Entity: e.Entity, DomainID: e.DomainID, ProducerID: e.ProducerID,
		Channel: e.Channel, Stream: e.Stream, ConsumerIDs: nonNil(e.ConsumerIDs), NoConsumerReason: e.NoConsumerReason,
		Summary: e.Summary}
}
