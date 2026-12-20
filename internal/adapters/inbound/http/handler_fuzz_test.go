package http_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/config"
	inhttp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/http"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/helm"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

// fuzzHandler is the REST handler over one completed import of the fixture fleet, served through httptest
// recorders (no listener: a fuzz run must not exhaust ephemeral ports).
func fuzzHandler(tb testing.TB) http.Handler {
	tb.Helper()
	fake := fakegithub.New(fakegithub.Dir())
	tb.Cleanup(fake.Close)
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		tb.Fatal(err)
	}
	store := memory.NewStore()
	gh := github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL()})
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: store, Models: store,
		Fetcher: gh, Charts: gh, Decisions: gh, Renderer: helm.Renderer{}, Registry: reg,
		Bundles: &memory.Bundles{}, Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		tb.Fatal(err)
	}
	if _, _, err := svc.RequestImport(context.Background(), ""); err != nil {
		tb.Fatal(err)
	}
	if _, err := svc.RunNextImport(context.Background()); err != nil {
		tb.Fatal(err)
	}
	return inhttp.NewHandler(svc, func(context.Context) error { return nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// contractRoutes are the method and path template of every operation of apis/openapi.yaml.
func contractRoutes(tb testing.TB) [][2]string {
	tb.Helper()
	var routes [][2]string
	doc := spec(tb)
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			routes = append(routes, [2]string{method, path})
		}
	}
	slices.SortFunc(routes, func(a, b [2]string) int { return strings.Compare(a[1]+a[0], b[1]+b[0]) })
	return routes
}

// FuzzRESTRequests: any operation of the contract with any path parameter, query string, Accept and
// Idempotency-Key header and body answers below 500 (a handler panic is recovered into a 500, so it shows
// here too), and a client error is a problem+json document.
func FuzzRESTRequests(f *testing.F) {
	handler := fuzzHandler(f)
	routes := contractRoutes(f)
	at := func(method, path string) int {
		i := slices.IndexFunc(routes, func(r [2]string) bool { return r[0] == method && r[1] == path })
		if i < 0 {
			f.Fatalf("%s %s is not a route of the contract", method, path)
		}
		return i
	}
	bundle := `{"application":"x","version":"1.0.0","files":{"application.yaml":"a: 1","system-assets.yaml":"b: 2"}}`
	f.Add(at("GET", "/v1/snapshots"), "latest", "limit=2", "", "", []byte(nil))
	f.Add(at("GET", "/v1/snapshots"), "", "limit=999999&cursor=!!", "", "", []byte(nil))
	f.Add(at("GET", "/v1/snapshots/{snapshotId}"), "nope", "", "", "", []byte(nil))
	f.Add(at("GET", "/v1/graph"), "", "lens=nope", "", "", []byte(nil))
	f.Add(at("GET", "/v1/graph"), "", "lens=systems&focus=system:ghost&depth=-1", "", "", []byte(nil))
	f.Add(at("GET", "/v1/search"), "", "q=item&type=message&limit=-1", "application/yaml", "", []byte(nil))
	f.Add(at("GET", "/v1/resources/{type}/{resourceId}"), "alpha", "snapshot=latest", "*/*;q=0", "", []byte(nil))
	f.Add(at("POST", "/v1/snapshots"), "", "", "", "a\x01b", []byte(nil))
	f.Add(at("POST", "/v1/snapshots"), "", "", "", "key-1", []byte(nil))
	f.Add(at("POST", "/v1/system-bundles"), "", "", "", "key-2", []byte(bundle))
	f.Add(at("POST", "/v1/system-bundles"), "", "", "", "key-2", []byte(`{"application":"y","version":"1.0.0","files":{"application.yaml":"a: 2","system-assets.yaml":"b: 2"}}`))
	f.Add(at("POST", "/v1/system-bundles"), "", "", "", "", []byte(`{"application":"BAD","version":"1","files":{}}`))
	f.Add(at("POST", "/v1/system-bundles"), "", "", "", "", []byte(`{"application":"z","version":"1.0.0","files":{"application.yaml":"{","system-assets.yaml":"{}"}}`))
	f.Add(at("POST", "/v1/system-bundles"), "", "", "", "", []byte(bundle+"}"))
	f.Fuzz(func(t *testing.T, which int, param, rawQuery, accept, key string, body []byte) {
		route := routes[(which%len(routes)+len(routes))%len(routes)]
		path := route[1]
		for strings.Contains(path, "{") {
			start := strings.Index(path, "{")
			end := strings.Index(path[start:], "}") + start
			path = path[:start] + url.PathEscape(param) + path[end+1:]
		}
		target := path
		if rawQuery != "" {
			target += "?" + rawQuery
		}
		req, err := http.NewRequestWithContext(context.Background(), route[0], "http://example.test"+target, strings.NewReader(string(body)))
		if err != nil {
			return // not a request a client can send
		}
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code >= http.StatusInternalServerError {
			t.Fatalf("%s %s answered %d: %s", route[0], target, rec.Code, rec.Body.String())
		}
		switch rec.Code {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity:
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
				t.Fatalf("%s %s answered %d with %q, want a problem+json body", route[0], target, rec.Code, ct)
			}
		}
	})
}
