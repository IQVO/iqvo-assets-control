package usecases

import (
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// The read models below are the published language of the REST API and the MCP server
// (apis/openapi.yaml): field names and optionality match it exactly.

// SnapshotRef identifies the completed snapshot a read answered from.
type SnapshotRef struct {
	ID          string            `json:"id"`
	CompletedAt time.Time         `json:"completedAt"`
	Sources     []snapshot.Source `json:"sources"`
}

// SnapshotView is a snapshot of any status.
type SnapshotView struct {
	ID            string            `json:"id"`
	Sources       []snapshot.Source `json:"sources"`
	Status        string            `json:"status"`
	RequestedAt   time.Time         `json:"requestedAt"`
	StartedAt     *time.Time        `json:"startedAt,omitempty"`
	CompletedAt   *time.Time        `json:"completedAt,omitempty"`
	FailureReason string            `json:"failureReason,omitempty"`
	Stats         *snapshot.Stats   `json:"stats,omitempty"`
}

// DomainView is one domain with its counts.
type DomainView struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Summary          string `json:"summary"`
	Description      string `json:"description,omitempty"`
	TypeOrg          string `json:"typeOrg,omitempty"`
	ApplicationCount int    `json:"applicationCount"`
	EventTypeCount   int    `json:"eventTypeCount"`
}

// DomainDetail is one domain with its applications and boundary-crossing relation counts.
type DomainDetail struct {
	DomainView
	Applications []ApplicationSummary `json:"applications"`
	Inbound      int                  `json:"inbound"`
	Outbound     int                  `json:"outbound"`
}

// ApplicationCounts are the counters of an application summary.
type ApplicationCounts struct {
	Publishes int `json:"publishes"`
	Consumes  int `json:"consumes"`
	Inbound   int `json:"inbound"`
	Outbound  int `json:"outbound"`
	Findings  int `json:"findings"`
}

// ApplicationSummary is one application in a list.
type ApplicationSummary struct {
	ID             string             `json:"id"`
	Name           string             `json:"name"`
	Kind           string             `json:"kind"`
	DomainID       string             `json:"domainId"`
	Classification string             `json:"classification,omitempty"`
	Tier           string             `json:"tier,omitempty"`
	Purpose        string             `json:"purpose,omitempty"`
	Repository     string             `json:"repository"`
	Tags           []string           `json:"tags"`
	AssetKinds     []string           `json:"assetKinds"`
	Standard       landscape.Standard `json:"standard"`
	Counts         ApplicationCounts  `json:"counts"`
}

// ApplicationDetail is one application with everything it exposes, calls and is called by.
type ApplicationDetail struct {
	ApplicationSummary
	Description     string               `json:"description,omitempty"`
	Owners          []string             `json:"owners"`
	Publishes       []string             `json:"publishes"`
	Assets          []landscape.Asset    `json:"assets"`
	Outbound        []landscape.Relation `json:"outbound"`
	Inbound         []landscape.Relation `json:"inbound"`
	EventsPublished []EventSummary       `json:"eventsPublished"`
	EventsConsumed  []EventSummary       `json:"eventsConsumed"`
	Findings        []landscape.Finding  `json:"findings"`
}

// EventSummary is one CloudEvents type in a list.
type EventSummary struct {
	Type             string   `json:"type"`
	Name             string   `json:"name"`
	Entity           string   `json:"entity"`
	DomainID         string   `json:"domainId"`
	ProducerID       string   `json:"producerId"`
	Channel          string   `json:"channel"`
	Stream           string   `json:"stream"`
	ConsumerIDs      []string `json:"consumerIds"`
	NoConsumerReason string   `json:"noConsumerReason,omitempty"`
	Summary          string   `json:"summary,omitempty"`
}

// EventDetail is one CloudEvents type with its schema and subscriptions.
type EventDetail struct {
	EventSummary
	Version       string               `json:"version,omitempty"`
	Description   string               `json:"description,omitempty"`
	Schema        map[string]any       `json:"schema,omitempty"`
	Subscriptions []landscape.Relation `json:"subscriptions"`
}

// GraphView is a graph projection with its snapshot.
type GraphView struct {
	Snapshot SnapshotRef           `json:"snapshot"`
	Nodes    []landscape.GraphNode `json:"nodes"`
	Edges    []landscape.GraphEdge `json:"edges"`
}

// ImpactView is an impact analysis with its snapshot.
type ImpactView struct {
	Snapshot  SnapshotRef            `json:"snapshot"`
	Target    landscape.ImpactTarget `json:"target"`
	Affected  []landscape.Affected   `json:"affected"`
	Relations []landscape.Relation   `json:"relations"`
}

// DiffView is what changed between two completed snapshots.
type DiffView struct {
	From         SnapshotRef                  `json:"from"`
	To           SnapshotRef                  `json:"to"`
	Applications landscape.ApplicationChanges `json:"applications"`
	EventTypes   landscape.EventTypeChanges   `json:"eventTypes"`
	Relations    landscape.RelationChanges    `json:"relations"`
	Findings     landscape.FindingChanges     `json:"findings"`
}

// SearchHit is one search result.
type SearchHit struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	DomainID string `json:"domainId"`
}

// List is a snapshot-scoped list.
type List[T any] struct {
	Snapshot SnapshotRef `json:"snapshot"`
	Items    []T         `json:"items"`
}

// BundleReceipt answers a pushed bundle.
type BundleReceipt struct {
	Application string    `json:"application"`
	Version     string    `json:"version"`
	SHA256      string    `json:"sha256"`
	ReceivedAt  time.Time `json:"receivedAt"`
}

// ViewOf maps a snapshot to its view.
func ViewOf(s *snapshot.Snapshot) SnapshotView {
	v := SnapshotView{ID: s.ID(), Sources: s.Sources(), Status: string(s.Status()), RequestedAt: s.RequestedAt(),
		FailureReason: s.FailureReason(), Stats: s.Stats()}
	if v.Sources == nil {
		v.Sources = []snapshot.Source{}
	}
	if t := s.StartedAt(); !t.IsZero() {
		v.StartedAt = &t
	}
	if t := s.CompletedAt(); !t.IsZero() {
		v.CompletedAt = &t
	}
	return v
}

func refOf(s *snapshot.Snapshot) SnapshotRef {
	src := s.Sources()
	if src == nil {
		src = []snapshot.Source{}
	}
	return SnapshotRef{ID: s.ID(), CompletedAt: s.CompletedAt(), Sources: src}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
