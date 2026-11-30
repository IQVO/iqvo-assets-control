package usecases_test

import (
	"errors"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// ADR 0009: the import renders every chart and the reads answer the containers.

func TestTheImportRendersTheChartsAtTheirRelease(t *testing.T) {
	w := newWorld()
	id := w.imported()
	same(t, "releases", w.fetch.releases, map[string]string{"beta": "1.0.0"})
	v, err := w.svc.GetSnapshot(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, s := range v.Sources {
		kinds[s.Kind]++
	}
	same(t, "sources", []int{kinds[snapshot.SourceHelmChart], kinds[snapshot.SourcePlatformValues]}, []int{3, 1})
	same(t, "containers", v.Stats.Containers, 2)
	findings, _ := w.svc.ListFindings(ctx, "", usecases.FindingFilter{Code: fleet.ChartRenderFailed})
	same(t, "a failed chart is a finding", idsOf(findings.Items, func(f fleet.Finding) string { return f.Subject.ID }), []string{"beta"})
}

func TestAChartListingFailureLeavesTheImportWithoutContainers(t *testing.T) {
	w := newWorld()
	w.fetch.chartErr = errors.New("github: API rate limit exhausted")
	w.imported()
	l, err := w.svc.ListContainers(ctx, "", usecases.ContainerFilter{})
	same(t, "no containers", []any{err, len(l.Items)}, []any{nil, 0})
}

func TestContainerReads(t *testing.T) {
	w := newWorld()
	w.imported()
	cases := map[usecases.ContainerFilter][]string{
		{}:                           {"alpha", "alpha-db"},
		{Kind: "database"}:           {"alpha-db"},
		{System: "alpha"}:            {"alpha", "alpha-db"},
		{Service: "alpha-api"}:       {"alpha", "alpha-db"},
		{Service: "beta"}:            {},
		{Kind: "application"}:        {"alpha"},
		{Kind: "worker", System: ""}: {},
	}
	for f, want := range cases {
		got, err := w.svc.ListContainers(ctx, "", f)
		same(t, "containers", []any{err, idsOf(got.Items, func(c fleet.Container) string { return c.ID })}, []any{nil, want})
	}
	var ip *usecases.InvalidParameterError
	_, err := w.svc.ListContainers(ctx, "", usecases.ContainerFilter{Kind: "pod"})
	same(t, "kind", errors.As(err, &ip) && ip.Name == "kind", true)
	_, err = w.svc.ListContainers(ctx, "nope", usecases.ContainerFilter{})
	same(t, "unknown snapshot", err != nil, true)

	c, err := w.svc.GetContainer(ctx, "", "alpha")
	same(t, "alpha", []any{err, c.Kind, c.Serves}, []any{nil, "application", []string{"alpha", "alpha-api"}})
	var nf *usecases.NotFoundError
	_, err = w.svc.GetContainer(ctx, "", "nope")
	same(t, "container not found", errors.As(err, &nf) && nf.Resource == "container", true)
	_, err = w.svc.GetContainer(ctx, "nope", "alpha")
	same(t, "unknown snapshot", err != nil, true)
}

func TestTheContainersAndInterfacesOfAService(t *testing.T) {
	w := newWorld()
	w.imported()
	l, err := w.svc.ServiceContainers(ctx, "", "alpha-api", usecases.ContainerFilter{Kind: "database", Service: "ignored"})
	same(t, "alpha databases", []any{err, idsOf(l.Items, func(c fleet.Container) string { return c.ID })}, []any{nil, []string{"alpha-db"}})
	var nf *usecases.NotFoundError
	_, err = w.svc.ServiceContainers(ctx, "", "nope", usecases.ContainerFilter{})
	same(t, "service not found", errors.As(err, &nf) && nf.Resource == "service", true)
	_, err = w.svc.ServiceContainers(ctx, "", "alpha", usecases.ContainerFilter{Kind: "pod"})
	same(t, "invalid kind", err != nil, true)
	_, err = w.svc.ServiceContainers(ctx, "nope", "alpha", usecases.ContainerFilter{})
	same(t, "unknown snapshot", err != nil, true)

	il, err := w.svc.ServiceInterfaces(ctx, "", "alpha")
	same(t, "alpha interfaces", []any{err, il.Service.ID, idsOf(il.Items, func(i fleet.Interface) string { return i.ID + ":" + i.Kind })},
		[]any{nil, "alpha", []string{"alpha:events", "alpha-api:rest"}})
	same(t, "served by", il.Items[1].ServedBy, []string{"alpha"})
	_, err = w.svc.ServiceInterfaces(ctx, "", "nope")
	same(t, "service not found", errors.As(err, &nf), true)
	_, err = w.svc.ServiceInterfaces(ctx, "nope", "alpha")
	same(t, "unknown snapshot", err != nil, true)
	page, err := usecases.PageList(il.List, usecases.PageRequest{Limit: 1})
	same(t, "paged interfaces", []any{err, len(page.Items), page.NextCursor != ""}, []any{nil, 1, true})
}

func TestTheGraphAcceptsTheContainersDetail(t *testing.T) {
	w := newWorld()
	w.imported()
	g, err := w.svc.Graph(ctx, "", usecases.GraphParams{Lens: "services", Detail: "containers"})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range g.Nodes {
		if x.Ref.Type == fleet.TypeContainer {
			n++
		}
	}
	same(t, "container nodes", n, 2)
	var ip *usecases.InvalidParameterError
	_, err = w.svc.Graph(ctx, "", usecases.GraphParams{Detail: "pods"})
	same(t, "detail", errors.As(err, &ip) && ip.Name == "detail", true)
}
