package fleet

import (
	"cmp"
	"slices"
	"strings"
)

// ResourcesRow is one row of a resource's Resources table: another resource and how the two
// relate, seen from the resource.
type ResourcesRow struct {
	Resource       Ref      `json:"resource"`
	Relationship   string   `json:"relationship"`
	Direction      string   `json:"direction"`
	Provenance     []string `json:"provenance"`
	RelationshipID string   `json:"relationshipId"`
}

// Directions of a Resources row.
const (
	Inbound  = "inbound"
	Outbound = "outbound"
)

// rowLabels names a relationship seen from its source (outbound) and its target (inbound).
var rowLabels = map[string][2]string{
	RelSends:      {"Produces", "Produces"},
	RelReceives:   {"Consumes", "Consumes"},
	RelTransports: {"Transports", "Transports"},
	RelContains:   {"Contains", "Contained in"},
	RelOwns:       {"Owns", "Owned by"},
	RelTriggers:   {"Triggers", "Triggered by"},
	RelDependsOn:  {"Depends on", "Depended on by"},
	RelRuns:       {"Runs", "Run by"},
}

// Resources is the Resources table of r: every relationship it takes part in, the flows it
// appears in (or, for a flow, the resources that appear in it). A service that sends and
// receives the same message has one "Produces & consumes" row.
func (ix *Index) Resources(r Ref) []ResourcesRow {
	rows := []ResourcesRow{}
	for _, rel := range ix.out[r.Key()] {
		rows = append(rows, ResourcesRow{Resource: rel.To, Relationship: rowLabels[rel.Type][0], Direction: Outbound,
			Provenance: rel.Provenance, RelationshipID: rel.ID})
	}
	for _, rel := range ix.in[r.Key()] {
		rows = append(rows, ResourcesRow{Resource: rel.From, Relationship: rowLabels[rel.Type][1], Direction: Inbound,
			Provenance: rel.Provenance, RelationshipID: rel.ID})
	}
	rows = mergeProduceConsume(rows)
	for _, f := range ix.M.Flows {
		if r.Type == TypeFlow && r.ID == f.ID {
			for _, res := range f.Resources {
				rows = append(rows, ResourcesRow{Resource: res, Relationship: "Appears in", Direction: Outbound,
					Provenance: []string{flowProvenance(f)}, RelationshipID: f.ID})
			}
			continue
		}
		for _, res := range f.Resources {
			if res.Key() == r.Key() {
				rows = append(rows, ResourcesRow{Resource: Ref{Type: TypeFlow, ID: f.ID, Name: f.Name}, Relationship: "Appears in",
					Direction: Inbound, Provenance: []string{flowProvenance(f)}, RelationshipID: f.ID})
			}
		}
	}
	slices.SortFunc(rows, func(a, b ResourcesRow) int {
		return cmp.Or(strings.Compare(a.Relationship, b.Relationship), strings.Compare(a.Resource.Key(), b.Resource.Key()),
			strings.Compare(a.RelationshipID, b.RelationshipID))
	})
	return rows
}

func flowProvenance(f Flow) string {
	if f.Source == "catalog" {
		return ProvenanceCatalog
	}
	return ProvenanceDeclared
}

// mergeProduceConsume folds a Produces and a Consumes row about the same resource into one.
func mergeProduceConsume(rows []ResourcesRow) []ResourcesRow {
	produces := map[string]int{}
	for i, row := range rows {
		if row.Relationship == "Produces" {
			produces[row.Resource.Key()+row.Direction] = i
		}
	}
	out := make([]ResourcesRow, 0, len(rows))
	for _, row := range rows {
		if i, ok := produces[row.Resource.Key()+row.Direction]; ok && row.Relationship == "Consumes" {
			p := append([]string{}, rows[i].Provenance...)
			for _, x := range row.Provenance {
				p = addString(p, x)
			}
			rows[i].Relationship, rows[i].Provenance = "Produces & consumes", p
			continue
		}
		out = append(out, row)
	}
	for i := range out { // the merged rows were updated in place after they were copied
		if j, ok := produces[out[i].Resource.Key()+out[i].Direction]; ok && out[i].Relationship == "Produces" {
			out[i] = rows[j]
		}
	}
	return out
}

// ContextMap is a system context diagram (C4 level 1): the system, its actors, the systems it
// depends on (upstream) and those that depend on it (downstream).
type ContextMap struct {
	System     Ref                  `json:"system"`
	Actors     []Actor              `json:"actors"`
	Upstream   []SystemRelationship `json:"upstream"`
	Downstream []SystemRelationship `json:"downstream"`
}

// ContextMapOf is the context map of a system.
func (ix *Index) ContextMapOf(id string) (ContextMap, bool) {
	s, ok := ix.systems[id]
	if !ok {
		return ContextMap{}, false
	}
	return ContextMap{System: Ref{Type: TypeSystem, ID: s.ID, Name: s.Name}, Actors: s.Actors, Upstream: s.DependsOn,
		Downstream: s.DependedOnBy}, true
}
