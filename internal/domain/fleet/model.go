// Package fleet is the fleet modelled in EventCatalog's primitives (domains, subdomains,
// systems, services, messages, channels, flows, entities, owners, actors and the relationships
// between them), plus what EventCatalog does not have: every relationship carries its
// provenances and evidence, and the model carries the drift findings. Build projects one
// landscape (the derivation of package landscape) and the ecosystem catalog's front matter into
// a Model; Graph, Resources, ContextMap, Impact and Diff answer questions over it. Pure: no I/O.
package fleet

import (
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Resource types (EventCatalog's, plus actor).
const (
	TypeDomain    = "domain"
	TypeSubdomain = "subdomain"
	TypeSystem    = "system"
	TypeService   = "service"
	TypeEvent     = "event"
	TypeCommand   = "command"
	TypeQuery     = "query"
	TypeChannel   = "channel"
	TypeFlow      = "flow"
	TypeEntity    = "entity"
	TypeUser      = "user"
	TypeTeam      = "team"
	TypeActor     = "actor"
	TypeJourney   = "journey"
)

// Provenances of a relationship.
const (
	ProvenanceCatalog  = "catalog"
	ProvenanceDeclared = landscape.ProvenanceDeclared
	ProvenanceDerived  = landscape.ProvenanceDerived
	ProvenancePinned   = landscape.ProvenancePinned
)

// Relationship types.
const (
	RelSends      = "sends"
	RelReceives   = "receives"
	RelTransports = "transports"
	RelContains   = "contains"
	RelOwns       = "owns"
	RelTriggers   = "triggers"
	RelDependsOn  = "dependsOn"
)

// Service kinds.
const (
	ServiceAPI    = "api"
	ServiceEvents = "events"
	ServiceMCP    = "mcp"
	ServiceA2A    = "a2a"
	ServiceWeb    = "web"
	ServiceWorker = "worker"
)

// System scopes.
const (
	ScopeInternal = "internal"
	ScopeExternal = "external"
)

// Ref points at one resource.
type Ref struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	Name    string `json:"name"`
}

// Key is the graph node id of a resource: `<type>:<id>`.
func (r Ref) Key() string { return r.Type + ":" + r.ID }

// Owner is a user or a team.
type Owner struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role,omitempty"`
	Email   string `json:"email,omitempty"`
	Slack   string `json:"slack,omitempty"`
	Members []Ref  `json:"members,omitempty"`
}

// DomainCounts counts what a domain contains.
type DomainCounts struct {
	Systems  int `json:"systems"`
	Services int `json:"services"`
	Events   int `json:"events"`
	Commands int `json:"commands"`
	Queries  int `json:"queries"`
	Channels int `json:"channels"`
	Flows    int `json:"flows"`
	Journeys int `json:"journeys"`
	Findings int `json:"findings"`
}

// Domain is a business boundary; a subdomain is a Domain whose Parent is set.
type Domain struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Summary     string       `json:"summary,omitempty"`
	Description string       `json:"description,omitempty"`
	Parent      *Ref         `json:"parent,omitempty"`
	Subdomains  []Ref        `json:"subdomains"`
	Owners      []Ref        `json:"owners"`
	Counts      DomainCounts `json:"counts"`
}

// Actor is a person role or an agent that interacts with a system.
type Actor struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// SystemRelationship is one system another depends on (or is depended on by), aggregated.
type SystemRelationship struct {
	System          Ref      `json:"system"`
	Label           string   `json:"label"`
	Technologies    []string `json:"technologies"`
	Provenance      []string `json:"provenance"`
	RelationshipIDs []string `json:"relationshipIds"`
	// Messages are what the dependency carries: the events the dependent consumes from the
	// provider, and the commands and queries it sends the provider (LinkDependencyMessages).
	Messages []DependencyMessage `json:"messages"`
}

// DependencyMessage is one message a system dependency carries, with the technology it travels
// over (one of the dependency's technologies).
type DependencyMessage struct {
	Ref
	Technology string `json:"technology"`
}

// SystemCounts counts a system's messages and findings.
type SystemCounts struct {
	Sends    int `json:"sends"`
	Receives int `json:"receives"`
	Findings int `json:"findings"`
}

