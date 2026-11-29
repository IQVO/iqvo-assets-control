package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"sort"
	"strconv"
	"sync"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// FetchEcosystem resolves the ecosystem ref to a commit and reads its tarball.
func (c *Client) FetchEcosystem(ctx context.Context) (landscape.Ecosystem, error) {
	repo, ref := c.cfg.EcosystemRepository, c.cfg.EcosystemRef
	sha, err := c.commit(ctx, repo, ref)
	if err != nil {
		return landscape.Ecosystem{}, fmt.Errorf("resolve %s@%s: %w", repo, ref, err)
	}
	req, err := c.request(ctx, c.cfg.APIBaseURL+"/repos/"+repo+"/tarball/"+sha, "")
	if err != nil {
		return landscape.Ecosystem{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return landscape.Ecosystem{}, fmt.Errorf("download %s tarball: %w", repo, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return landscape.Ecosystem{}, fmt.Errorf("download %s tarball: unexpected status %d", repo, resp.StatusCode)
	}
	return ReadEcosystem(resp.Body, repo, ref, sha)
}

type repoJSON struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Archived      bool   `json:"archived"`
	DefaultBranch string `json:"default_branch"`
}

type contentJSON struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type pinsJSON struct {
	Pins []struct {
		Local string `json:"local"`
		Repo  string `json:"repo"`
		Path  string `json:"path"`
		Ref   string `json:"ref"`
	} `json:"pins"`
}

// repositories lists the organisation's non-archived repositories.
func (c *Client) repositories(ctx context.Context) ([]repoJSON, error) {
	var out []repoJSON
	for page := 1; page <= 20; page++ {
		url := c.cfg.APIBaseURL + "/orgs/" + c.cfg.Org + "/repos?per_page=100&page=" + strconv.Itoa(page)
		body, err := c.get(ctx, url, "application/vnd.github+json", true)
		if err != nil {
			return nil, fmt.Errorf("list %s repositories: %w", c.cfg.Org, err)
		}
		var batch []repoJSON
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, fmt.Errorf("list %s repositories: %w", c.cfg.Org, err)
		}
		for _, r := range batch {
			if !r.Archived {
				out = append(out, r)
			}
		}
		if len(batch) < 100 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// FetchRepositories reads every organisation repository's highest SemVer system/ bundle and its
// contracts/pinned.json at the configured ref (or the default branch when the ref is missing).
func (c *Client) FetchRepositories(ctx context.Context) ([]landscape.Bundle, []landscape.PinSet, error) {
	repos, err := c.repositories(ctx)
	if err != nil {
		return nil, nil, err
	}
	type result struct {
		bundle *landscape.Bundle
		pins   *landscape.PinSet
		err    error
	}
	results := make([]result, len(repos))
	sem := make(chan struct{}, c.cfg.Concurrency)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, r repoJSON) {
			defer wg.Done()
			defer func() { <-sem }()
			b, p, err := c.repository(ctx, r)
			results[i] = result{b, p, err}
		}(i, r)
	}
	wg.Wait()
	var bundles []landscape.Bundle
	var pins []landscape.PinSet
	var errs []error
	for _, r := range results {
		if r.err != nil {
			errs = append(errs, r.err)
		}
		if r.bundle != nil {
			bundles = append(bundles, *r.bundle)
		}
		if r.pins != nil {
			pins = append(pins, *r.pins)
		}
	}
	return bundles, pins, errors.Join(errs...)
}

// repository reads one repository; a repository with neither file contributes nothing.
func (c *Client) repository(ctx context.Context, r repoJSON) (*landscape.Bundle, *landscape.PinSet, error) {
	full := r.FullName
	if full == "" {
		full = c.cfg.Org + "/" + r.Name
	}
	ref := c.cfg.Ref
	sha, err := c.commit(ctx, full, ref)
	if errors.Is(err, ErrNotFound) && r.DefaultBranch != "" && r.DefaultBranch != ref {
		ref = r.DefaultBranch
		sha, err = c.commit(ctx, full, ref)
	}
	if errors.Is(err, ErrNotFound) {
		return nil, nil, nil // an empty repository
	}
	if err != nil {
		return nil, nil, fmt.Errorf("resolve %s: %w", full, err)
	}
	b, err := c.bundle(ctx, r.Name, full, ref, sha)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s bundle: %w", full, err)
	}
	p, err := c.pins(ctx, r.Name, full, ref, sha)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s %s: %w", full, landscape.PinnedFile, err)
	}
	return b, p, nil
}

