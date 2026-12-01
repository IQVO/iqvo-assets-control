package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Codes of the container findings (ADR 0009).
const (
	ContainerDrift    = "CONTAINER_DRIFT"
	InterfaceUnserved = "INTERFACE_UNSERVED"
	ChartRenderFailed = "CHART_RENDER_FAILED"
)

// servedKinds are the interface kinds a container is expected to serve.
var servedKinds = map[string]bool{InterfaceREST: true, InterfaceEvents: true, InterfaceMCP: true, InterfaceA2A: true}

// chartFailed is the finding about a chart that could not be read or did not render. The two are
// said apart: a read error (a missing file, an unreachable host) is not a template's.
func chartFailed(svc *Service, d *landscape.Deployment) Finding {
	verb := "does not render"
	if d.Unread {
		verb = "cannot be read"
	}
	return newFinding(ChartRenderFailed, SeverityWarning, svc.System, &svc.System,
		fmt.Sprintf("the chart %s of %s %s: %s", d.Path, d.Repository, verb, d.Error),
		[]landscape.Evidence{{Repository: d.Repository, Commit: d.Commit, Path: d.Path}})
}

// buildContainers adds the containers of every service, the relationships that run them, the
// interfaces they serve and the findings about them, to a model whose services are merged.
func (b *builder) buildContainers(m *Model) {
	services := indexByID(m.Services, func(s *Service) string { return s.ID })
	known := map[string]bool{}
	var findings []Finding
	all := map[string]*Container{}
	for i := range b.in.Deployments {
		d := &b.in.Deployments[i]
		svc, ok := services[d.Application]
		if !ok {
			continue
		}
		var derived map[string]*Container
		if d.Error != "" {
			findings = append(findings, chartFailed(svc, d))
		} else {
			known[svc.ID] = true
			derived = (&deriver{d: d, svc: svc}).derive()
		}
		var declared map[string]*Container
		if bun := b.bundleOf(svc.System.ID); bun != nil {
			declared = declaredContainers(bun)
		}
		if len(declared) > 0 {
			known[svc.ID] = true
		}
		if len(declared) > 0 && len(derived) > 0 {
			findings = append(findings, drift(svc.System, declared, derived)...)
		}
		for id, c := range mergeContainers(declared, derived) {
			if _, taken := all[id]; !taken {
				c.System, c.Service, c.Domain = svc.System, Ref{Type: TypeService, ID: svc.ID, Version: svc.Version, Name: svc.Name}, svc.Domain
				all[id] = c
			}
		}
	}
	b.declaredOnly(services, all, known)
	m.Containers = values(all)
	sortBy(m.Containers, func(x Container) string { return x.ID })
	findings = append(findings, attach(m, services, known)...)
	m.Findings = sortFindings(dedupe(append(m.Findings, findings...)))
}

// declaredOnly adds the declared containers of the bundles of systems whose chart was not read.
func (b *builder) declaredOnly(services map[string]*Service, all map[string]*Container, known map[string]bool) {
	rendered := map[string]bool{}
	for _, d := range b.in.Deployments {
		rendered[d.Application] = true
	}
	for _, id := range slices.Sorted(maps.Keys(services)) {
		svc := services[id]
		bun := b.bundleOf(svc.System.ID)
		if bun == nil || rendered[id] {
			continue
		}
		for cid, c := range declaredContainers(bun) {
			if _, taken := all[cid]; !taken {
				known[id] = true
				c.System, c.Service, c.Domain = svc.System, Ref{Type: TypeService, ID: svc.ID, Version: svc.Version, Name: svc.Name}, svc.Domain
				all[cid] = c
			}
		}
	}
}

// mergeContainers merges the declared and derived containers of one service by id: the declared
// values win, the ports and interfaces of both are kept.
func mergeContainers(declared, derived map[string]*Container) map[string]*Container {
	out := map[string]*Container{}
	for id, c := range derived {
		out[id] = c
	}
	for id, d := range declared {
		c, ok := out[id]
		if !ok {
			out[id] = d
			continue
		}
		c.Name, c.Kind, c.Runtime = cmp.Or(d.Name, c.Name), cmp.Or(d.Kind, c.Kind), cmp.Or(d.Runtime, c.Runtime)
		c.Image, c.Technology = cmp.Or(d.Image, c.Image), cmp.Or(d.Technology, c.Technology)
		c.Ports = append(c.Ports, d.Ports...)
		c.Serves = append(c.Serves, d.Serves...)
		c.Provenance = append(d.Provenance, c.Provenance...)
		c.Evidence = append(d.Evidence, c.Evidence...)
	}
	for _, c := range out {
		c.Ports = mergePorts(c.Ports)
		slices.Sort(c.Serves)
		c.Serves = slices.Compact(c.Serves)
	}
	return out
}

