package helm

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

func demoChart() landscape.Chart {
	return landscape.Chart{Application: "demo", Path: "charts/demo", Files: map[string][]byte{
		"Chart.yaml":  []byte("apiVersion: v2\nname: demo\nversion: 0.1.0\nappVersion: 0.1.0\n"),
		"values.yaml": []byte("image:\n  repository: warehouse/demo\n  tag: 0.1.0\nmcp:\n  enabled: false\nkafka:\n  brokers: ''\n"),
		"templates/_helpers.tpl": []byte(`{{- define "demo.labels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}`),
		"templates/NOTES.txt": []byte("Installed {{ .Release.Name }}"),
		"templates/deployment.yaml": []byte(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ .Release.Name }}
  namespace: {{ .Release.Namespace }}
spec:
  template:
    metadata:
      labels:
        {{- include "demo.labels" . | nindent 8 }}
    spec:
      containers:
        - name: api
          image: "{{ .Values.image.repository }}:{{ .Values.image.tag }}"
          env:
            - name: KAFKA_BROKERS
              value: {{ required "kafka.brokers is required" .Values.kafka.brokers | quote }}
{{- if .Values.mcp.enabled }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ .Release.Name }}-mcp
{{- end }}
---
`),
	}, Values: []landscape.ValuesFile{
		{Path: "helm-values/_platform.yaml", Body: []byte("kafka:\n  brokers: kafka:9092\nmcp:\n  route:\n    parentRefs: [agent-router]\n")},
		{Path: "helm-values/demo.yaml", Body: []byte("mcp:\n  enabled: true\nimage:\n  repository: ghcr.io/iqvo/demo\n")},
	}}
}

func TestRenderMergesTheValueFilesAndDecodesEveryDocument(t *testing.T) {
	ms, err := Renderer{}.Render(demoChart())
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, m := range ms {
		got = append(got, m.Template+" "+m.Object["kind"].(string)+" "+m.Object["metadata"].(map[string]any)["name"].(string))
	}
	if strings.Join(got, "|") != "templates/deployment.yaml Deployment demo|templates/deployment.yaml Deployment demo-mcp" {
		t.Fatalf("manifests = %v", got)
	}
	d := ms[0].Object
	if d["metadata"].(map[string]any)["namespace"] != DefaultNamespace {
		t.Fatalf("namespace = %v", d["metadata"])
	}
	c := d["spec"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)
	if c["image"] != "ghcr.io/iqvo/demo:0.1.0" || c["env"].([]any)[0].(map[string]any)["value"] != "kafka:9092" {
		t.Fatalf("container = %v", c)
	}
	labels := d["spec"].(map[string]any)["template"].(map[string]any)["metadata"].(map[string]any)["labels"].(map[string]any)
	if labels["app.kubernetes.io/instance"] != "demo" {
		t.Fatalf("labels = %v", labels)
	}
}

func TestAChartThatDoesNotRenderIsAnError(t *testing.T) {
	c := demoChart()
	c.Values = nil // kafka.brokers is required
	if _, err := (Renderer{Namespace: "x"}).Render(c); err == nil || !strings.Contains(err.Error(), "kafka.brokers is required") {
		t.Fatalf("err = %v", err)
	}
	c = demoChart()
	delete(c.Files, "Chart.yaml")
	if _, err := (Renderer{}).Render(c); err == nil || !strings.Contains(err.Error(), "load charts/demo") {
		t.Fatalf("err = %v", err)
	}
	c = demoChart()
	c.Values = []landscape.ValuesFile{{Path: "helm-values/bad.yaml", Body: []byte("a: [")}}
	if _, err := (Renderer{}).Render(c); err == nil || !strings.Contains(err.Error(), "helm-values/bad.yaml") {
		t.Fatalf("err = %v", err)
	}
	c = demoChart()
	c.Files["templates/bad.yaml"] = []byte("a: [")
	if _, err := (Renderer{}).Render(c); err == nil || !strings.Contains(err.Error(), "decode templates/bad.yaml") {
		t.Fatalf("err = %v", err)
	}
	c = demoChart()
	c.Files["values.schema.json"] = []byte(`{"type": "object", "required": ["nope"]}`)
	if _, err := (Renderer{}).Render(c); err == nil || !strings.Contains(err.Error(), "values of charts/demo") {
		t.Fatalf("err = %v", err)
	}
}

func TestADuplicatedKeyKeepsItsLastValueAsTheClusterReadsIt(t *testing.T) {
	c := demoChart()
	c.Files["templates/dup.yaml"] = []byte("apiVersion: v1\nkind: Service\nmetadata:\n  name: dup\n  labels:\n    a: one\n    a: two\n")
	ms, err := Renderer{}.Render(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := ms[2].Object["metadata"].(map[string]any)["labels"].(map[string]any)["a"]; ms[2].Template != "templates/dup.yaml" || got != "two" {
		t.Fatalf("dup = %s %v", ms[2].Template, got)
	}
}

func TestMergeMapsReplacesListsAndScalars(t *testing.T) {
	got := mergeMaps(map[string]any{"a": map[string]any{"x": 1, "y": []any{1}}, "b": 1},
		map[string]any{"a": map[string]any{"y": []any{2}}, "b": map[string]any{"z": 1}})
	a := got["a"].(map[string]any)
	if a["x"] != 1 || a["y"].([]any)[0] != 2 || got["b"].(map[string]any)["z"] != 1 {
		t.Fatalf("merged = %v", got)
	}
}
