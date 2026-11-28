package landscape

import (
	"path"
	"sort"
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
			var r Relation
			switch {
			case strings.HasPrefix(base, "openapi"):
				asset := producer + "/" + strings.TrimSuffix(base, path.Ext(base))
				r = Relation{Kind: RelationInteraction, Technology: TechREST, From: set.Application, To: producer,
					Operation: OperationRef{AssetID: asset}}
			case strings.HasPrefix(base, "asyncapi"):
				r = Relation{Kind: RelationSubscription, Technology: TechEvent, From: producer, To: set.Application,
					Operation: OperationRef{AssetID: producer + "/" + AssetAsyncAPI}}
			default:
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
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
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