func (c *Client) bundle(ctx context.Context, app, full, ref, sha string) (*landscape.Bundle, error) {
	body, err := c.get(ctx, c.cfg.APIBaseURL+"/repos/"+full+"/contents/system?ref="+sha, "application/vnd.github+json", true)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []contentJSON
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, fmt.Errorf("list system/: %w", err)
	}
	version := ""
	for _, e := range entries {
		if e.Type == "dir" && landscape.IsVersion(e.Name) && (version == "" || landscape.CompareVersions(e.Name, version) > 0) {
			version = e.Name
		}
	}
	if version == "" {
		return nil, nil
	}
	b := &landscape.Bundle{Application: app, Version: version, Repository: full, Ref: ref, Commit: sha,
		Path: "system/" + version, Files: map[string]landscape.Doc{}, Raw: map[string][]byte{}}
	if err := c.bundleSums(ctx, b); err != nil {
		return nil, err
	}
	for _, name := range []string{landscape.BundleApplicationFile, landscape.BundleAssetsFile, landscape.BundleInteractionsFile} {
		if err := c.bundleFile(ctx, b, name, name != landscape.BundleInteractionsFile); err != nil {
			return nil, err
		}
	}
	for _, name := range assetDocuments(b.Files[landscape.BundleAssetsFile]) {
		if err := c.bundleFile(ctx, b, name, false); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// bundleFile reads and decodes one file of the bundle; a missing optional file is skipped.
func (c *Client) bundleFile(ctx context.Context, b *landscape.Bundle, name string, required bool) error {
	body, err := c.raw(ctx, b.Repository, b.Commit, path.Join(b.Path, name))
	if errors.Is(err, ErrNotFound) && !required {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path.Join(b.Path, name), err)
	}
	doc, err := Decoder{}.Decode(name, body)
	if err != nil {
		return err
	}
	b.Files[name] = doc
	b.Raw[name] = body
	return nil
}

// bundleSums reads the optional SHA256SUMS of the bundle (kept raw: the import verifies every
// specification document against it, ADR 0008).
func (c *Client) bundleSums(ctx context.Context, b *landscape.Bundle) error {
	body, err := c.raw(ctx, b.Repository, b.Commit, path.Join(b.Path, landscape.BundleSumsFile))
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path.Join(b.Path, landscape.BundleSumsFile), err)
	}
	b.Raw[landscape.BundleSumsFile] = body
	return nil
}

// assetDocuments lists the files system-assets.yaml references (`path` and `documents.*`).
func assetDocuments(assets landscape.Doc) []string {
	var out []string
	list, _ := assets["assets"].([]any)
	for _, e := range list {
		entry, _ := e.(map[string]any)
		if p, ok := entry["path"].(string); ok && p != "" {
			out = append(out, p)
		}
		docs, _ := entry["documents"].(map[string]any)
		for _, v := range docs {
			if p, ok := v.(string); ok && p != "" {
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (c *Client) pins(ctx context.Context, app, full, ref, sha string) (*landscape.PinSet, error) {
	body, err := c.raw(ctx, full, sha, landscape.PinnedFile)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var raw pinsJSON
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&raw); err != nil {
		return nil, err
	}
	set := &landscape.PinSet{Application: app, Repository: full, Ref: ref, Commit: sha}
	for _, p := range raw.Pins {
		set.Pins = append(set.Pins, landscape.Pin{Local: p.Local, Repo: p.Repo, Path: p.Path, Ref: p.Ref})
	}
	return set, nil
}
