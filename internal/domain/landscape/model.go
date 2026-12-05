// Package landscape is the core of iqvo-assets-control: the model of the IQVO fleet as of one
// snapshot (domains, applications, assets, operations, event types, relations, findings), the
// derivation rules that build it from the ecosystem catalog, System Assets bundles and pinned
// contracts (ADR 0002), and the projections served to readers (graph, impact, diff).
//
// The package is pure: no I/O. Adapters hand it already decoded documents (Doc).
package landscape

import "strings"

// Application kinds (System Assets standard, Part 0).
const (
	KindBoundedContext = "bounded-context"
	KindExperience     = "experience"
	KindAgent          = "agent"
	KindPlatform       = "platform"
	KindTestDouble     = "test-double"
)

// Asset kinds (System Assets standard, Part A).
const (
	AssetOpenAPI  = "openapi"
	AssetAsyncAPI = "asyncapi"
	AssetMCP      = "mcp"
	AssetA2A      = "a2a"
)

// Relation technologies, kinds and provenances.
const (
	TechREST  = "rest"
	TechEvent = "event"
	TechMCP   = "mcp"
	TechA2A   = "a2a"

	RelationInteraction  = "interaction"
	RelationSubscription = "subscription"

	ProvenanceDeclared = "declared"
	ProvenanceDerived  = "derived"
	ProvenancePinned   = "pinned"
)

// Event streams.
const (
	StreamEvents    = "events"
	StreamAnalytics = "analytics"
)

// Standard levels of an application.
const (
	LevelBundle  = "bundle"
	LevelCatalog = "catalog"
)

// Domain is an EventCatalog domain or subdomain, or one config/applications.yaml declares. The
// Owners of a registry domain are the catalog's user or team ids it names (the catalog's front
// matter owns the owners of a domain it defines).
type Domain struct {
	ID          string
	Name        string
	Summary     string
	Description string
	TypeOrg     string
	Owners      []string
}

// Standard is how an application is described: by a System Assets bundle or by the catalog only.
type Standard struct {
	Level         string `json:"level"`
	BundleVersion string `json:"bundleVersion,omitempty"`
}

// Application is one repository of the fleet (id == repository name).
type Application struct {
	ID             string
	Name           string
	Kind           string
	DomainID       string
	Classification string
	Tier           string
	Purpose        string
	Description    string
	Repository     string
	Tags           []string
	Owners         []string
	Publishes      []string
	Standard       Standard
	Assets         []Asset
}

// Asset is one machine-readable contract an application exposes.
type Asset struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Version     string      `json:"version,omitempty"`
	SpecVersion string      `json:"specVersion,omitempty"`
	Exposure    string      `json:"exposure,omitempty"`
	Documents   []string    `json:"documents"`
	Operations  []Operation `json:"operations"`
}

// Operation is something invocable on an asset.
type Operation struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Summary    string   `json:"summary,omitempty"`
	Method     string   `json:"method,omitempty"`
	Path       string   `json:"path,omitempty"`
	Channel    string   `json:"channel,omitempty"`
	EventTypes []string `json:"eventTypes,omitempty"`
	Effect     string   `json:"effect,omitempty"`
	Authority  string   `json:"authority,omitempty"`
	// NoEventReason is why a write operation raises no event: its x-no-event-reason, or a
	// generic reason when the spec marks it retired (x-retired) or deprecated.
	NoEventReason string `json:"noEventReason,omitempty"`
}

// EventType is one CloudEvents type and its producer.
type EventType struct {
	Type             string
	Name             string
	Entity           string
	DomainID         string
	ProducerID       string
	Channel          string
	Channels         []string
	Stream           string
	ConsumerIDs      []string
	NoConsumerReason string
	Summary          string
	Version          string
	Description      string
	Schema           map[string]any
	// SpecPath is the ecosystem AsyncAPI copy the type was read from (`specs/<ctx>/asyncapi.yaml`).
	SpecPath string
}

// OperationRef locates the operation a relation invokes or subscribes to.
type OperationRef struct {
	AssetID     string   `json:"assetId"`
	OperationID string   `json:"operationId,omitempty"`
	Method      string   `json:"method,omitempty"`
	Path        string   `json:"path,omitempty"`
	Channel     string   `json:"channel,omitempty"`
	EventTypes  []string `json:"eventTypes,omitempty"`
}

// Trigger is one entry point that runs the use case behind an interaction.
type Trigger struct {
	Kind  string `json:"kind"`
	Via   string `json:"via,omitempty"`
	Ref   string `json:"ref"`
	Actor string `json:"actor"`
}

