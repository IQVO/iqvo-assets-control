package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"github.com/IQVO/iqvo-assets-control/config"
	inhttp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/http"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/helm"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

// api is the REST adapter over the real GitHub adapter (against the fixture fake), the memory
// store and the use cases; every answer is validated against apis/openapi.yaml.
type api struct {
	t      *testing.T
	srv    *httptest.Server
	svc    *usecases.Service
	router routers.Router
	ping   error
}

func spec(t testing.TB) *openapi3.T {
	_, file, _, _ := runtime.Caller(0)
	doc, err := openapi3.NewLoader().LoadFromFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "apis", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	doc.Servers = openapi3.Servers{{URL: "/"}}
	return doc
}

func newAPI(t *testing.T) *api {
	t.Helper()
	return newAPIWith(t, nil)
}

// newJourneyAPI is newAPI over a registry that also carries the fixture journeys (ADR 0012).
func newJourneyAPI(t *testing.T) *api {
	t.Helper()
	js, err := appconfig.ParseJourneys(os.DirFS(fakegithub.JourneysDir()))
	if err != nil {
		t.Fatal(err)
	}
	return newAPIWith(t, js)
}

func newAPIWith(t *testing.T, journeys []landscape.Journey) *api {
	t.Helper()
	fake := fakegithub.New(fakegithub.Dir())
	t.Cleanup(fake.Close)
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	reg = reg.WithJourneys(journeys)
	store := memory.NewStore()
	gh := github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL()})
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: store, Models: store,
		Fetcher: gh, Charts: gh, Decisions: gh, Renderer: helm.Renderer{}, Registry: reg,
		Bundles: &memory.Bundles{}, Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	a := &api{t: t, svc: svc}
	router, err := gorillamux.NewRouter(spec(t))
	if err != nil {
		t.Fatal(err)
	}
	a.router = router
	a.srv = httptest.NewServer(inhttp.NewHandler(svc, func(context.Context) error { return a.ping }, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(a.srv.Close)
	return a
}

// call performs a request, validates the answer against the contract and decodes it.
func (a *api) call(method, path string, body []byte, header map[string]string, wantStatus int, out any) http.Header {
	a.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, a.srv.URL+path, bytes.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := noRedirects.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		a.t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, wantStatus, raw)
	}
	a.validate(req, resp, raw, body)
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			a.t.Fatalf("decode %s: %v", raw, err)
		}
	}
	return resp.Header
}

func (a *api) validate(req *http.Request, resp *http.Response, raw, body []byte) {
	a.t.Helper()
	u, _ := url.Parse(req.URL.String())
	vreq := req.Clone(context.Background())
	vreq.URL = u
	vreq.Body = io.NopCloser(bytes.NewReader(body))
	route, params, err := a.router.FindRoute(vreq)
	if err != nil {
		if resp.StatusCode == http.StatusNotFound {
			return // an unknown route has no contract
		}
		a.t.Fatalf("%s %s is not in apis/openapi.yaml: %v", req.Method, req.URL.Path, err)
	}
	in := &openapi3filter.RequestValidationInput{Request: vreq, PathParams: params, Route: route,
		Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
	err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in, Status: resp.StatusCode, Header: resp.Header, Body: io.NopCloser(bytes.NewReader(raw)),
		Options: &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true}})
	if err != nil {
		a.t.Fatalf("%s %s %d breaks the contract: %v\n%s", req.Method, req.URL.Path, resp.StatusCode, err, raw)
	}
}

func (a *api) importNow() string {
	a.t.Helper()
	var snap map[string]any
	a.call(http.MethodPost, "/v1/snapshots", nil, nil, http.StatusAccepted, &snap)
	if _, err := a.svc.RunNextImport(context.Background()); err != nil {
		a.t.Fatal(err)
	}
	return snap["id"].(string)
}

func readFile(t *testing.T, path string) string {
	b, err := os.ReadFile(path) //nolint:gosec // a test fixture
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var errDown = errors.New("db down")

// noRedirects answers a redirect itself instead of following it.
var noRedirects = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func fakegithubDir() string { return fakegithub.Dir() }

// with is the api bound to a subtest.
func (a *api) with(t *testing.T) *api {
	c := *a
	c.t = t
	return &c
}
