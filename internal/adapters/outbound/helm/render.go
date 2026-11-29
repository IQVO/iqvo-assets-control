// Package helm renders an application's Helm chart in-process with the Helm SDK (chart loader +
// template engine), the way `helm template` does: no cluster client, no helm binary (ADR 0009).
package helm

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"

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
	files := make([]*loader.BufferedFile, 0, len(c.Files))
	for name, data := range c.Files {
		files = append(files, &loader.BufferedFile{Name: name, Data: data})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	ch, err := loader.LoadFiles(files)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", c.Path, err)
	}
	values := map[string]any{}
	for _, v := range c.Values {
		vals, err := chartutil.ReadValues(v.Body)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", v.Path, err)
		}
		values = mergeMaps(values, vals.AsMap())
	}
	ns := r.Namespace
	if ns == "" {
		ns = DefaultNamespace
	}
	opts := chartutil.ReleaseOptions{Name: c.Application, Namespace: ns, Revision: 1, IsInstall: true}
	rv, err := chartutil.ToRenderValues(ch, values, opts, chartutil.DefaultCapabilities)
	if err != nil {
		return nil, fmt.Errorf("values of %s: %w", c.Path, err)
	}
	out, err := engine.Render(ch, rv)
	if err != nil {
		return nil, err
	}
	return decode(ch.Name(), out)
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

// decode splits the rendered templates into their YAML documents, in template order; NOTES.txt,
// partials and empty documents are skipped.
func decode(chart string, rendered map[string]string) ([]landscape.Manifest, error) {
	names := make([]string, 0, len(rendered))
	for name := range rendered {
		if ext := path.Ext(name); (ext == ".yaml" || ext == ".yml") && !strings.HasPrefix(path.Base(name), "_") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := []landscape.Manifest{}
	for _, name := range names {
		template := strings.TrimPrefix(name, chart+"/")
		dec := yaml.NewDecoder(bytes.NewReader([]byte(rendered[name])))
		for {
			var doc map[string]any
			err := dec.Decode(&doc)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("decode %s: %w", template, err)
			}
			if len(doc) > 0 {
				out = append(out, landscape.Manifest{Template: template, Object: doc})
			}
		}
	}
	return out, nil
}
