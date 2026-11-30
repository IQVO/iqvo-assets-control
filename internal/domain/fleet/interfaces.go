package fleet

import "github.com/IQVO/iqvo-assets-control/internal/domain/landscape"

// ADR 0009: a bounded context is ONE service; what used to be its services (`<ctx>` events,
// `<ctx>-api` REST, `<ctx>-mcp`, `<ctx>-a2a`) are its interfaces, and what runs it (deployments,
// workers, frontends, agents, data stores) are its containers, in the C4 sense.

// ServiceContext is the kind of the one service of a bounded context.
const ServiceContext = "context"

// TypeContainer is the resource type of a container.
const TypeContainer = "container"

// RelRuns is the relationship of a service to each container that runs it.
const RelRuns = "runs"

// Interface kinds.
const (
	InterfaceREST   = "rest"
	InterfaceEvents = "events"
	InterfaceMCP    = "mcp"
	InterfaceA2A    = "a2a"
	InterfaceWeb    = "web"
	InterfaceWorker = "worker"
)

// interfaceKinds is the interface kind of each kind of the per-interface services of the model
// before ADR 0009.
var interfaceKinds = map[string]string{ServiceAPI: InterfaceREST, ServiceEvents: InterfaceEvents, ServiceMCP: InterfaceMCP,
	ServiceA2A: InterfaceA2A, ServiceWeb: InterfaceWeb, ServiceWorker: InterfaceWorker}

// Container kinds.
const (
	ContainerApplication = "application"
	ContainerWorker      = "worker"
	ContainerFrontend    = "frontend"
	ContainerAgent       = "agent"
	ContainerDatabase    = "database"
	ContainerCache       = "cache"
)

// Container runtimes: the Kubernetes workload kind, or managed for a data store the platform runs.
const (
	RuntimeDeployment  = "deployment"
	RuntimeStatefulSet = "statefulset"
	RuntimeDaemonSet   = "daemonset"
	RuntimeCronJob     = "cronjob"
	RuntimeJob         = "job"
	RuntimeManaged     = "managed"
)

// Interface is one way a service is reached: its REST API, its events, its MCP server, its A2A
// agent (or a web UI). Its id is the id the service had before ADR 0009, so old links resolve.
type Interface struct {
	ID             string          `json:"id"`
	Kind           string          `json:"kind"`
	Name           string          `json:"name"`
	Version        string          `json:"version,omitempty"`
	Exposure       string          `json:"exposure,omitempty"`
	Specifications []Specification `json:"specifications"`
	CatalogURL     string          `json:"catalogUrl,omitempty"`
	// ServedBy are the ids of the containers that serve the interface.
	ServedBy   []string `json:"servedBy"`
	Provenance []string `json:"provenance"`
}

// ContainerPort is a port a container listens on.
type ContainerPort struct {
	Name     string `json:"name,omitempty"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol,omitempty"`
}

// Container is a deployable or runnable unit of a service, or a data store it owns (C4).
type Container struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Kind       string          `json:"kind"`
	Runtime    string          `json:"runtime"`
	Image      string          `json:"image,omitempty"`
	Technology string          `json:"technology,omitempty"`
	Ports      []ContainerPort `json:"ports"`
	// Serves are the ids of the interfaces of its service the container serves.
	Serves     []string             `json:"serves"`
	System     Ref                  `json:"system"`
	Service    Ref                  `json:"service"`
	Domain     Ref                  `json:"domain"`
	Provenance []string             `json:"provenance"`
	Evidence   []landscape.Evidence `json:"evidence"`
}

// Ref points at the container.
func (c *Container) Ref() Ref { return Ref{Type: TypeContainer, ID: c.ID, Name: c.Name} }
