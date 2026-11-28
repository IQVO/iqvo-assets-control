package landscape

import (
	"strings"
)

// Graph granularities and node types.
const (
	GranularityDomain      = "domain"
	GranularityApplication = "application"
	GranularityEvent       = "event"

	NodeDomain      = "domain"
	NodeApplication = "application"
	NodeEvent       = "event"
)

// GraphQuery selects a projection. Empty sets mean "all".
type GraphQuery struct {
	Granularity  string
	Technologies []string
	Domains      []string
	Provenances  []string
	Streams      []string
	Focus        string
	Depth        int
}

// GraphMetrics are the Kiali-style node metrics: edge counts and rank by inbound edges.
type GraphMetrics struct {
	Inbound  int `json:"inbound"`
	Outbound int `json:"outbound"`
	Rank     int `json:"rank"`
}

// GraphNode is one node of a projection.
type GraphNode struct {
	ID             string       `json:"id"`
	Type           string       `json:"type"`
	Label          string       `json:"label"`
	Parent         string       `json:"parent,omitempty"`
	DomainID       string       `json:"domainId,omitempty"`
	Kind           string       `json:"kind,omitempty"`
	Classification string       `json:"classification,omitempty"`
	Metrics        GraphMetrics `json:"metrics"`
	Findings       int          `json:"findings"`
}

// GraphEdge is one merged edge: every relation of the same endpoints and technology.
type GraphEdge struct {
	ID          string   `json:"id"`
	From        string   `json:"from"`
	To          string   `json:"to"`
	Technology  string   `json:"technology"`
	Provenance  []string `json:"provenance"`
	Weight      int      `json:"weight"`
	RelationIDs []string `json:"relationIds"`
	Label       string   `json:"label,omitempty"`
	eventTypes  map[string]bool
	operations  map[string]bool
}

// Graph is a projection of the landscape.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// DomainNodeID and EventNodeID are the node ids of domain and event nodes; application nodes use
// the application id.
func DomainNodeID(id string) string { return "domain:" + id }

// EventNodeID is the node id of an event type node.
func EventNodeID(t string) string { return "event:" + t }

// StreamOf is the stream of a channel: analytics for `*.analytics`, events otherwise.
func StreamOf(channel string) string {
	if strings.HasSuffix(channel, ".analytics") {
		return StreamAnalytics
	}
	return StreamEvents
}

func allowed(set []string, v string) bool { return len(set) == 0 || contains(set, v) }

// selectRelations keeps the relations of the query between two known, distinct applications.
func (l *Landscape) selectRelations(q GraphQuery, apps map[string]*Application) []Relation {
	var out []Relation
	for _, r := range l.Relations {
		from, okF := apps[r.From]
		to, okT := apps[r.To]
		if !okF || !okT || r.From == r.To || !allowed(q.Technologies, r.Technology) || !allowed(q.Provenances, r.Provenance) {
			continue
		}
		if r.Technology == TechEvent && r.Operation.Channel != "" && !allowed(q.Streams, StreamOf(r.Operation.Channel)) {
			continue
		}
		if len(q.Domains) > 0 && !contains(q.Domains, from.DomainID) && !contains(q.Domains, to.DomainID) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// reach is every application within depth hops of focus over rels, ignoring direction.
func reach(focus string, depth int, rels []Relation) map[string]bool {
	adj := map[string][]string{}
	for _, r := range rels {
		adj[r.From] = append(adj[r.From], r.To)
		adj[r.To] = append(adj[r.To], r.From)
	}
	seen := map[string]bool{focus: true}
	frontier := []string{focus}
	for d := 0; d < depth; d++ {
		var next []string
		for _, n := range frontier {
			for _, m := range adj[n] {
				if !seen[m] {
					seen[m] = true
					next = append(next, m)
				}
			}
		}
		frontier = next
	}
	return seen
}

// Graph projects the landscape for q (granularity domain | application | event).
func (l *Landscape) Graph(q GraphQuery) Graph {
	apps := map[string]*Application{}
	for i := range l.Applications {
		apps[l.Applications[i].ID] = &l.Applications[i]
	}
	rels := l.selectRelations(q, apps)
	included := map[string]bool{}
	if q.Focus != "" {
		included = reach(q.Focus, max(q.Depth, 1), rels)
		var kept []Relation
		for _, r := range rels {
			if included[r.From] && included[r.To] {
				kept = append(kept, r)
			}
		}
		rels = kept
	} else {
		for id, a := range apps {
			if allowed(q.Domains, a.DomainID) {
				included[id] = true
			}
		}
		for _, r := range rels {
			included[r.From], included[r.To] = true, true
		}
	}
	b := newGraphBuilder(l, apps)
	switch q.Granularity {
	case GranularityDomain:
		b.domainView(included, rels)
	case GranularityEvent:
		b.applicationView(included, rels, true, q)
	default:
		b.applicationView(included, rels, false, q)
	}
	return b.finish()
}
