package fleet

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The Kubernetes objects of a rendered chart that tell what runs (ADR 0009), read from their
// decoded documents: workloads, the Services that select them, the routes in front of those
// Services, and the ConfigMaps and Secrets their env comes from.

// workloadKinds is the runtime of each workload kind.
var workloadKinds = map[string]string{"Deployment": RuntimeDeployment, "StatefulSet": RuntimeStatefulSet,
	"DaemonSet": RuntimeDaemonSet, "CronJob": RuntimeCronJob, "Job": RuntimeJob}

// envSource is where one env variable of a container comes from.
type envSource struct {
	value  string
	secret string
}

type podContainer struct {
	image string
	ports []ContainerPort
	env   map[string]envSource
}

type workload struct {
	kind, name, template string
	labels               map[string]string
	containers           []podContainer
}

type k8sService struct {
	name     string
	selector map[string]string
}

type route struct {
	gateways, paths, backends []string
}

// objects are the objects of one rendered chart that matter, by kind.
type objects struct {
	workloads  []workload
	services   []k8sService
	routes     []route
	configMaps map[string]map[string]string
	secrets    map[string][]string
}

func strMap(v any) map[string]string {
	out := map[string]string{}
	for k, x := range obj(v) {
		out[k] = scalar(x)
	}
	return out
}

// scalar renders a YAML scalar as text ("" for anything else).
func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

func intOf(v any) int {
	n, _ := strconv.Atoi(scalar(v))
	return n
}

// readObjects sorts the manifests of a deployment by kind.
func readObjects(ms []landscape.Manifest) objects {
	o := objects{configMaps: map[string]map[string]string{}, secrets: map[string][]string{}}
	for _, m := range ms {
		d := m.Object
		name := str(obj(d["metadata"])["name"])
		spec := obj(d["spec"])
		kind := str(d["kind"])
		// one if per kind, not a tagless switch: coverage does not instrument case expressions (HARNESS.md)
		if workloadKinds[kind] != "" {
			o.workloads = append(o.workloads, readWorkload(kind, name, m.Template, spec))
			continue
		}
		if kind == "Service" {
			o.services = append(o.services, k8sService{name: name, selector: strMap(spec["selector"])})
			continue
		}
		if kind == "HTTPRoute" || kind == "GRPCRoute" {
			o.routes = append(o.routes, readRoute(spec))
			continue
		}
		if kind == "Ingress" {
			o.routes = append(o.routes, readIngress(spec))
			continue
		}
		if kind == "ConfigMap" {
			o.configMaps[name] = strMap(d["data"])
			continue
		}
		if kind == "Secret" {
			keys := slices.Collect(maps.Keys(obj(d["data"])))
			o.secrets[name] = append(keys, slices.Collect(maps.Keys(obj(d["stringData"])))...)
		}
	}
	return o
}

func readWorkload(kind, name, template string, spec landscape.Doc) workload {
	pod := obj(spec["template"])
	if kind == "CronJob" {
		pod = obj(obj(obj(spec["jobTemplate"])["spec"])["template"])
	}
	w := workload{kind: kind, name: name, template: template, labels: strMap(obj(pod["metadata"])["labels"])}
	for _, c := range list(obj(pod["spec"])["containers"]) {
		w.containers = append(w.containers, readContainer(obj(c)))
	}
	return w
}

func readContainer(c landscape.Doc) podContainer {
	pc := podContainer{image: str(c["image"]), env: map[string]envSource{}}
	for _, p := range list(c["ports"]) {
		po := obj(p)
		pc.ports = append(pc.ports, ContainerPort{Name: str(po["name"]), Port: intOf(po["containerPort"]), Protocol: str(po["protocol"])})
	}
	for _, e := range list(c["env"]) {
		eo := obj(e)
		pc.env[str(eo["name"])] = envSource{value: scalar(eo["value"]),
			secret: str(obj(obj(eo["valueFrom"])["secretKeyRef"])["name"])}
	}
	for _, e := range list(c["envFrom"]) {
		eo := obj(e)
		if cm := str(obj(eo["configMapRef"])["name"]); cm != "" {
			pc.env["\x00configMap:"+cm] = envSource{}
		}
		if s := str(obj(eo["secretRef"])["name"]); s != "" {
			pc.env["\x00secret:"+s] = envSource{secret: s}
		}
	}
	return pc
}

// resolveEnv replaces the envFrom references of every container by the variables of the
// ConfigMaps and Secrets the chart renders.
func (o *objects) resolveEnv() {
	for i := range o.workloads {
		for j := range o.workloads[i].containers {
			o.resolve(o.workloads[i].containers[j].env)
		}
	}
}

func (o *objects) resolve(env map[string]envSource) {
	for k, src := range env {
		if cm, ok := strings.CutPrefix(k, "\x00configMap:"); ok {
			for name, v := range o.configMaps[cm] {
				env[name] = envSource{value: v}
			}
		}
		if s, ok := strings.CutPrefix(k, "\x00secret:"); ok {
			for _, name := range o.secrets[s] {
				env[name] = envSource{secret: src.secret}
			}
		}
	}
}

func readRoute(spec landscape.Doc) route {
	var r route
	for _, p := range list(spec["parentRefs"]) {
		r.gateways = append(r.gateways, str(obj(p)["name"]))
	}
	for _, rule := range list(spec["rules"]) {
		for _, m := range list(obj(rule)["matches"]) {
			r.paths = append(r.paths, str(obj(obj(m)["path"])["value"]))
		}
		for _, b := range list(obj(rule)["backendRefs"]) {
			r.backends = append(r.backends, str(obj(b)["name"]))
		}
	}
	return r
}

func readIngress(spec landscape.Doc) route {
	r := route{gateways: []string{str(spec["ingressClassName"])}}
	for _, rule := range list(spec["rules"]) {
		for _, p := range list(obj(obj(rule)["http"])["paths"]) {
			r.paths = append(r.paths, str(obj(p)["path"]))
			r.backends = append(r.backends, str(obj(obj(obj(p)["backend"])["service"])["name"]))
		}
	}
	return r
}

// selects tells a Service whose selector matches the workload's pod labels.
func (s k8sService) selects(w *workload) bool {
	if len(s.selector) == 0 {
		return false
	}
	for k, v := range s.selector {
		if w.labels[k] != v {
			return false
		}
	}
	return true
}

// routeKind is the interface kind a route reaches: the Agent Router's MCP and A2A prefixes,
// REST otherwise.
func routeKind(path string) string {
	switch {
	case strings.Contains(path, "/mcp/") || strings.HasSuffix(path, "/mcp"):
		return InterfaceMCP
	case strings.Contains(path, "/a2a/") || strings.HasSuffix(path, "/a2a"):
		return InterfaceA2A
	}
	return InterfaceREST
}

// repository is an image reference without its tag or digest.
func repository(image string) string {
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndexByte(image, ':'); i > strings.LastIndexByte(image, '/') {
		image = image[:i]
	}
	return image
}