// System is one application, repository or bounded context (or an external system).
type System struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	Summary        string               `json:"summary,omitempty"`
	Description    string               `json:"description,omitempty"`
	Scope          string               `json:"scope"`
	Kind           string               `json:"kind,omitempty"`
	Domain         Ref                  `json:"domain"`
	Subdomain      *Ref                 `json:"subdomain,omitempty"`
	Classification string               `json:"classification,omitempty"`
	Tier           string               `json:"tier,omitempty"`
	Repository     string               `json:"repository,omitempty"`
	Standard       landscape.Standard   `json:"standard"`
	Owners         []Ref                `json:"owners"`
	Actors         []Actor              `json:"actors"`
	Services       []Ref                `json:"services"`
	Entities       []Ref                `json:"entities"`
	DependsOn      []SystemRelationship `json:"dependsOn"`
	DependedOnBy   []SystemRelationship `json:"dependedOnBy"`
	Counts         SystemCounts         `json:"counts"`
}

// Specification is a contract document of a service.
type Specification struct {
	Type    string `json:"type"`
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
}

// MessagePointer is a message a service sends or receives.
type MessagePointer struct {
	Message Ref  `json:"message"`
	Channel *Ref `json:"channel,omitempty"`
	// Via is the interface of the service the message passes (absent on a caller's outbound call).
	Via        string   `json:"via,omitempty"`
	Provenance []string `json:"provenance"`
}

// Service is a deployable or implementation component inside a system.
type Service struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Version        string           `json:"version"`
	Versions       []string         `json:"versions,omitempty"`
	Kind           string           `json:"kind"`
	System         Ref              `json:"system"`
	Domain         Ref              `json:"domain"`
	Summary        string           `json:"summary,omitempty"`
	Exposure       string           `json:"exposure,omitempty"`
	Specifications []Specification  `json:"specifications"`
	Owners         []Ref            `json:"owners"`
	Sends          []MessagePointer `json:"sends"`
	Receives       []MessagePointer `json:"receives"`
	Badges         []string         `json:"badges"`
	CatalogURL     string           `json:"catalogUrl,omitempty"`
	Interfaces     []Interface      `json:"interfaces"`
	Containers     []Container      `json:"containers"`
}

// HTTPOperation locates a REST message.
type HTTPOperation struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	OperationID string `json:"operationId"`
}

// MessageSpec is the specification document a message is defined in: the OpenAPI of a REST
// operation, the AsyncAPI of an event, the MCP primitives of a tool, the A2A agent card of a
// skill. After the build it names the document the snapshot lists for the message's system.
type MessageSpec struct {
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	Path       string `json:"path"`
	Repository string `json:"repository"`
}

// Message is an event, a command or a query.
type Message struct {
	ID               string         `json:"id"`
	Kind             string         `json:"kind"`
	CatalogID        string         `json:"catalogId,omitempty"`
	CatalogKind      string         `json:"catalogKind,omitempty"`
	Name             string         `json:"name"`
	Version          string         `json:"version"`
	Versions         []string       `json:"versions"`
	Summary          string         `json:"summary,omitempty"`
	Description      string         `json:"description,omitempty"`
	System           Ref            `json:"system"`
	Service          Ref            `json:"service"`
	Interface        string         `json:"interface,omitempty"`
	Domain           Ref            `json:"domain"`
	Entity           *Ref           `json:"entity,omitempty"`
	Channels         []Ref          `json:"channels"`
	Stream           string         `json:"stream,omitempty"`
	HTTP             *HTTPOperation `json:"http,omitempty"`
	Spec             *MessageSpec   `json:"spec,omitempty"`
	Schema           map[string]any `json:"schema,omitempty"`
	NoConsumerReason string         `json:"noConsumerReason,omitempty"`
	NoEventReason    string         `json:"noEventReason,omitempty"`
	Producers        []Ref          `json:"producers"`
	Consumers        []Ref          `json:"consumers"`
	Triggers         []Ref          `json:"triggers"`
	TriggeredBy      []Ref          `json:"triggeredBy"`
	Flows            []Ref          `json:"flows"`
	Owners           []Ref          `json:"owners"`
	CatalogURL       string         `json:"catalogUrl,omitempty"`
}

// Ref points at the message.
func (m *Message) Ref() Ref { return Ref{Type: m.Kind, ID: m.ID, Version: m.Version, Name: m.Name} }

// Channel is a Kafka topic and the messages it transports.
type Channel struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Address   string `json:"address"`
	Protocol  string `json:"protocol"`
	Stream    string `json:"stream"`
	Owner     *Ref   `json:"owner,omitempty"`
	Messages  []Ref  `json:"messages"`
	Producers []Ref  `json:"producers"`
	Consumers []Ref  `json:"consumers"`
}

