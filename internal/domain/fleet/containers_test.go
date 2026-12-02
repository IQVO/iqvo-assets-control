package fleet

import (
	"slices"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The rendered charts of the fixture (ADR 0009): alpha (api with Kafka and a database, analytics
// projector, frontend, a sweep CronJob), beta (api plus one colocated agents Deployment, with
// declared containers in its bundle that drift), console (a static frontend), gamma (a chart that
// fails to render) and wes-work-planning (a Deployment that publishes nothing).

func labelled(component string) landscape.Doc {
	labels := landscape.Doc{"app.kubernetes.io/name": "x"}
	if component != "" {
		labels["app.kubernetes.io/component"] = component
	}
	return labels
}

func podSpec(component string, containers ...any) landscape.Doc {
	return landscape.Doc{"metadata": landscape.Doc{"labels": labelled(component)}, "spec": landscape.Doc{"containers": containers}}
}

func workloadDoc(kind, name, component string, containers ...any) landscape.Doc {
	spec := landscape.Doc{"template": podSpec(component, containers...)}
	if kind == "CronJob" {
		spec = landscape.Doc{"jobTemplate": landscape.Doc{"spec": landscape.Doc{"template": podSpec(component, containers...)}}}
	}
	return landscape.Doc{"apiVersion": "apps/v1", "kind": kind, "metadata": landscape.Doc{"name": name}, "spec": spec}
}

func port(name string, n int) landscape.Doc {
	return landscape.Doc{"name": name, "containerPort": n, "protocol": "TCP"}
}

func containerDoc(name, image string, ports []any, env ...any) landscape.Doc {
	c := landscape.Doc{"name": name, "image": image, "env": env}
	if ports != nil {
		c["ports"] = ports
	}
	return c
}

func envValue(name, value string) landscape.Doc { return landscape.Doc{"name": name, "value": value} }

func envSecret(name, secret string) landscape.Doc {
	return landscape.Doc{"name": name, "valueFrom": landscape.Doc{"secretKeyRef": landscape.Doc{"name": secret, "key": name}}}
}

func serviceDoc(name, component string, target any) landscape.Doc {
	return landscape.Doc{"kind": "Service", "metadata": landscape.Doc{"name": name}, "spec": landscape.Doc{
		"selector": labelled(component), "ports": []any{landscape.Doc{"port": 80, "targetPort": target}}}}
}

func routeDoc(name, gateway, path, backend string) landscape.Doc {
	return landscape.Doc{"kind": "HTTPRoute", "metadata": landscape.Doc{"name": name}, "spec": landscape.Doc{
		"parentRefs": []any{landscape.Doc{"name": gateway}},
		"rules": []any{landscape.Doc{"matches": []any{landscape.Doc{"path": landscape.Doc{"value": path}}},
			"backendRefs": []any{landscape.Doc{"name": backend}}}}}}
}

func manifests(objects ...landscape.Doc) []landscape.Manifest {
	out := make([]landscape.Manifest, 0, len(objects))
	for _, o := range objects {
		name, _ := o["metadata"].(landscape.Doc)["name"].(string)
		out = append(out, landscape.Manifest{Template: "templates/" + name + ".yaml", Object: o})
	}
	return out
}

func rendered(app string, objects ...landscape.Doc) landscape.Deployment {
	return landscape.Deployment{Application: app, Repository: "IQVO/" + app, Ref: "develop", Commit: app + "c0", Path: "charts/" + app,
		Values:    []landscape.Evidence{{Repository: "IQVO/warehouse-infra", Commit: "inf", Path: "helm-values/" + app + ".yaml"}},
		Manifests: manifests(objects...)}
}

func deployments() []landscape.Deployment {
	alpha := rendered("alpha",
		workloadDoc("Deployment", "alpha", "api", containerDoc("alpha", "warehouse/alpha:0.1.0", []any{port("http", 8080)},
			envValue("EVENT_PUBLISHER", "kafka"), envSecret("DATABASE_URL", "alpha-db"), envSecret("MIGRATIONS_DATABASE_URL", "alpha-db"))),
		workloadDoc("Deployment", "alpha-projector", "analytics-projector", containerDoc("projector", "warehouse/alpha:0.1.0",
			[]any{port("admin", 8091)}, envValue("KAFKA_BROKERS", "kafka:9092"), envSecret("ANALYTICS_DATABASE_URL", "alpha-analytics-db"))),
		workloadDoc("Deployment", "alpha-frontend", "frontend", containerDoc("frontend",
			"ghcr.io/iqvo/alpha-frontend:0.1.0@sha256:abc", []any{port("http", 8080)})),
		workloadDoc("CronJob", "alpha-sweep", "sweep", containerDoc("sweep", "localhost:5000/warehouse/alpha", nil)),
		serviceDoc("alpha", "api", "http"), routeDoc("alpha", "warehouse-gateway", "/api/alpha", "alpha"),
		serviceDoc("alpha-frontend", "frontend", "http"),
		landscape.Doc{"kind": "ConfigMap", "metadata": landscape.Doc{"name": "alpha"}, "data": landscape.Doc{"KAFKA_BROKERS": "kafka:9092"}})
	beta := rendered("beta",
		workloadDoc("Deployment", "beta", "api", landscape.Doc{"name": "beta", "image": "warehouse/beta:1.4.0",
			"ports": []any{port("http", 8080)}, "envFrom": []any{landscape.Doc{"configMapRef": landscape.Doc{"name": "beta"}},
				landscape.Doc{"secretRef": landscape.Doc{"name": "beta-db"}}}}),
		workloadDoc("Deployment", "beta-agents", "agents", containerDoc("mcp", "warehouse/beta:1.4.0", []any{port("mcp", 8090)}),
			containerDoc("a2a", "warehouse/beta:1.4.0", []any{port("a2a", 8093)})),
		serviceDoc("beta", "api", 8080), routeDoc("beta", "warehouse-gateway", "/api/beta", "beta"),
		serviceDoc("beta-mcp", "agents", "mcp"), routeDoc("beta-mcp", "agent-router", "/api/mcp/beta", "beta-mcp"),
		serviceDoc("beta-a2a", "agents", "a2a"), routeDoc("beta-a2a", "agent-router", "/api/a2a/beta", "beta-a2a"),
		landscape.Doc{"kind": "ConfigMap", "metadata": landscape.Doc{"name": "beta"}, "data": landscape.Doc{"EVENT_PUBLISHER": "kafka"}},
		landscape.Doc{"kind": "Secret", "metadata": landscape.Doc{"name": "beta-db"}, "stringData": landscape.Doc{"DATABASE_URL": "postgres://"}})
	console := rendered("console", workloadDoc("Deployment", "console", "", containerDoc("console", "warehouse/console-frontend:1",
		[]any{port("http", 8080)})), serviceDoc("console", "", "http"))
	gamma := rendered("gamma")
	gamma.Manifests, gamma.Error = nil, `template: gamma/templates/deployment.yaml:3: nil pointer evaluating interface {}.repository`
	wwp := rendered("wes-work-planning", workloadDoc("Deployment", "wes-work-planning", "api",
		containerDoc("api", "warehouse/wes-work-planning", nil, envValue("EVENT_PUBLISHER", "log"))))
	nobody := rendered("not-a-system", workloadDoc("Deployment", "x", "api", containerDoc("x", "x", nil)))
	return []landscape.Deployment{alpha, beta, console, gamma, wwp, nobody}
}

// betaDeclaredContainers is beta's bundle `containers:` (System Assets standard v0.5): it lacks the
// a2a interface on the agents and declares a worker the chart does not run.
func betaDeclaredContainers() []any {
	return []any{
		landscape.Doc{"id": "beta", "name": "beta", "kind": "application", "runtime": "deployment", "image": "warehouse/beta",
			"technology": "Go", "ports": []any{8080}, "serves": []any{"beta", "beta-api"}},
		landscape.Doc{"id": "beta-agents", "kind": "agent", "runtime": "deployment", "image": "warehouse/beta", "ports": []any{8090, 8093},
			"serves": []any{"beta-mcp"}},
		landscape.Doc{"id": "beta-db", "kind": "database", "runtime": "managed", "technology": "PostgreSQL"},
		landscape.Doc{"id": "beta-worker", "kind": "worker", "runtime": "deployment", "image": "warehouse/beta"},
		"not a container", landscape.Doc{"kind": "worker"},
	}
}

func containerSummary(c *Container) string {
	ports := []string{}
	for _, p := range c.Ports {
		ports = append(ports, p.Name+":"+itoa(p.Port))
	}
	return c.Kind + " " + c.Runtime + " " + c.Image + " " + c.Technology + " [" + strings.Join(ports, ",") + "] serves=" +
		strings.Join(c.Serves, ",") + " " + strings.Join(c.Provenance, "+")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

func TestContainersAreDerivedFromTheRenderedChart(t *testing.T) {
	m := fixture()
	got := map[string]string{}
	for i := range m.Containers {
		c := &m.Containers[i]
		got[c.ID] = containerSummary(c)
		if c.System.ID != c.Service.ID || c.Domain.ID == "" {
			t.Fatalf("%s: system %s service %s domain %s", c.ID, c.System.ID, c.Service.ID, c.Domain.ID)
		}
	}
	same(t, "containers", got, map[string]string{
		"alpha":              "application deployment warehouse/alpha  [http:8080] serves=alpha,alpha-api derived",
		"alpha-db":           "database managed  PostgreSQL [] serves= derived",
		"alpha-analytics-db": "database managed  PostgreSQL [] serves= derived",
		"alpha-frontend":     "frontend deployment ghcr.io/iqvo/alpha-frontend  [http:8080] serves= derived",
		"alpha-projector":    "worker deployment warehouse/alpha  [admin:8091] serves= derived",
		"alpha-sweep":        "worker cronjob localhost:5000/warehouse/alpha  [] serves= derived",
		"beta":               "application deployment warehouse/beta Go [http:8080] serves=beta,beta-api declared+derived",
		"beta-agents":        "agent deployment warehouse/beta  [mcp:8090,a2a:8093] serves=beta-a2a,beta-mcp declared+derived",
		"beta-db":            "database managed  PostgreSQL [] serves= declared+derived",
		"beta-worker":        "worker deployment warehouse/beta  [] serves= declared",
		"console":            "frontend deployment warehouse/console-frontend  [http:8080] serves=console derived",
		"wes-work-planning":  "application deployment warehouse/wes-work-planning  [] serves= derived",
	})
	ix := NewIndex(&m)
	beta, _ := ix.Service("beta")
	served := map[string][]string{}
	for _, i := range beta.Interfaces {
		served[i.ID] = i.ServedBy
	}
	same(t, "beta interfaces served by", served, map[string][]string{"beta": {"beta"}, "beta-api": {"beta"},
		"beta-mcp": {"beta-agents"}, "beta-a2a": {"beta-agents"}})
	ids := []string{}
	for _, c := range beta.Containers {
		ids = append(ids, c.ID)
	}
	same(t, "beta's containers", ids, []string{"beta", "beta-agents", "beta-db", "beta-worker"})
	c, ok := ix.Container("alpha-projector")
	if !ok || c.Evidence[0] != (landscape.Evidence{Repository: "IQVO/alpha", Commit: "alphac0", Path: "charts/alpha/templates/alpha-projector.yaml"}) ||
		c.Evidence[1].Path != "helm-values/alpha.yaml" {
		t.Fatalf("alpha-projector evidence %+v", c)
	}
}

func TestEveryContainerIsRunByItsService(t *testing.T) {
	m := fixture()
	runs := []string{}
	for _, r := range m.Relationships {
		if r.Type == RelRuns {
			runs = append(runs, r.From.Key()+">"+r.To.Key()+" "+strings.Join(r.Provenance, "+"))
		}
	}
	if len(runs) != len(m.Containers) || !slices.Contains(runs, "service:beta>container:beta-agents declared+derived") {
		t.Fatalf("runs = %v", runs)
	}
}

func TestContainerFindings(t *testing.T) {
	m := fixture()
	got := []string{}
	for _, f := range m.Findings {
		if f.Code == ContainerDrift || f.Code == InterfaceUnserved || f.Code == ChartRenderFailed {
			got = append(got, f.Code+" "+f.Subject.Key()+" "+f.Severity+": "+f.Message)
		}
	}
	slices.Sort(got)
	same(t, "container findings", got, []string{
		"CHART_RENDER_FAILED system:gamma warning: the chart charts/gamma of IQVO/gamma does not render: template: gamma/templates/deployment.yaml:3: nil pointer evaluating interface {}.repository",
		"CONTAINER_DRIFT system:beta warning: the declared and the derived containers of beta disagree: 1 only declared (beta-worker), 0 only derived, 1 differ (beta-agents serves)",
		"INTERFACE_UNSERVED service:wes-work-planning warning: no container serves the events interface wes-work-planning",
	})
}

// TestAChartThatCannotBeReadIsNotSaidNotToRender: the finding says whether the chart was not read
// (a file, a host) or did not render (a template).
func TestAChartThatCannotBeReadIsNotSaidNotToRender(t *testing.T) {
	in := fixtureInputs()
	unread := rendered("gamma")
	unread.Error, unread.Unread = "charts/gamma/templates/_helpers.tpl: github: not found", true
	in.Deployments = []landscape.Deployment{unread}
	l := landscape.Build(in)
	m := Build(&l, in)
	got := []string{}
	for _, f := range m.Findings {
		if f.Code == ChartRenderFailed {
			got = append(got, f.Message)
		}
	}
	same(t, "chart findings", got, []string{
		"the chart charts/gamma of IQVO/gamma cannot be read: charts/gamma/templates/_helpers.tpl: github: not found"})
}

func TestTheGraphExpandsAServiceIntoItsContainers(t *testing.T) {
	m := fixture()
	ix := NewIndex(&m)
	g, err := ix.Graph(GraphQuery{Lens: LensServices, Detail: DetailContainers, Focus: "service:alpha"})
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]string{}
	for _, n := range g.Nodes {
		if n.Ref.Type == TypeContainer {
			nodes[n.ID] = n.Parent
		}
	}
	same(t, "container nodes", len(nodes), 6)
	same(t, "parent", nodes["container:alpha-projector"], "service:alpha")
	edges := 0
	for _, e := range g.Edges {
		if e.Type == RelRuns {
			edges++
		}
		if strings.HasPrefix(e.From, "container:") {
			t.Fatalf("no edge starts at a container: %+v", e)
		}
	}
	same(t, "runs edges", edges, 6)
	plain, _ := ix.Graph(GraphQuery{Lens: LensServices})
	for _, n := range plain.Nodes {
		if n.Ref.Type == TypeContainer {
			t.Fatal("containers are shown at detail containers only")
		}
	}
	if r, ok := ix.Resolve(TypeContainer, "beta-agents"); !ok || r.Name != "beta-agents" {
		t.Fatalf("resolve container %+v", r)
	}
	if p, _ := ix.Parent(Ref{Type: TypeContainer, ID: "beta-agents"}); p.Key() != "service:beta" {
		t.Fatalf("parent %v", p)
	}
}
