package fleet

import (
	"errors"
	"slices"
)

// Lenses of the architecture graph.
const (
	LensAll         = "all"
	LensDomains     = "domains"
	LensSystems     = "systems"
	LensServices    = "services"
	LensTeams       = "teams"
	LensMessageFlow = "message-flow"
)

var messageTypes = []string{TypeEvent, TypeCommand, TypeQuery}

// lensLayers are the resource types a lens shows, hub first; detail N shows the first N layers.
var lensLayers = map[string][][]string{
	LensDomains:     {{TypeDomain, TypeSubdomain}, {TypeSystem}, {TypeService}, messageTypes},
	LensSystems:     {{TypeDomain, TypeSubdomain, TypeSystem}, {TypeService}, messageTypes, {TypeChannel}},
	LensServices:    {{TypeService}, messageTypes, {TypeChannel}, {TypeSystem, TypeDomain, TypeSubdomain}},
	LensMessageFlow: {{TypeService, TypeEvent, TypeCommand, TypeQuery, TypeChannel}},
	LensTeams:       {{TypeUser, TypeTeam}, {TypeDomain, TypeSubdomain, TypeSystem}, {TypeService}, messageTypes},
	LensAll: {{TypeDomain, TypeSubdomain, TypeSystem, TypeService, TypeEvent, TypeCommand, TypeQuery, TypeChannel,
		TypeUser, TypeTeam}},
}

// DetailContainers is the detail of a lens's default layers plus the containers of its services
// (ADR 0009): each service node holds its containers, linked by `runs` edges.
const DetailContainers = -2

// defaultDetail is the detail a lens opens with.
var defaultDetail = map[string]int{LensDomains: 1, LensSystems: 2, LensServices: 2, LensMessageFlow: 0, LensTeams: 2, LensAll: 0}

// ErrInvalidLens and ErrUnknownFocus are invalid graph queries.
var (
	ErrInvalidLens  = errors.New("lens must be one of all, domains, systems, services, teams, message-flow")
	ErrUnknownFocus = errors.New("the focus resource is not in the snapshot")
)

// GraphQuery selects a projection. Detail 0 is the lens default, -1 every layer; Depth bounds
// the neighbourhood of Focus (default 1). Types, Provenances and Streams filter when set.
type GraphQuery struct {
	Lens        string
	Focus       string
	Depth       int
	Detail      int
	Types       []string
	Provenances []string
	Streams     []string
}

// GraphMetrics ranks a node.
type GraphMetrics struct {
	Inbound  int `json:"inbound"`
	Outbound int `json:"outbound"`
	Rank     int `json:"rank"`
}

// GraphNode is one resource on the graph; its id is `<type>:<id>`.
type GraphNode struct {
	ID       string       `json:"id"`
	Ref      Ref          `json:"ref"`
	Parent   string       `json:"parent,omitempty"`
	DomainID string       `json:"domainId,omitempty"`
	SystemID string       `json:"systemId,omitempty"`
	Metrics  GraphMetrics `json:"metrics"`
	Findings int          `json:"findings"`
}

// GraphEdge merges the relationships between two nodes of one type and technology.
type GraphEdge struct {
	ID              string   `json:"id"`
	From            string   `json:"from"`
	To              string   `json:"to"`
	Type            string   `json:"type"`
	Technology      string   `json:"technology,omitempty"`
	Provenance      []string `json:"provenance"`
	Weight          int      `json:"weight"`
	RelationshipIDs []string `json:"relationshipIds"`
	Label           string   `json:"label,omitempty"`
}

// Graph is one projection of the model.
type Graph struct {
	Lens       string      `json:"lens"`
	Focus      *Ref        `json:"focus,omitempty"`
	Breadcrumb []Ref       `json:"breadcrumb,omitempty"`
	Nodes      []GraphNode `json:"nodes"`
	Edges      []GraphEdge `json:"edges"`
}

// includedTypes are the resource types a query shows.
func includedTypes(q GraphQuery) map[string]bool {
	layers := lensLayers[q.Lens]
	n := q.Detail
	if n == 0 || n == DetailContainers {
		n = defaultDetail[q.Lens]
	}
	if n <= 0 {
		n = len(layers)
	}
	out := map[string]bool{}
	for _, layer := range layers[:min(n, len(layers))] {
		for _, t := range layer {
			if len(q.Types) == 0 || slices.Contains(q.Types, t) {
				out[t] = true
			}
		}
	}
	if q.Detail == DetailContainers && (len(q.Types) == 0 || slices.Contains(q.Types, TypeContainer)) {
		out[TypeContainer] = true
	}
	return out
}

// lift climbs from a resource to the nearest ancestor (or itself) the graph shows. Only a
// resource whose type the lens hides (below its detail) is lifted: one of a shown type that is
// filtered out (by stream or by the focus) takes its relationships away with it.
func (ix *Index) lift(r Ref, shown, types map[string]bool) (Ref, bool) {
	for range 6 {
		if shown[r.Key()] {
			return r, true
		}
		if types[r.Type] {
			return Ref{}, false
		}
		p, ok := ix.parents[r.Key()]
		if !ok {
			return Ref{}, false
		}
		r = p
	}
	return Ref{}, false
}

// streamOf is the stream a resource belongs to ("" when the stream filter does not apply).
func (ix *Index) streamOf(r Ref) string {
	if x, ok := ix.messages[r.ID]; ok && r.Type == TypeEvent {
		return x.Stream
	}
	if c, ok := ix.channels[r.ID]; ok && r.Type == TypeChannel {
		return c.Stream
	}
	return ""
}

// candidates are the nodes a query shows before the focus is applied.
func (ix *Index) candidates(q GraphQuery) map[string]bool {
	types := includedTypes(q)
	shown := map[string]bool{}
	for key, r := range ix.refs {
		if key != r.Key() || !types[r.Type] {
			continue // an alias key (a subdomain addressed as a domain)
		}
		if s := ix.streamOf(r); s != "" && len(q.Streams) > 0 && !slices.Contains(q.Streams, s) {
			continue
		}
		if r.Type == TypeActor {
			continue
		}
		shown[key] = true
	}
	return shown
}
