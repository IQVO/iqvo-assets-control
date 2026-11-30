package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The Helm chart of every application (ADR 0009): `charts/<repo>/` of each repository, at the
// release tag of its System Assets bundle when it has one, with the platform repository's value
// files (`helm-values/_platform.yaml`, `<repo>.yaml`, `kind-resources/<repo>.yaml`, lowest
// precedence first, as the platform's ArgoCD Applications pass them).

// Platform value files, relative to the values folder.
const (
	platformValuesFile = "_platform.yaml"
	resourcesValuesDir = "kind-resources"
	maxChartFiles      = 400
)

type treeJSON struct {
	Tree []struct {
		Path string `json:"path"`
		Type string `json:"type"`
	} `json:"tree"`
}

// platform is the platform repository resolved once per import.
type platform struct {
	repository, ref, commit, dir string
	common                       *landscape.ValuesFile
	err                          error
}

// FetchCharts reads the chart of every repository that has one. A chart that cannot be read is
// answered with its Error; only listing the repositories fails the call.
func (c *Client) FetchCharts(ctx context.Context, releases map[string]string) ([]landscape.Chart, error) {
	repos, err := c.repositories(ctx)
	if err != nil {
		return nil, err
	}
	p := c.platform(ctx)
	results := make([]*landscape.Chart, len(repos))
	sem := make(chan struct{}, c.cfg.Concurrency)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, r repoJSON) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = c.chart(ctx, r, releases[r.Name], p)
		}(i, r)
	}
	wg.Wait()
	var out []landscape.Chart
	for _, ch := range results {
		if ch != nil {
			out = append(out, *ch)
		}
	}
	return out, nil
}

// platform resolves the platform repository and reads its common value file.
func (c *Client) platform(ctx context.Context) *platform {
	p := &platform{repository: c.cfg.PlatformRepository, ref: c.cfg.PlatformRef, dir: c.cfg.PlatformValuesDir}
	p.commit, p.err = c.commit(ctx, p.repository, p.ref)
	if p.err != nil {
		p.err = fmt.Errorf("resolve %s@%s: %w", p.repository, p.ref, p.err)
		return p
	}
	p.common, p.err = c.valuesFile(ctx, p, platformValuesFile)
	return p
}

// valuesFile reads one value file of the platform repository (nil when it has none).
func (c *Client) valuesFile(ctx context.Context, p *platform, name string) (*landscape.ValuesFile, error) {
	file := path.Join(p.dir, name)
	body, err := c.raw(ctx, p.repository, p.commit, file)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &landscape.ValuesFile{Repository: p.repository, Ref: p.ref, Commit: p.commit, Path: file, Body: body}, nil
}

// chart reads one repository's chart (nil when it has none).
func (c *Client) chart(ctx context.Context, r repoJSON, version string, p *platform) *landscape.Chart {
	full := r.FullName
	if full == "" {
		full = c.cfg.Org + "/" + r.Name
	}
	ref, sha, err := c.chartRef(ctx, full, r, version)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	ch := &landscape.Chart{Application: r.Name, Repository: full, Ref: ref, Commit: sha, Path: "charts/" + r.Name,
		Files: map[string][]byte{}}
	if err != nil {
		ch.Error = err.Error()
		return ch
	}
	files, err := c.chartFiles(ctx, full, sha, ch.Path)
	if err != nil || len(files) == 0 {
		if err == nil {
			return nil
		}
		ch.Error = err.Error()
		return ch
	}
	for _, f := range files {
		body, err := c.raw(ctx, full, sha, f)
		if err != nil {
			ch.Error = fmt.Sprintf("%s: %v", f, err)
			return ch
		}
		ch.Files[strings.TrimPrefix(f, ch.Path+"/")] = body
	}
	ch.Values, err = c.chartValues(ctx, r.Name, p)
	if err != nil {
		ch.Error = err.Error()
	}
	return ch
}

// chartRef resolves where a chart is read: the release tag v<version> (or <version>) of the
// bundle, else the configured ref, else the default branch.
func (c *Client) chartRef(ctx context.Context, full string, r repoJSON, version string) (ref, sha string, err error) {
	refs := []string{c.cfg.Ref}
	if version != "" {
		refs = []string{"v" + version, version, c.cfg.Ref}
	}
	if r.DefaultBranch != "" && r.DefaultBranch != c.cfg.Ref {
		refs = append(refs, r.DefaultBranch)
	}
	for _, ref := range refs {
		sha, err = c.commit(ctx, full, ref)
		if !errors.Is(err, ErrNotFound) {
			if err != nil {
				err = fmt.Errorf("resolve %s@%s: %w", full, ref, err)
			}
			return ref, sha, err
		}
	}
	return "", "", ErrNotFound
}

// chartFiles lists the files under the chart folder at a commit (one call: the recursive tree).
func (c *Client) chartFiles(ctx context.Context, full, sha, dir string) ([]string, error) {
	body, err := c.get(ctx, c.cfg.APIBaseURL+"/repos/"+full+"/git/trees/"+sha+"?recursive=1", "application/vnd.github+json", true)
	if err != nil {
		return nil, fmt.Errorf("list %s tree: %w", full, err)
	}
	var tree treeJSON
	if err := json.Unmarshal(body, &tree); err != nil {
		return nil, fmt.Errorf("list %s tree: %w", full, err)
	}
	var out []string
	for _, e := range tree.Tree {
		if e.Type == "blob" && strings.HasPrefix(e.Path, dir+"/") {
			out = append(out, e.Path)
		}
	}
	if len(out) > maxChartFiles {
		return nil, fmt.Errorf("%s holds %d files, more than %d", dir, len(out), maxChartFiles)
	}
	sort.Strings(out)
	return out, nil
}

// chartValues are the platform value files of one application, lowest precedence first.
func (c *Client) chartValues(ctx context.Context, app string, p *platform) ([]landscape.ValuesFile, error) {
	if p.err != nil {
		return nil, fmt.Errorf("platform values: %w", p.err)
	}
	var out []landscape.ValuesFile
	if p.common != nil {
		out = append(out, *p.common)
	}
	for _, name := range []string{app + ".yaml", path.Join(resourcesValuesDir, app+".yaml")} {
		v, err := c.valuesFile(ctx, p, name)
		if err != nil {
			return nil, err
		}
		if v != nil {
			out = append(out, *v)
		}
	}
	return out, nil
}
