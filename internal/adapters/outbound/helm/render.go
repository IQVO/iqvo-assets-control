// Package helm renders an application's Helm chart in-process, the way `helm template` does: no
// cluster client, no helm binary (ADR 0009).
//
// The chart is loaded with the Helm SDK's own loader (helm.sh/helm/v3/pkg/chart/loader). It is
// rendered by a lean copy of the Helm template engine's semantics: Go text/template with
// missingkey=zero, the sprig function map without env and expandenv, Helm's
// include/tpl/required/fail/lookup and the to/from YAML and JSON helpers, `.Files`, `.Capabilities`
// and `.Template`, every file parsed into one template set (parents first) and partials never
// emitted. The SDK's engine and chartutil packages are deliberately not linked. They import
// k8s.io/client-go and every k8s.io/api group (for `lookup` and the default capabilities), which
// would more than double the api binary (21.8 MB -> 48.9 MB stripped). The equivalence test
// renders the same charts with the SDK engine and asserts byte-equal output.
package helm

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"text/template"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/chart/loader"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// DefaultNamespace is the namespace the fleet's applications are deployed to.
const DefaultNamespace = "warehouse-systems"

// Renderer renders charts. It implements ports.ChartRenderer.
type Renderer struct {
	// Namespace is the release namespace (DefaultNamespace when empty).
	Namespace string
}

// Render loads the chart from its files, merges its value files (lowest precedence first, maps
// deep-merged and anything else replaced, as `helm template -f a -f b` does), renders every
// template and decodes each YAML document of the output into one manifest.
func (r Renderer) Render(c landscape.Chart) (manifests []landscape.Manifest, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			manifests, err = nil, fmt.Errorf("render %s: panic: %v", c.Path, rec)
		}
	}()
	ch, err := load(c)
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	for _, v := range c.Values {
		vals := map[string]any{}
		if err := sigsyaml.Unmarshal(v.Body, &vals); err != nil {
			return nil, fmt.Errorf("read %s: %w", v.Path, err)
		}
		values = mergeMaps(values, vals)
	}
	ns := r.Namespace
	if ns == "" {
		ns = DefaultNamespace
	}
	merged := coalesce(ch.Values, values)
	if err := validate(ch.Schema, merged); err != nil {
		return nil, fmt.Errorf("values of %s: %w", c.Path, err)
	}
	out, err := render(ch, renderValues(ch, c.Application, ns, merged))
	if err != nil {
		return nil, err
	}
	return decode(out)
}

// load reads the chart with the Helm SDK loader; a chart with subcharts is refused (no fleet chart
// has one, and their value scoping is outside the lean engine).
func load(c landscape.Chart) (*chart.Chart, error) {
	files := make([]*loader.BufferedFile, 0, len(c.Files))
	for name, data := range c.Files {
		files = append(files, &loader.BufferedFile{Name: name, Data: data})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	ch, err := loader.LoadFiles(files)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", c.Path, err)
	}
	if len(ch.Dependencies()) > 0 || len(ch.Metadata.Dependencies) > 0 {
		return nil, fmt.Errorf("load %s: subcharts are not supported", c.Path)
	}
	return ch, nil
}

// validate checks the values against the chart's values.schema.json (chartutil.ValidateAgainstSchema);
// a remote $ref is never fetched (the registry reads Git, not the web) and fails the render.
func validate(schemaJSON []byte, values map[string]any) error {
	if len(bytes.TrimSpace(schemaJSON)) == 0 {
		return nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return err
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(jsonschema.SchemeURLLoader{})
	if err := c.AddResource("file:///values.schema.json", doc); err != nil {
		return err
	}
	s, err := c.Compile("file:///values.schema.json")
	if err != nil {
		return err
	}
	return s.Validate(any(values))
}

// renderValues is the top-level object of every template (chartutil.ToRenderValues).
func renderValues(ch *chart.Chart, release, namespace string, values map[string]any) map[string]any {
	return map[string]any{
		"Values": values,
		"Release": map[string]any{"Name": release, "Namespace": namespace, "Revision": 1, "IsInstall": true,
			"IsUpgrade": false, "Service": "Helm"},
		"Chart": struct {
			chart.Metadata
			IsRoot bool
		}{*ch.Metadata, true},
		"Files":        newFiles(ch.Files),
		"Capabilities": defaultCapabilities,
		"Subcharts":    map[string]any{},
	}
}

// mergeMaps deep-merges b into a: b's values win, nested maps merge (helm's -f semantics).
func mergeMaps(a, b map[string]any) map[string]any {
	out := make(map[string]any, len(a))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		if bm, ok := v.(map[string]any); ok {
			if am, ok := out[k].(map[string]any); ok {
				out[k] = mergeMaps(am, bm)
				continue
			}
		}
		out[k] = v
	}
	return out
}

