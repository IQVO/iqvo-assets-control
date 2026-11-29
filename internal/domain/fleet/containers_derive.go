package fleet

import (
	"cmp"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The containers of a service (ADR 0009): derived from its rendered chart (every workload is a
// container, every database DSN its env reads names a managed database), declared by its bundle's
// application.yaml `containers:`, merged by id.

// dsnDatabases are the database containers a DSN variable names, by whether it is the analytics one.
func dsnDatabase(app, env string, src envSource) (id string, ok bool) {
	if !strings.HasSuffix(env, "DATABASE_URL") {
		return "", false
	}
	if src.secret != "" {
		return src.secret, true
	}
	if strings.Contains(env, "ANALYTICS") {
		return app + "-analytics-db", true
	}
	return app + "-db", true
}

// deriver derives the containers of one rendered chart.
type deriver struct {
	d   *landscape.Deployment
	o   objects
	svc *Service
}

// derive answers the containers of a deployment, by id.
func (dv *deriver) derive() map[string]*Container {
	dv.o = readObjects(dv.d.Manifests)
	dv.o.resolveEnv()
	out := map[string]*Container{}
	for i := range dv.o.workloads {
		w := &dv.o.workloads[i]
		c := dv.container(w)
		out[c.ID] = c
		for _, pc := range w.containers {
			for name, src := range pc.env {
				if id, ok := dsnDatabase(dv.d.Application, name, src); ok && out[id] == nil {
					out[id] = dv.newContainer(id, ContainerDatabase, RuntimeManaged, w.template)
					out[id].Technology = "PostgreSQL"
				}
			}
		}
	}
	return out
}

func (dv *deriver) newContainer(id, kind, runtime, template string) *Container {
	ev := []landscape.Evidence{{Repository: dv.d.Repository, Commit: dv.d.Commit, Path: dv.d.Path + "/" + template}}
	return &Container{ID: id, Name: id, Kind: kind, Runtime: runtime, Ports: []ContainerPort{}, Serves: []string{},
		Provenance: []string{ProvenanceDerived}, Evidence: append(ev, dv.d.Values...)}
}

// container is the container of one workload: what it serves (the interfaces of the routes in
// front of the Services that select it, the agent ports, the events when it publishes), and its kind.
func (dv *deriver) container(w *workload) *Container {
	c := dv.newContainer(w.name, "", workloadKinds[w.kind], w.template)
	kinds, selected := dv.routed(w)
	for i, pc := range w.containers {
		if i == 0 {
			c.Image = repository(pc.image)
		}
		c.Ports = append(c.Ports, pc.ports...)
		for _, p := range pc.ports {
			if p.Name == InterfaceMCP || p.Name == InterfaceA2A {
				kinds[p.Name] = true
			}
		}
		if publishes(pc.env) {
			kinds[InterfaceEvents] = true
		}
	}
	c.Kind = workloadKind(w, kinds, selected, c.Image)
	if c.Kind == ContainerFrontend {
		kinds[InterfaceWeb] = true
	}
	c.Serves = dv.interfaces(kinds)
	return c
}

// routed answers the interface kinds of the routes in front of the Services that select a
// workload, and whether any Service selects it.
func (dv *deriver) routed(w *workload) (kinds map[string]bool, selected bool) {
	kinds = map[string]bool{}
	for _, s := range dv.o.services {
		if !s.selects(w) {
			continue
		}
		selected = true
		for _, r := range dv.o.routes {
			for i, b := range r.backends {
				if b == s.name && i < len(r.paths) {
					kinds[routeKind(r.paths[i])] = true
				}
			}
		}
	}
	return kinds, selected
}

// publishes tells a container that publishes events: its EVENT_PUBLISHER is kafka, or it reaches
// Kafka without reading the analytics database (an analytics projector consumes, never publishes).
func publishes(env map[string]envSource) bool {
	if p, ok := env["EVENT_PUBLISHER"]; ok {
		return p.value == "kafka"
	}
	_, kafka := env["KAFKA_BROKERS"]
	_, analytics := env["ANALYTICS_DATABASE_URL"]
	return kafka && !analytics
}

// workloadKind classifies a workload: a scheduled job is a worker, an agent serves only MCP or
// A2A, a frontend serves static web content, an application answers requests; the rest are workers.
func workloadKind(w *workload, kinds map[string]bool, selected bool, image string) string {
	component := w.labels["app.kubernetes.io/component"]
	if w.kind == "CronJob" || w.kind == "Job" {
		return ContainerWorker
	}
	if (kinds[InterfaceMCP] || kinds[InterfaceA2A]) && !kinds[InterfaceREST] || component == "agents" {
		return ContainerAgent
	}
	if component == "frontend" || component == "web" || strings.HasSuffix(image, "-frontend") || strings.HasSuffix(image, "-web") {
		return ContainerFrontend
	}
	if kinds[InterfaceREST] || selected || component == "api" {
		return ContainerApplication
	}
	return ContainerWorker
}

// interfaces are the ids of the service's interfaces of the kinds, sorted.
func (dv *deriver) interfaces(kinds map[string]bool) []string {
	out := []string{}
	for _, i := range dv.svc.Interfaces {
		if kinds[i.Kind] {
			out = append(out, i.ID)
		}
	}
	slices.Sort(out)
	return out
}

// declaredContainers reads a bundle's application.yaml `containers:`; ports are numbers (or
// {port, name, protocol} objects) and provenance is implied.
func declaredContainers(b *landscape.Bundle) map[string]*Container {
	out := map[string]*Container{}
	for _, e := range list(b.Files[landscape.BundleApplicationFile]["containers"]) {
		d := obj(e)
		id := str(d["id"])
		if id == "" {
			continue
		}
		c := &Container{ID: id, Name: cmp.Or(str(d["name"]), id), Kind: str(d["kind"]), Runtime: str(d["runtime"]),
			Image: str(d["image"]), Technology: str(d["technology"]), Ports: []ContainerPort{}, Serves: strs(d["serves"]),
			Provenance: []string{ProvenanceDeclared}, Evidence: []landscape.Evidence{{Repository: b.Repository, Commit: b.Commit,
				Path: b.Path + "/" + landscape.BundleApplicationFile}}}
		for _, p := range list(d["ports"]) {
			if po := obj(p); po != nil {
				c.Ports = append(c.Ports, ContainerPort{Name: str(po["name"]), Port: intOf(po["port"]), Protocol: str(po["protocol"])})
			} else {
				c.Ports = append(c.Ports, ContainerPort{Port: intOf(p)})
			}
		}
		if c.Serves == nil {
			c.Serves = []string{}
		}
		slices.Sort(c.Serves)
		out[id] = c
	}
	return out
}
