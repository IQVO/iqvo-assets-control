package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// Errors of the GitHub client.
var (
	ErrNotFound    = errors.New("github: not found")
	ErrRateLimited = errors.New("github: API rate limit exhausted (set GITHUB_TOKEN to raise it)")
)

// Config configures the adapter. Empty URLs default to GitHub's.
type Config struct {
	APIBaseURL          string
	RawBaseURL          string
	Token               string
	Org                 string
	EcosystemRepository string
	EcosystemRef        string
	// Ref is the branch read in every application repository (default develop; a repository
	// without it is read at its default branch).
	Ref string
	// PlatformRepository holds the platform's Helm value files the charts are rendered with (ADR
	// 0009), read at PlatformRef under PlatformValuesDir (default <Org>/warehouse-infra, develop,
	// helm-values).
	PlatformRepository string
	PlatformRef        string
	PlatformValuesDir  string
	Concurrency        int
	HTTPClient         *http.Client
}

// Client reads the import sources from GitHub. It implements ports.SourceFetcher.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	etag map[string]cachedResponse
}

type cachedResponse struct {
	etag string
	body []byte
}

const maxAPIBody = 8 << 20

// New builds the client with the defaults applied.
func New(cfg Config) *Client {
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = "https://api.github.com"
	}
	if cfg.RawBaseURL == "" {
		cfg.RawBaseURL = "https://raw.githubusercontent.com"
	}
	cfg.APIBaseURL = strings.TrimRight(cfg.APIBaseURL, "/")
	cfg.RawBaseURL = strings.TrimRight(cfg.RawBaseURL, "/")
	if cfg.Org == "" {
		cfg.Org = "IQVO"
	}
	if cfg.EcosystemRepository == "" {
		cfg.EcosystemRepository = cfg.Org + "/ecosystem"
	}
	if cfg.EcosystemRef == "" {
		cfg.EcosystemRef = "develop"
	}
	if cfg.Ref == "" {
		cfg.Ref = "develop"
	}
	if cfg.PlatformRepository == "" {
		cfg.PlatformRepository = cfg.Org + "/warehouse-infra"
	}
	if cfg.PlatformRef == "" {
		cfg.PlatformRef = "develop"
	}
	if cfg.PlatformValuesDir == "" {
		cfg.PlatformValuesDir = "helm-values"
	}
	if cfg.Concurrency < 1 {
		cfg.Concurrency = 8
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute, Transport: otelhttp.NewTransport(http.DefaultTransport)}
	}
	return &Client{cfg: cfg, http: hc, etag: map[string]cachedResponse{}}
}

// get performs a GET and returns the body. API responses are cached by ETag: a repeated request
// sends If-None-Match and a 304 (free against the rate limit) answers the cached body.
func (c *Client) get(ctx context.Context, url, accept string, cache bool) ([]byte, error) {
	req, err := c.request(ctx, url, accept)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	prev, hasPrev := c.etag[url]
	c.mu.Unlock()
	if cache && hasPrev {
		req.Header.Set("If-None-Match", prev.etag)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotModified && hasPrev {
		return prev.body, nil
	}
	if err := statusError(url, resp); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIBody))
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	if et := resp.Header.Get("ETag"); cache && et != "" {
		c.mu.Lock()
		c.etag[url] = cachedResponse{etag: et, body: body}
		c.mu.Unlock()
	}
	return body, nil
}

func (c *Client) request(ctx context.Context, url, accept string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "iqvo-assets-control")
	if c.cfg.Token != "" {
		req.Header.Set("Authorization", "token "+c.cfg.Token)
	}
	return req, nil
}

// statusError classifies a non-200 answer: missing (404, 409 empty repository, 422 unknown ref),
// rate limited (429, or 403 with no remaining quota) or unexpected.
func statusError(url string, resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusOK:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnprocessableEntity ||
		resp.StatusCode == http.StatusConflict:
		return ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0"):
		return ErrRateLimited
	}
	return fmt.Errorf("GET %s: unexpected status %d", url, resp.StatusCode)
}

// commit resolves a ref of a repository to its commit SHA.
func (c *Client) commit(ctx context.Context, repository, ref string) (string, error) {
	body, err := c.get(ctx, c.cfg.APIBaseURL+"/repos/"+repository+"/commits/"+ref, "application/vnd.github.sha", true)
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(string(body))
	if len(sha) < 7 {
		return "", fmt.Errorf("github: %s@%s resolved to %q, not a commit", repository, ref, sha)
	}
	return sha, nil
}

// rawBackoff paces the re-reads of a file the raw host answers 404.
var rawBackoff = []time.Duration{200 * time.Millisecond, 500 * time.Millisecond}

// raw reads a file of a repository at a commit from raw.githubusercontent.com (not rate limited).
// A 404 is re-read before it is answered: the raw host serves from a cache that answers 404 for a
// while for a file a tree just listed, and a chart read at that moment would be a finding.
func (c *Client) raw(ctx context.Context, repository, commit, path string) ([]byte, error) {
	url := c.cfg.RawBaseURL + "/" + repository + "/" + commit + "/" + path
	for attempt := 0; ; attempt++ {
		body, err := c.get(ctx, url, "", false)
		if !errors.Is(err, ErrNotFound) || attempt >= len(rawBackoff) {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(rawBackoff[attempt]):
		}
	}
}