// mergePorts keeps one port per number (a named one first), ordered by number.
func mergePorts(ports []ContainerPort) []ContainerPort {
	by := map[int]ContainerPort{}
	for _, p := range ports {
		if q, ok := by[p.Port]; !ok || q.Name == "" {
			by[p.Port] = p
		}
	}
	out := make([]ContainerPort, 0, len(by))
	for _, n := range slices.Sorted(maps.Keys(by)) {
		out = append(out, by[n])
	}
	return out
}

// drift reports, once per system, the containers its bundle declares and its chart runs disagree on.
func drift(system Ref, declared, derived map[string]*Container) []Finding {
	var onlyDeclared, onlyDerived, differ []string
	for _, id := range slices.Sorted(maps.Keys(declared)) {
		c, ok := derived[id]
		if !ok {
			onlyDeclared = append(onlyDeclared, id)
			continue
		}
		if fields := differences(declared[id], c); len(fields) > 0 {
			differ = append(differ, id+" "+strings.Join(fields, ","))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(derived)) {
		if _, ok := declared[id]; !ok {
			onlyDerived = append(onlyDerived, id)
		}
	}
	if len(onlyDeclared)+len(onlyDerived)+len(differ) == 0 {
		return nil
	}
	return []Finding{newFinding(ContainerDrift, SeverityWarning, system, &system, fmt.Sprintf(
		"the declared and the derived containers of %s disagree: %d only declared%s, %d only derived%s, %d differ%s", system.ID,
		len(onlyDeclared), named(onlyDeclared), len(onlyDerived), named(onlyDerived), len(differ), named(differ)), nil)}
}

// differences names the fields a declared container states otherwise than the chart.
func differences(d, c *Container) []string {
	var out []string
	if d.Kind != "" && d.Kind != c.Kind {
		out = append(out, "kind")
	}
	if d.Runtime != "" && d.Runtime != c.Runtime {
		out = append(out, "runtime")
	}
	if d.Image != "" && d.Image != c.Image {
		out = append(out, "image")
	}
	if !slices.Equal(d.Serves, c.Serves) {
		out = append(out, "serves")
	}
	return out
}

func named(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return " (" + strings.Join(ids[:min(len(ids), examples)], ", ") + ")"
}

// attach lists the containers on their services and interfaces, adds the relationships that run
// them, and reports every interface of a service with known containers that none serves.
func attach(m *Model, services map[string]*Service, known map[string]bool) []Finding {
	for i := range m.Containers {
		c := &m.Containers[i]
		svc := services[c.Service.ID]
		svc.Containers = append(svc.Containers, *c)
		for j := range svc.Interfaces {
			if slices.Contains(c.Serves, svc.Interfaces[j].ID) {
				svc.Interfaces[j].ServedBy = append(svc.Interfaces[j].ServedBy, c.ID)
			}
		}
		key := RelRuns + "|" + c.Service.Key() + "|" + c.Ref().Key()
		m.Relationships = append(m.Relationships, Relationship{ID: stableID("rsh-", key), Type: RelRuns, From: c.Service,
			To: c.Ref(), Provenance: c.Provenance, Evidence: c.Evidence})
	}
	sortBy(m.Relationships, func(x Relationship) string { return x.ID })
	var out []Finding
	for _, id := range slices.Sorted(maps.Keys(known)) {
		svc := services[id]
		for _, i := range svc.Interfaces {
			if servedKinds[i.Kind] && len(i.ServedBy) == 0 {
				ref := Ref{Type: TypeService, ID: svc.ID, Version: svc.Version, Name: svc.Name}
				out = append(out, newFinding(InterfaceUnserved, SeverityWarning, ref, &svc.System,
					fmt.Sprintf("no container serves the %s interface %s", i.Kind, i.ID), nil))
			}
		}
	}
	return out
}
