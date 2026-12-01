package landscape

// ADR 0009: what runs a service is read from its Helm chart, rendered with the platform's value
// files, at design time (git, never a cluster).

// Chart is an application's Helm chart as its repository holds it, with the value files of the
// platform repository it is deployed with, lowest precedence first.
type Chart struct {
	Application string
	Repository  string
	Ref         string
	Commit      string
	// Path is the chart folder inside the repository, e.g. `charts/facility-layout`.
	Path string
	// Files maps a path relative to Path to its bytes.
	Files  map[string][]byte
	Values []ValuesFile
	// Error says why the chart could not be read ("" when it was).
	Error string
}

// ValuesFile is one value file a chart is rendered with.
type ValuesFile struct {
	Repository string
	Ref        string
	Commit     string
	Path       string
	Body       []byte
}

// Manifest is one rendered Kubernetes object and the template that rendered it.
type Manifest struct {
	Template string
	Object   Doc
}

// Deployment is the rendering of one application's chart: its objects, or why it failed.
type Deployment struct {
	Application string
	Repository  string
	Ref         string
	Commit      string
	Path        string
	Values      []Evidence
	Manifests   []Manifest
	Error       string
	// Unread says Error is why the chart could not be read (its files or value files), as
	// opposed to why rendering it failed.
	Unread bool
}

// DeploymentOf records what rendering a chart produced: its manifests, or the error (a chart that
// cannot be read or rendered is a finding, never a failed import).
func DeploymentOf(c Chart, manifests []Manifest, err error) Deployment {
	d := Deployment{Application: c.Application, Repository: c.Repository, Ref: c.Ref, Commit: c.Commit, Path: c.Path,
		Values: []Evidence{}, Manifests: manifests, Error: c.Error, Unread: c.Error != ""}
	for _, v := range c.Values {
		d.Values = append(d.Values, Evidence{Repository: v.Repository, Commit: v.Commit, Path: v.Path})
	}
	if d.Error == "" && err != nil {
		d.Error = err.Error()
	}
	if d.Error != "" {
		d.Manifests = nil
	}
	return d
}