// FlowActor is who performs a flow step.
type FlowActor struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// FlowNext is an edge to the next step of a flow.
type FlowNext struct {
	StepID string `json:"stepId"`
	Label  string `json:"label,omitempty"`
}

// Kinds of a flow step: what the step's actor does, as the flow builder knows it (never read from
// the title). A step the catalog authors has none.
const (
	StepPublish = "publish"
	StepHandle  = "handle"
	StepCall    = "call"
	StepRun     = "run"
	StepActor   = "actor"
)

// FlowStep is one step of a flow, titled in business language ("Exception Management publishes
// ExceptionOpened"). Kind is its verb (StepPublish, ...), UseCase names the use case(s) it runs
// and System the system that performs it (absent for a person's or an agent's step); the
// resource carries the message's own id.
type FlowStep struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Kind     string     `json:"kind,omitempty"`
	UseCase  string     `json:"useCase,omitempty"`
	Actor    *FlowActor `json:"actor,omitempty"`
	System   *Ref       `json:"system,omitempty"`
	Resource *Ref       `json:"resource,omitempty"`
	Next     []FlowNext `json:"next"`
}

// Flow is a business workflow.
type Flow struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Summary    string     `json:"summary,omitempty"`
	Source     string     `json:"source"`
	Process    string     `json:"process,omitempty"`
	Capability string     `json:"capability,omitempty"`
	Domains    []Ref      `json:"domains"`
	Systems    []Ref      `json:"systems"`
	Steps      []FlowStep `json:"steps"`
	Resources  []Ref      `json:"resources"`
	Owners     []Ref      `json:"owners"`
	// Journeys are the journeys a stage of which names the flow (ADR 0012).
	Journeys []Ref `json:"journeys"`
}

// Entity is an aggregate or entity named by the CloudEvents types about it.
type Entity struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	System   Ref    `json:"system"`
	Domain   Ref    `json:"domain"`
	Messages []Ref  `json:"messages"`
}

// Relationship is a directed edge between two resources.
type Relationship struct {
	ID         string               `json:"id"`
	Type       string               `json:"type"`
	From       Ref                  `json:"from"`
	To         Ref                  `json:"to"`
	Channel    *Ref                 `json:"channel,omitempty"`
	Technology string               `json:"technology,omitempty"`
	Via        string               `json:"via,omitempty"`
	Label      string               `json:"label,omitempty"`
	Provenance []string             `json:"provenance"`
	Business   *landscape.Business  `json:"business,omitempty"`
	Evidence   []landscape.Evidence `json:"evidence"`
}

// Finding is a drift or consistency fact about one resource.
type Finding struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	// Rule is the kebab-case rule id of an agent-surface governance finding (ADR 0011), such as
	// agent-surface-no-authority; empty for every other finding. Code is its UPPER_SNAKE form.
	Rule     string               `json:"rule,omitempty"`
	Severity string               `json:"severity"`
	Subject  Ref                  `json:"subject"`
	System   *Ref                 `json:"system,omitempty"`
	Message  string               `json:"message"`
	Evidence []landscape.Evidence `json:"evidence"`
}

// Model is the fleet as of one snapshot.
type Model struct {
	Domains    []Domain
	Systems    []System
	Services   []Service
	Containers []Container
	// AgentSurfaces are the MCP tools and A2A skills of the systems' bundles (ADR 0010).
	AgentSurfaces []AgentSurface
	Messages      []Message
	Channels      []Channel
	Flows         []Flow
	// Journeys are the end-to-end stories of config/journeys, their hand-offs proven from the
	// flows (ADR 0012).
	Journeys      []Journey
	Entities      []Entity
	Owners        []Owner
	Actors        []Actor
	Relationships []Relationship
	Findings      []Finding
	// Specifications are the specification documents of the systems and Documents their distinct
	// bytes (ADR 0008). The import writes both; a model loaded for reads leaves them empty (the
	// documents are read on demand through ports.SpecificationReader).
	Specifications []SpecificationRef      `json:"-"`
	Documents      []SpecificationDocument `json:"-"`
	// Decisions are the decision records of the repositories (ADR 0016), a resource type of their
	// own; their texts are among the Documents (read on demand, like the specifications).
	Decisions []Decision `json:"-"`
}
