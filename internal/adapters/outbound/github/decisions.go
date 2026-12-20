package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Decision records (ADR 0016): every `docs/adr/NNNN-<slug>.md` of every non-archived repository
// of the organisation, at the configured ref (the default branch when the repository has no such
// ref). One tree call per repository finds them; the texts come from the raw host.
const (
	maxDecisionBytes    = 512 << 10
	maxDecisionsPerRepo = 500
)

// FetchDecisions reads the decision records of every repository. A repository that cannot be read
// is skipped and named in the joined error; the records of the others are still answered.
func (c *Client) FetchDecisions(ctx context.Context) ([]landscape.DecisionFile, error) {
	repos, err := c.repositories(ctx)
	if err != nil {
		return nil, err
	}
	results := make([][]landscape.DecisionFile, len(repos))
	errs := make([]error, len(repos))
	sem := make(chan struct{}, c.cfg.Concurrency)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, r repoJSON) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i], errs[i] = c.repositoryDecisions(ctx, r)
		}(i, r)
	}
	wg.Wait()
	var out []landscape.DecisionFile
	var failed []error
	for i := range repos {
		out = append(out, results[i]...)
		if errs[i] != nil {
			failed = append(failed, fmt.Errorf("%s: %w", repos[i].Name, errs[i]))
		}
	}
	return out, errors.Join(failed...)
}

// repositoryDecisions reads one repository's records.
func (c *Client) repositoryDecisions(ctx context.Context, r repoJSON) ([]landscape.DecisionFile, error) {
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
		return nil, nil // an empty repository
	}
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", full, err)
	}
	paths, err := c.decisionPaths(ctx, full, sha)
	if err != nil {
		return nil, err
	}
	out := make([]landscape.DecisionFile, 0, len(paths))
	for _, p := range paths {
		body, err := c.raw(ctx, full, sha, p)
		if err != nil {
			return out, fmt.Errorf("%s: %w", p, err)
		}
		out = append(out, landscape.DecisionFile{Repository: full, Ref: ref, Commit: sha, Path: p, Raw: body})
	}
	return out, nil
}

// decisionPaths lists the decision records of a repository at a commit (one call: the recursive
// tree), the oversized ones left out.
func (c *Client) decisionPaths(ctx context.Context, full, sha string) ([]string, error) {
	body, err := c.get(ctx, c.cfg.APIBaseURL+"/repos/"+full+"/git/trees/"+sha+"?recursive=1", "application/vnd.github+json", true)
	if err != nil {
		return nil, fmt.Errorf("list %s tree: %w", full, err)
	}
	var tree struct {
		Truncated bool `json:"truncated"`
		Tree      []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Size int    `json:"size"`
		} `json:"tree"`
	}
	if err := json.Unmarshal(body, &tree); err != nil {
		return nil, fmt.Errorf("list %s tree: %w", full, err)
	}
	var out []string
	for _, e := range tree.Tree {
		if _, _, _, ok := landscape.DecisionPath(e.Path); ok && e.Type == "blob" && e.Size <= maxDecisionBytes {
			out = append(out, e.Path)
		}
	}
	if tree.Truncated && len(out) == 0 {
		return nil, fmt.Errorf("the %s tree is truncated: its decision records cannot be listed", full)
	}
	if len(out) > maxDecisionsPerRepo {
		return nil, fmt.Errorf("%s holds %d decision records, more than %d", full, len(out), maxDecisionsPerRepo)
	}
	sort.Strings(out)
	return out, nil
}
