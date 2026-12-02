package landscape

import (
	"errors"
	"testing"
)

// TestDeploymentOfSaysAReadErrorFromARenderError: DeploymentOf records why a chart produced no
// manifests, could not be read (Unread) or did not render, keeps the read error over a render
// one, and never answers both manifests and an error.
func TestDeploymentOfSaysAReadErrorFromARenderError(t *testing.T) {
	manifests := []Manifest{{Template: "templates/configmap.yaml", Object: Doc{"kind": "ConfigMap"}}}
	rendered := Chart{Application: "alpha", Repository: "IQVO/alpha", Ref: "v1.0.0", Commit: "c0", Path: "charts/alpha",
		Values: []ValuesFile{{Repository: "IQVO/warehouse-infra", Ref: "develop", Commit: "c1", Path: "helm-values/alpha.yaml"}}}
	d := DeploymentOf(rendered, manifests, nil)
	if d.Error != "" || d.Unread || len(d.Manifests) != 1 || len(d.Values) != 1 || d.Values[0].Path != "helm-values/alpha.yaml" {
		t.Fatalf("a rendered chart = %+v", d)
	}
	failed := DeploymentOf(rendered, manifests, errors.New("template: alpha/templates/deployment.yaml: nil pointer"))
	if failed.Error != "template: alpha/templates/deployment.yaml: nil pointer" || failed.Unread || failed.Manifests != nil {
		t.Fatalf("a chart that does not render = %+v", failed)
	}
	unread := rendered
	unread.Error = "charts/alpha/Chart.yaml: github: not found"
	for _, err := range []error{nil, errors.New("template: never reached")} {
		got := DeploymentOf(unread, manifests, err)
		if got.Error != unread.Error || !got.Unread || got.Manifests != nil {
			t.Fatalf("a chart that cannot be read (err %v) = %+v", err, got)
		}
	}
}