// coalesce lays the user values over the chart's defaults (chartutil.CoalesceValues): user values
// win, nested maps merge, and a user null removes the default.
func coalesce(defaults, user map[string]any) map[string]any {
	out := make(map[string]any, len(defaults)+len(user))
	for k, v := range defaults {
		out[k] = v
	}
	for k, v := range user {
		if v == nil {
			delete(out, k)
			continue
		}
		um, uok := v.(map[string]any)
		dm, dok := out[k].(map[string]any)
		if uok && dok {
			out[k] = coalesce(dm, um)
			continue
		}
		out[k] = v
	}
	return dropNulls(out)
}

// dropNulls removes the null leaves the defaults themselves carry.
func dropNulls(m map[string]any) map[string]any {
	for k, v := range m {
		switch x := v.(type) {
		case nil:
			delete(m, k)
		case map[string]any:
			m[k] = dropNulls(x)
		}
	}
	return m
}

// render executes every template of the chart, keyed by <chart>/<template path>.
func render(ch *chart.Chart, vals map[string]any) (rendered map[string]string, err error) {
	t := template.New("gotpl").Option("missingkey=zero")
	t.Funcs(funcMap(t, map[string]int{}))
	names := make([]string, 0, len(ch.Templates))
	byName := map[string]string{}
	library := ch.Metadata.Type == "library"
	for _, f := range ch.Templates {
		if f == nil || library && !strings.HasPrefix(path.Base(f.Name), "_") {
			continue
		}
		name := path.Join(ch.Name(), f.Name)
		names = append(names, name)
		byName[name] = string(f.Data)
	}
	sortTemplates(names)
	for _, name := range names {
		if _, err := t.New(name).Parse(byName[name]); err != nil {
			return nil, fmt.Errorf("parse error at (%s): %w", name, err)
		}
	}
	basePath := path.Join(ch.Name(), "templates")
	rendered = make(map[string]string, len(names))
	for _, name := range names {
		if strings.HasPrefix(path.Base(name), "_") {
			continue
		}
		vals["Template"] = map[string]any{"Name": name, "BasePath": basePath}
		var buf strings.Builder
		if err := t.ExecuteTemplate(&buf, name, vals); err != nil {
			return nil, execError(name, err)
		}
		rendered[name] = strings.ReplaceAll(buf.String(), "<no value>", "")
	}
	return rendered, nil
}

// sortTemplates orders the templates as Helm parses them: the deepest paths first, then by name
// descending, so a shallower file's define wins over a deeper one's.
func sortTemplates(names []string) {
	sort.SliceStable(names, func(i, j int) bool {
		a, b := strings.Count(names[i], "/"), strings.Count(names[j], "/")
		if a != b {
			return a > b
		}
		return names[i] > names[j]
	})
}

// execError keeps the message a `required` or `fail` call carries (Helm's cleanupExecError).
func execError(name string, err error) error {
	msg := err.Error()
	if i := strings.Index(msg, warnStart); i >= 0 {
		if j := strings.Index(msg[i:], warnEnd); j > 0 {
			return fmt.Errorf("execution error at (%s): %s", name, msg[i+len(warnStart):i+j])
		}
	}
	return fmt.Errorf("render %s: %w", name, err)
}

// manifestSep splits a rendered template into its documents (Helm's releaseutil.SplitManifests).
var manifestSep = regexp.MustCompile("(?:^|\\s*\n)---\\s*")

// decode splits the rendered templates into their YAML documents, in template order; NOTES.txt,
// partials and empty documents are skipped. A document decodes the way the cluster reads it
// (sigs.k8s.io/yaml: a duplicated key keeps its last value, as kubectl and ArgoCD apply it).
func decode(rendered map[string]string) ([]landscape.Manifest, error) {
	names := make([]string, 0, len(rendered))
	for name := range rendered {
		if ext := path.Ext(name); ext == ".yaml" || ext == ".yml" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := []landscape.Manifest{}
	for _, name := range names {
		_, template, _ := strings.Cut(name, "/")
		for _, text := range manifestSep.Split(rendered[name], -1) {
			if strings.TrimSpace(text) == "" {
				continue
			}
			var doc map[string]any
			if err := sigsyaml.Unmarshal([]byte(text), &doc); err != nil {
				return nil, fmt.Errorf("decode %s: %w", template, err)
			}
			if len(doc) > 0 {
				out = append(out, landscape.Manifest{Template: template, Object: doc})
			}
		}
	}
	return out, nil
}