// Business holds the business facets of a declared relation (standard B.4).
type Business struct {
	Capability  string    `json:"capability,omitempty"`
	Process     string    `json:"process,omitempty"`
	UseCase     string    `json:"useCase,omitempty"`
	UseCases    []string  `json:"useCases,omitempty"`
	Projection  string    `json:"projection,omitempty"`
	Purpose     string    `json:"purpose,omitempty"`
	Criticality string    `json:"criticality,omitempty"`
	OnFailure   string    `json:"onFailure,omitempty"`
	Triggers    []Trigger `json:"triggers,omitempty"`
}

// Evidence is a file that proves a relation or a finding.
type Evidence struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit,omitempty"`
	Path       string `json:"path"`
	// Field is the RFC 6901 JSON pointer of the field of the document the finding judged (the
	// object that lacks one it should have), empty when the whole document is the evidence.
	Field string `json:"field,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Relation is one directed edge between two applications in flow direction.
type Relation struct {
	ID         string       `json:"id"`
	Kind       string       `json:"kind"`
	Technology string       `json:"technology"`
	From       string       `json:"from"`
	To         string       `json:"to"`
	Operation  OperationRef `json:"operation"`
	Provenance string       `json:"provenance"`
	Business   *Business    `json:"business,omitempty"`
	Evidence   []Evidence   `json:"evidence"`
}

// Finding is a drift or consistency fact about the landscape.
type Finding struct {
	ID            string     `json:"id"`
	Code          string     `json:"code"`
	Severity      string     `json:"severity"`
	SubjectType   string     `json:"subjectType"`
	SubjectID     string     `json:"subjectId"`
	ApplicationID string     `json:"applicationId,omitempty"`
	Message       string     `json:"message"`
	Evidence      []Evidence `json:"evidence"`
}

// Declaration is a context declaring a channel it does not own (a consumer declaration). It only
// lives during an import: it feeds derived relations and findings and is not persisted.
type Declaration struct {
	ApplicationID string
	Channel       string
	Owner         string
	EventTypes    []string
	Evidence      Evidence
}

// Landscape is the whole architecture as of one snapshot.
type Landscape struct {
	Domains      []Domain
	Applications []Application
	EventTypes   []EventType
	Relations    []Relation
	Findings     []Finding
	Declarations []Declaration
}

// Application returns the application with the id.
func (l *Landscape) Application(id string) (Application, bool) {
	for i := range l.Applications {
		if l.Applications[i].ID == id {
			return l.Applications[i], true
		}
	}
	return Application{}, false
}

// Domain returns the domain with the id.
func (l *Landscape) Domain(id string) (Domain, bool) {
	for _, d := range l.Domains {
		if d.ID == id {
			return d, true
		}
	}
	return Domain{}, false
}

// EventType returns the event type with the CloudEvents type.
func (l *Landscape) EventType(t string) (EventType, bool) {
	for i := range l.EventTypes {
		if l.EventTypes[i].Type == t {
			return l.EventTypes[i], true
		}
	}
	return EventType{}, false
}

// Asset returns the asset with the id, whichever application exposes it.
func (l *Landscape) Asset(id string) (Asset, bool) {
	for i := range l.Applications {
		for _, a := range l.Applications[i].Assets {
			if a.ID == id {
				return a, true
			}
		}
	}
	return Asset{}, false
}

// AssetOwner is the application id part of an asset id (`inventory-storage/openapi`).
func AssetOwner(assetID string) string {
	for i := 0; i < len(assetID); i++ {
		if assetID[i] == '/' {
			return assetID[:i]
		}
	}
	return assetID
}

// classifications are the strategic classifications a bounded context may carry.
var classifications = []string{"Core", "Supporting", "Generic"}

// Classification normalises a catalogued classification to one of Core, Supporting or Generic:
// a compound value ("Generic/Supporting") keeps its first recognised part, anything else is "".
func Classification(raw string) string {
	for part := range strings.SplitSeq(raw, "/") {
		part = strings.TrimSpace(part)
		for _, c := range classifications {
			if strings.EqualFold(part, c) {
				return c
			}
		}
	}
	return ""
}

// StreamOf is the stream of a channel: analytics for `*.analytics`, events otherwise.
func StreamOf(channel string) string {
	if strings.HasSuffix(channel, ".analytics") {
		return StreamAnalytics
	}
	return StreamEvents
}
