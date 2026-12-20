package mcp

import (
	"context"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// Reads is the read side the adapter is built over (*usecases.Reader implements it: the SAME use
// cases as REST). It holds nothing that can write: no import, no push, no prune. The one write of
// this surface is its own seam, Refresher (refresh.go, ADR 0007).
type Reads interface {
	// the specification reads (specifications.go, ADR 0008)
	ListSpecifications(ctx context.Context, snapshot, systemID string) (usecases.List[fleet.SpecificationRef], error)
	GetSpecification(ctx context.Context, snapshot, systemID string, q usecases.SpecificationQuery) (usecases.SpecificationDocument, error)
	ListDomains(ctx context.Context, snapshot string) (usecases.List[fleet.Domain], error)
	GetDomain(ctx context.Context, snapshot, id string) (fleet.Domain, error)
	ListSystems(ctx context.Context, snapshot string, f usecases.SystemFilter) (usecases.List[fleet.System], error)
	GetSystem(ctx context.Context, snapshot, id string) (fleet.System, error)
	GetService(ctx context.Context, snapshot, id string) (fleet.Service, error)
	GetMessage(ctx context.Context, snapshot, id, version string) (fleet.Message, error)
	ListChannels(ctx context.Context, snapshot string) (usecases.List[fleet.Channel], error)
	GetFlow(ctx context.Context, snapshot, id string) (fleet.Flow, error)
	Resources(ctx context.Context, snapshot, typ, id string) (usecases.ResourcesView, error)
	Impact(ctx context.Context, snapshot, target string, depth int) (usecases.ImpactView, error)
	ListFindings(ctx context.Context, snapshot string, f usecases.FindingFilter) (usecases.List[fleet.Finding], error)
	Search(ctx context.Context, snapshot, q string) (usecases.List[fleet.SearchHit], error)
	// read parity with REST (ADR 0007)
	ListServices(ctx context.Context, snapshot string, f usecases.ServiceFilter) (usecases.List[fleet.Service], error)
	ListMessages(ctx context.Context, snapshot string, f usecases.MessageFilter) (usecases.List[fleet.Message], error)
	ListFlows(ctx context.Context, snapshot string) (usecases.List[fleet.Flow], error)
	ListEntities(ctx context.Context, snapshot string) (usecases.List[fleet.Entity], error)
	ListOwners(ctx context.Context, snapshot string) (usecases.List[fleet.Owner], error)
	GetChannel(ctx context.Context, snapshot, id string) (fleet.Channel, error)
	GetEntity(ctx context.Context, snapshot, id string) (fleet.Entity, error)
	GetOwner(ctx context.Context, snapshot, id string) (fleet.Owner, error)
	ListSnapshots(ctx context.Context) ([]usecases.SnapshotView, error)
	GetSnapshot(ctx context.Context, id string) (usecases.SnapshotView, error)
	Diff(ctx context.Context, id, against string) (usecases.DiffView, error)
	ContextMap(ctx context.Context, snapshot, system string) (usecases.ContextMapView, error)
	Graph(ctx context.Context, snapshot string, p usecases.GraphParams) (usecases.GraphView, error)
	Relationships(ctx context.Context, snapshot, collection, id string) (usecases.ResourcesView, error)
	SystemServices(ctx context.Context, snapshot, id string, f usecases.ServiceFilter) (usecases.List[fleet.Service], error)
	SystemFindings(ctx context.Context, snapshot, id string, f usecases.FindingFilter) (usecases.List[fleet.Finding], error)
	DomainSystems(ctx context.Context, snapshot, id string, f usecases.SystemFilter) (usecases.List[fleet.System], error)
	OwnerSystems(ctx context.Context, snapshot, id string) (usecases.List[fleet.System], error)
	ChannelMessages(ctx context.Context, snapshot, id, kind string) (usecases.List[fleet.Message], error)
	MessageVersions(ctx context.Context, snapshot, id string) (usecases.MessageVersions, error)
	MessageProducers(ctx context.Context, snapshot, id string) (usecases.MessageParties, error)
	MessageConsumers(ctx context.Context, snapshot, id string) (usecases.MessageParties, error)
	// the containers (containers.go, ADR 0009)
	ListContainers(ctx context.Context, snapshot string, f usecases.ContainerFilter) (usecases.List[fleet.Container], error)
	GetContainer(ctx context.Context, snapshot, id string) (fleet.Container, error)
	ServiceContainers(ctx context.Context, snapshot, id string, f usecases.ContainerFilter) (usecases.List[fleet.Container], error)
	ServiceInterfaces(ctx context.Context, snapshot, id string) (usecases.InterfaceList, error)
	// the agent registry (agent_surfaces.go, ADR 0010)
	ListAgentSurfaces(ctx context.Context, snapshot string, f usecases.SurfaceFilter) (usecases.List[fleet.AgentSurface], error)
	FindCapability(ctx context.Context, snapshot string, q usecases.CapabilityQuery) (usecases.CapabilityMatches, error)
	// the decision records (decisions.go, ADR 0016)
	ListDecisions(ctx context.Context, snapshot string, f usecases.DecisionFilter) (usecases.List[fleet.Decision], error)
	GetDecisionText(ctx context.Context, snapshot, id string) (usecases.DecisionText, error)
	// the journeys (journeys.go, ADR 0012)
	ListJourneys(ctx context.Context, snapshot string) (usecases.List[fleet.Journey], error)
	GetJourney(ctx context.Context, snapshot, id string) (fleet.Journey, error)
	// the architecture explorer (explore.go, ADR 0015)
	Briefing(ctx context.Context, snapshot, typ, id string) (usecases.BriefingView, error)
	Paths(ctx context.Context, snapshot, from, to string, maxHops int) (usecases.PathsView, error)
	IntegrationOptions(ctx context.Context, snapshot, provider, consumer string) (usecases.IntegrationView, error)
}

type snapshotInput struct {
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type listSystemsInput struct {
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
	Domain   string `json:"domain,omitempty" jsonschema:"optional: only the systems of this domain or subdomain id, e.g. wms"`
	Scope    string `json:"scope,omitempty" jsonschema:"optional: internal (a fleet repository) or external (e.g. a carrier API)"`
	Q        string `json:"q,omitempty" jsonschema:"optional: only the systems whose id, name or summary contains this text"`
}

type systemInput struct {
	ID       string `json:"id" jsonschema:"the system id (the repository name), e.g. inventory-storage"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type serviceInput struct {
	ID       string `json:"id" jsonschema:"the service id, the system id e.g. inventory-storage; an interface id such as inventory-storage-api reads the service it belongs to"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type messageInput struct {
	ID       string `json:"id" jsonschema:"the message id: a CloudEvents type for an event (or its EventCatalog id), <service>-<operationId> for a query or command"`
	Version  string `json:"version,omitempty" jsonschema:"optional: a version the message must carry, e.g. 1.0.0"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type messageRefInput struct {
	MessageID string `json:"message_id" jsonschema:"the message id: a CloudEvents type for an event (or its EventCatalog id), <service>-<operationId> for a query or command"`
	Snapshot  string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type flowInput struct {
	ID       string `json:"id" jsonschema:"the flow id: a business process name of the bundles (e.g. receiving) or a catalog flow id"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type resourcesInput struct {
	Type     string `json:"type" jsonschema:"the resource type: domain, subdomain, system, service, event, command, query, message (any kind), channel, flow, entity, user, team or actor"`
	ID       string `json:"id" jsonschema:"the resource id, e.g. inventory-storage for a system"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type impactInput struct {
	Target   string `json:"target" jsonschema:"<type>:<id> of a system, service, event, command, query, message or channel, e.g. system:inventory-storage"`
	Depth    int    `json:"depth,omitempty" jsonschema:"optional: how many dependency hops to follow, 1 to 6 (default 3)"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type findingsInput struct {
	Severity string `json:"severity,omitempty" jsonschema:"optional: error, warning or info"`
	Code     string `json:"code,omitempty" jsonschema:"optional: a finding code, e.g. ORPHAN_EVENT or CATALOG_DRIFT"`
	Rule     string `json:"rule,omitempty" jsonschema:"optional: a rule id or a prefix of one: agent-, a2a- or context- for the agent-surface governance findings (e.g. agent-surface-no-authority)"`
	System   string `json:"system,omitempty" jsonschema:"optional: only the findings about this system id"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type searchInput struct {
	Q        string `json:"q" jsonschema:"the text to find in resource ids and names (case-insensitive), e.g. stock"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

// producersPayload answers find_producers.
type producersPayload struct {
	Message   fleet.Ref   `json:"message"`
	Producers []fleet.Ref `json:"producers"`
}

// consumersPayload answers find_consumers.
type consumersPayload struct {
	Message   fleet.Ref   `json:"message"`
	Consumers []fleet.Ref `json:"consumers"`
}
