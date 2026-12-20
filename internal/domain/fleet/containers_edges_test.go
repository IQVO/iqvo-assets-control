package fleet

import (
	"slices"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Container derivation at the edges the fixture charts do not reach.

func deriveOne(t *testing.T, objects ...landscape.Doc) map[string]*Container {
	t.Helper()
	d := rendered("app", objects...)
	svc := &Service{ID: "app", Interfaces: []Interface{{ID: "app-api", Kind: InterfaceREST}, {ID: "app-events", Kind: InterfaceEvents},
		{ID: "app-mcp", Kind: InterfaceMCP}, {ID: "app-a2a", Kind: InterfaceA2A}}}
	return (&deriver{d: &d, svc: svc}).derive()
}

// A DSN the env reads by value names the app's database: the analytics one by its name, else the
// app's own; one read from a secret is that secret's database; any other variable names none.
func TestADatabaseDSNNamesItsDatabase(t *testing.T) {
	cases := []struct {
		env    string
		src    envSource
		id     string
		isDSN  bool
		reason string
	}{
		{"DATABASE_URL", envSource{value: "postgres://"}, "app-db", true, "the app's own database"},
		{"ANALYTICS_DATABASE_URL", envSource{value: "postgres://"}, "app-analytics-db", true, "the analytics database"},
		{"ANALYTICS_DATABASE_URL", envSource{secret: "shared-db"}, "shared-db", true, "a secret names its database"},
		{"DATABASE_HOST", envSource{value: "db"}, "", false, "not a DSN"},
	}
	for _, c := range cases {
		if id, ok := dsnDatabase("app", c.env, c.src); id != c.id || ok != c.isDSN {
			t.Errorf("%s (%s) = %q %v, want %q %v", c.env, c.reason, id, ok, c.id, c.isDSN)
		}
	}
	got := deriveOne(t, workloadDoc("Deployment", "app", "api", containerDoc("app", "warehouse/app:1", nil,
		envValue("DATABASE_URL", "postgres://"), envValue("ANALYTICS_DATABASE_URL", "postgres://"))))
	ids := slices.Sorted(func(yield func(string) bool) {
		for id := range got {
			if !yield(id) {
				return
			}
		}
	})
	if strings.Join(ids, ",") != "app,app-analytics-db,app-db" || got["app-db"].Kind != ContainerDatabase || got["app-db"].Technology != "PostgreSQL" {
		t.Fatalf("containers = %v", ids)
	}
}

// An MCP or A2A port serves its interface even with no route in front of it; any other port does not.
func TestAnAgentPortServesItsInterfaceWithoutARoute(t *testing.T) {
	for _, c := range []struct{ port, serves string }{{"mcp", "app-mcp"}, {"a2a", "app-a2a"}, {"admin", ""}} {
		got := deriveOne(t, workloadDoc("Deployment", "app", "", containerDoc("app", "warehouse/app:1", []any{port(c.port, 8090)})))
		if strings.Join(got["app"].Serves, ",") != c.serves {
			t.Errorf("a %s port serves %v, want %q", c.port, got["app"].Serves, c.serves)
		}
	}
}

// A route rule with more backends than path matches routes only the matched ones.
func TestARouteBackendWithoutAPathIsNotRouted(t *testing.T) {
	route := landscape.Doc{"kind": "HTTPRoute", "metadata": landscape.Doc{"name": "r"}, "spec": landscape.Doc{
		"parentRefs": []any{landscape.Doc{"name": "agent-router"}},
		"rules": []any{landscape.Doc{"matches": []any{landscape.Doc{"path": landscape.Doc{"value": "/api/mcp/app"}}},
			"backendRefs": []any{landscape.Doc{"name": "other"}, landscape.Doc{"name": "app"}}}}}}
	got := deriveOne(t, workloadDoc("Deployment", "app", "api", containerDoc("app", "warehouse/app:1", []any{port("http", 8080)})),
		serviceDoc("app", "api", "http"), route)
	if c := got["app"]; strings.Join(c.Serves, ",") != "" || c.Kind != ContainerApplication {
		t.Fatalf("app = %s", containerSummary(c))
	}
}

func TestARepositoryDropsOnlyTheTagAndTheDigest(t *testing.T) {
	for in, want := range map[string]string{"nginx": "nginx", "nginx:1.27": "nginx", "registry:5000/app": "registry:5000/app",
		"registry:5000/app:2@sha256:abc": "registry:5000/app", "app@sha256:abc": "app"} {
		if got := repository(in); got != want {
			t.Errorf("repository(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAScalarRendersEveryYAMLNumberAsText(t *testing.T) {
	for _, c := range []struct {
		in   any
		want string
	}{{"x", "x"}, {8080, "8080"}, {int64(8090), "8090"}, {8093.0, "8093"}, {1.5, "1.5"}, {true, "true"}, {nil, ""}, {[]any{1}, ""}} {
		if got := scalar(c.in); got != c.want {
			t.Errorf("scalar(%#v) = %q, want %q", c.in, got, c.want)
		}
	}
	if intOf(8093.0) != 8093 {
		t.Fatal("a float port is a number")
	}
}

// differences names a field only when the declaration states it and the chart says otherwise.
func TestADeclaredContainerDiffersOnlyInWhatItStates(t *testing.T) {
	chart := &Container{Kind: ContainerApplication, Runtime: RuntimeManaged, Image: "warehouse/app", Serves: []string{"app-api"}}
	cases := []struct {
		declared Container
		want     string
	}{
		{Container{Serves: []string{"app-api"}}, ""},
		{Container{Kind: ContainerApplication, Runtime: RuntimeManaged, Image: "warehouse/app", Serves: []string{"app-api"}}, ""},
		{Container{Kind: ContainerWorker, Serves: []string{"app-api"}}, "kind"},
		{Container{Runtime: "deployment", Serves: []string{"app-api"}}, "runtime"},
		{Container{Image: "warehouse/other", Serves: []string{"app-api"}}, "image"},
		{Container{Kind: ContainerWorker, Runtime: "deployment", Image: "x"}, "kind,runtime,image,serves"},
	}
	for _, c := range cases {
		if got := strings.Join(differences(&c.declared, chart), ","); got != c.want {
			t.Errorf("differences(%+v) = %q, want %q", c.declared, got, c.want)
		}
	}
}

// Drift is reported for any disagreement, counted per kind; none when the two agree.
func TestContainerDriftCountsEachDisagreement(t *testing.T) {
	sys := Ref{Type: TypeSystem, ID: "app"}
	one := func(id string) map[string]*Container { return map[string]*Container{id: {ID: id, Serves: []string{}}} }
	if got := drift(sys, one("a"), one("a")); len(got) != 0 {
		t.Fatalf("agreeing = %+v", got)
	}
	got := drift(sys, one("a"), one("b"))
	if len(got) != 1 || got[0].Message != "the declared and the derived containers of app disagree: 1 only declared (a), 1 only derived (b), 0 differ" {
		t.Fatalf("swapped = %+v", got)
	}
}

// A service whose chart does not render has only its declared containers: no drift to report against
// a side that is not there (the chart finding says why).
func TestDeclaredContainersOfAFailedChartAreNoDrift(t *testing.T) {
	in := fixtureInputs()
	for i := range in.Deployments {
		if in.Deployments[i].Application == "beta" {
			in.Deployments[i].Manifests, in.Deployments[i].Error = nil, "template: beta: boom"
		}
	}
	l := landscape.Build(in)
	m := Build(&l, in)
	codes := []string{}
	for _, f := range m.Findings {
		if f.Subject.Key() == "system:beta" && (f.Code == ContainerDrift || f.Code == ChartRenderFailed) {
			codes = append(codes, f.Code)
		}
	}
	if strings.Join(codes, ",") != ChartRenderFailed {
		t.Fatalf("beta's container findings = %v", codes)
	}
	if !slices.ContainsFunc(m.Containers, func(c Container) bool { return c.ID == "beta-worker" }) {
		t.Fatal("the declared containers are still the model's")
	}
}

// Every route kind routes: an HTTPRoute, a GRPCRoute and an Ingress in front of a workload's Service give
// it the interface their path reaches; an object of any other kind is no route, Service or config.
func TestEveryRouteKindRoutesToItsWorkload(t *testing.T) {
	ingress := func(path string) landscape.Doc {
		return landscape.Doc{"kind": "Ingress", "metadata": landscape.Doc{"name": "in"}, "spec": landscape.Doc{"ingressClassName": "nginx",
			"rules": []any{landscape.Doc{"http": landscape.Doc{"paths": []any{landscape.Doc{"path": path,
				"backend": landscape.Doc{"service": landscape.Doc{"name": "app"}}}}}}}}}
	}
	grpc := routeDoc("g", "agent-router", "/api/a2a/app", "app")
	grpc["kind"] = "GRPCRoute"
	workload := workloadDoc("Deployment", "app", "", containerDoc("app", "warehouse/app:1", []any{port("http", 8080)}))
	other := landscape.Doc{"kind": "PodDisruptionBudget", "metadata": landscape.Doc{"name": "app"}, "spec": landscape.Doc{"selector": labelled("")},
		"data": landscape.Doc{"EVENT_PUBLISHER": "kafka"}}
	for _, c := range []struct {
		name   string
		route  landscape.Doc
		serves string
	}{
		{"an Ingress", ingress("/api/mcp/app"), "app-mcp"},
		{"a GRPCRoute", grpc, "app-a2a"},
		{"an HTTPRoute", routeDoc("h", "warehouse-gateway", "/api/app", "app"), "app-api"},
		{"no route", other, ""},
	} {
		got := deriveOne(t, workload, serviceDoc("app", "", "http"), c.route)
		if s := strings.Join(got["app"].Serves, ","); s != c.serves {
			t.Errorf("%s: app serves %q, want %q", c.name, s, c.serves)
		}
	}
}

// Env read from a ConfigMap or a Secret (envFrom) is the workload's: a Kafka publisher from the ConfigMap
// publishes events, a DSN key of the Secret names the Secret's database.
func TestEnvFromAConfigMapAndASecretIsTheWorkloads(t *testing.T) {
	w := workloadDoc("Deployment", "app", "api", landscape.Doc{"name": "app", "image": "warehouse/app:1",
		"envFrom": []any{landscape.Doc{"configMapRef": landscape.Doc{"name": "app"}}, landscape.Doc{"secretRef": landscape.Doc{"name": "app-store"}}}})
	cm := landscape.Doc{"kind": "ConfigMap", "metadata": landscape.Doc{"name": "app"}, "data": landscape.Doc{"EVENT_PUBLISHER": "kafka"}}
	secret := landscape.Doc{"kind": "Secret", "metadata": landscape.Doc{"name": "app-store"}, "data": landscape.Doc{"DATABASE_URL": "cG9zdGdyZXM="}}
	got := deriveOne(t, w, cm, secret)
	if s := strings.Join(got["app"].Serves, ","); s != "app-events" {
		t.Fatalf("app serves %q", s)
	}
	if db := got["app-store"]; db == nil || db.Kind != ContainerDatabase {
		t.Fatalf("containers = %v", got)
	}
}
