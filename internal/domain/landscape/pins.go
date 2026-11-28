package landscape

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

// PinnedFile is the path of the pin registry inside an application repository.
const PinnedFile = "contracts/pinned.json"

// pinnedRelations turns every pin of another application's contract into a pinned relation:
// an openapi* pin is a REST dependency (pinning repo -> producer), an asyncapi* pin an event
// subscription (producer -> pinning repo). Self-pins and pins of non-applications are ignored.
func pinnedRelations(sets []PinSet, isApp func(string) bool) []Relation {
	var out []Relation
	for _, set := range sets {
		if !isApp(set.Application) {
			continue
		}
		for _, pin := range set.Pins {
			producer := pin.Repo[strings.LastIndex(pin.Repo, "/")+1:]
			if producer == set.Application || !isApp(producer) {
				continue
			}
			base := path.Base(pin.Path)
			ev := Evidence{Repository: set.Repository, Commit: set.Commit, Path: PinnedFile,
				Note: "pins " + pin.Repo + ":" + pin.Path + " as " + pin.Local}
			r, ok := pinRelation(set.Application, producer, base)
			if !ok {
				continue
			}
			r.Provenance = ProvenancePinned
			r.ID = stableID("rel-", ProvenancePinned, r.Kind, r.Technology, r.From, r.To, r.Operation.AssetID)
			r.Evidence = []Evidence{ev}
			out = append(out, r)
		}
	}
	return out
}

// pinRelation is the relation a pin of producer's file base implies: openapi* = rest from the
// pinning application, asyncapi* = an event subscription to it; any other file implies none.
func pinRelation(app, producer, base string) (Relation, bool) {
	if strings.HasPrefix(base, "openapi") {
		return Relation{Kind: RelationInteraction, Technology: TechREST, From: app, To: producer,
			Operation: OperationRef{AssetID: producer + "/" + strings.TrimSuffix(base, path.Ext(base))}}, true
	}
	if strings.HasPrefix(base, "asyncapi") {
		return Relation{Kind: RelationSubscription, Technology: TechEvent, From: producer, To: app,
			Operation: OperationRef{AssetID: producer + "/" + AssetAsyncAPI}}, true
	}
	return Relation{}, false
}

// mergeRelations collapses relations with the same id into one, unioning their evidence and
// event types, and sorts the result by id.
func mergeRelations(rels []Relation) []Relation {
	byID := map[string]int{}
	var out []Relation
	for _, r := range rels {
		i, ok := byID[r.ID]
		if !ok {
			byID[r.ID] = len(out)
			out = append(out, r)
			continue
		}
		cur := &out[i]
		for _, e := range r.Evidence {
			if !containsEvidence(cur.Evidence, e) {
				cur.Evidence = append(cur.Evidence, e)
			}
		}
		if len(r.Operation.EventTypes) > 0 {
			cur.Operation.EventTypes = uniqueSorted(append(cur.Operation.EventTypes, r.Operation.EventTypes...))
		}
	}
	slices.SortFunc(out, func(a, b Relation) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

func containsEvidence(list []Evidence, e Evidence) bool {
	for _, x := range list {
		if x == e {
			return true
		}
	}
	return false
}
