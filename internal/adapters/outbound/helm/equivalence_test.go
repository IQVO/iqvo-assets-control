package helm

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	sigsyaml "sigs.k8s.io/yaml"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The lean engine must render exactly what the Helm SDK engine renders (ADR 0009). The SDK engine
// is linked into this test only, never into a binary.

// sdkRender renders the chart with the Helm SDK engine, the way `helm template` does.
func sdkRender(t *testing.T, c landscape.Chart) (map[string]string, error) {
	t.Helper()
	ch, err := load(c)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]any{}
	for _, v := range c.Values {
		vals := map[string]any{}
		if err := sigsyaml.Unmarshal(v.Body, &vals); err != nil {
			t.Fatal(err)
		}
		values = mergeMaps(values, vals)
	}
	opts := chartutil.ReleaseOptions{Name: c.Application, Namespace: DefaultNamespace, Revision: 1, IsInstall: true}
	rv, err := chartutil.ToRenderValues(ch, values, opts, chartutil.DefaultCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	return engine.Render(ch, rv)
}

// leanRender renders the chart with this package's engine.
func leanRender(t *testing.T, c landscape.Chart) (map[string]string, error) {
	t.Helper()
	ch, err := load(c)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]any{}
	for _, v := range c.Values {
		vals := map[string]any{}
		if err := sigsyaml.Unmarshal(v.Body, &vals); err != nil {
			t.Fatal(err)
		}
		values = mergeMaps(values, vals)
	}
	return render(ch, renderValues(ch, c.Application, DefaultNamespace, coalesce(ch.Values, values)))
}

func assertSameRender(t *testing.T, c landscape.Chart) {
	t.Helper()
	want, wantErr := sdkRender(t, c)
	got, gotErr := leanRender(t, c)
	if (wantErr == nil) != (gotErr == nil) {
		t.Fatalf("%s: sdk err %v, lean err %v", c.Application, wantErr, gotErr)
	}
	if wantErr != nil {
		return
	}
	names := make([]string, 0, len(want))
	for n := range want {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(got) != len(want) {
		t.Fatalf("%s: lean rendered %d templates, sdk %d", c.Application, len(got), len(want))
	}
	for _, n := range names {
		if got[n] != want[n] {
			t.Fatalf("%s: %s differs\n--- sdk\n%s\n--- lean\n%s", c.Application, n, want[n], got[n])
		}
	}
}

// richChart exercises what the lean engine re-implements: include, tpl, required, toYaml,
// fromYaml, toJson, .Files, .Capabilities, .Template, sprig, nulls in values and define order.
func richChart() landscape.Chart {
	c := demoChart()
	c.Files["files/app.conf"] = []byte("a=1\nb=2\n")
	c.Files["values.yaml"] = []byte("image:\n  repository: warehouse/demo\n  tag: 0.1.0\nmcp:\n  enabled: false\n" +
		"kafka:\n  brokers: ''\nextra:\n  drop: me\n  keep: 1\nlabels:\n  team: wms\nmessage: '{{ .Release.Name }}-tpl'\nnothing: null\n")
	c.Files["templates/_more.tpl"] = []byte(`{{- define "demo.labels" -}}overridden{{- end -}}`)
	c.Files["templates/nested/_deep.tpl"] = []byte(`{{- define "demo.deep" -}}deep {{ .Values.labels.team }}{{- end -}}`)
	c.Files["templates/configmap.yaml"] = []byte(`apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Release.Name }}-config
  labels: {{- toYaml .Values.labels | nindent 4 }}
  annotations:
    checksum: {{ .Files.Get "files/app.conf" | sha256sum }}
    tpl: {{ tpl .Values.message . | quote }}
    deep: {{ include "demo.deep" . | quote }}
    json: {{ toJson .Values.extra | quote }}
    yaml: {{ (fromYaml "x: 1").x | quote }}
    kube: {{ .Capabilities.KubeVersion.Version | quote }}
    apps: {{ .Capabilities.APIVersions.Has "apps/v1" | quote }}
    base: {{ .Template.BasePath | quote }}
    name: {{ .Template.Name | quote }}
    chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | quote }}
    missing: "{{ .Values.nope }}"
    lookup: {{ lookup "v1" "Secret" "ns" "x" | len | quote }}
    lines: {{ .Files.Lines "files/app.conf" | len | quote }}
    revision: {{ .Release.Revision | quote }}
    service: {{ .Release.Service | quote }}
    root: {{ .Chart.IsRoot | quote }}
data:
{{ (.Files.Glob "files/*").AsConfig | indent 2 }}
`)
	c.Values = append(c.Values, landscape.ValuesFile{Path: "helm-values/override.yaml",
		Body: []byte("extra:\n  drop: null\nlabels:\n  tier: '1'\n")})
	return c
}

func TestTheLeanEngineRendersWhatTheHelmSDKRenders(t *testing.T) {
	assertSameRender(t, demoChart())
	assertSameRender(t, richChart())
	broken := demoChart()
	broken.Values = nil
	assertSameRender(t, broken)
	failing := demoChart()
	failing.Files["templates/fail.yaml"] = []byte(`{{ fail "no way" }}`)
	assertSameRender(t, failing)
}

// TestTheFixtureChartRendersLikeTheHelmSDK: the fake GitHub's warehouse-planning chart, with its
// platform values, renders the same both ways.
func TestTheFixtureChartRendersLikeTheHelmSDK(t *testing.T) {
	root := filepath.Join("..", "..", "..", "testkit", "fakegithub", "testdata", "IQVO")
	assertSameRender(t, chartFromDir(t, "warehouse-planning", filepath.Join(root, "warehouse-planning", "charts", "warehouse-planning"),
		filepath.Join(root, "warehouse-infra", "helm-values")))
}

// TestTheFleetChartsRenderLikeTheHelmSDK compares every chart under $HELM_EQUIVALENCE_CHARTS
// (<app>/ folders, each a chart) rendered with the value files of $HELM_EQUIVALENCE_VALUES; it is
// skipped when they are unset (a local check against the whole fleet).
func TestTheFleetChartsRenderLikeTheHelmSDK(t *testing.T) {
	charts, values := os.Getenv("HELM_EQUIVALENCE_CHARTS"), os.Getenv("HELM_EQUIVALENCE_VALUES")
	if charts == "" || values == "" {
		t.Skip("HELM_EQUIVALENCE_CHARTS / HELM_EQUIVALENCE_VALUES unset")
	}
	dirs, err := os.ReadDir(charts)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range dirs {
		if d.IsDir() {
			assertSameRender(t, chartFromDir(t, d.Name(), filepath.Join(charts, d.Name()), values))
			n++
		}
	}
	t.Logf("%d charts render the same", n)
}

func chartFromDir(t *testing.T, app, dir, valuesDir string) landscape.Chart {
	t.Helper()
	c := landscape.Chart{Application: app, Path: "charts/" + app, Files: map[string][]byte{}}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		c.Files[filepath.ToSlash(rel)], err = os.ReadFile(p) //nolint:gosec // test input
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"_platform.yaml", app + ".yaml", filepath.Join("kind-resources", app+".yaml")} {
		if body, err := os.ReadFile(filepath.Join(valuesDir, name)); err == nil { //nolint:gosec // test input
			c.Values = append(c.Values, landscape.ValuesFile{Path: "helm-values/" + strings.ReplaceAll(name, "\\", "/"), Body: body})
		}
	}
	return c
}
