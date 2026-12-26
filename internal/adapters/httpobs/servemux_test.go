package httpobs

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestWrapServeMuxNamesSpansByTemplateAndKeepsMuxRouting(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("GET /v1/things/{id}", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(r.PathValue("id"))) })
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })

	var logs bytes.Buffer
	h := WrapServeMux(mux, []string{"GET /healthz", "GET /v1/things/{id}", "/"}, "svc", slog.New(slog.NewJSONHandler(&logs, nil)))
	do := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}

	do(http.MethodGet, "/healthz")
	if len(rec.Ended()) != 0 || logs.Len() != 0 {
		t.Fatalf("probe was observed: %d spans, logs %s", len(rec.Ended()), logs.String())
	}
	if got := do(http.MethodGet, "/v1/things/abc").Body.String(); got != "abc" {
		t.Fatalf("path value = %q", got)
	}
	if name := rec.Ended()[0].Name(); !strings.Contains(name, "/v1/things/{id}") || strings.Contains(name, "abc") {
		t.Fatalf("span name %q does not use the route template", name)
	}
	if !strings.Contains(logs.String(), `"route":"/v1/things/{id}"`) {
		t.Fatalf("request log: %s", logs.String())
	}
	for _, c := range []struct{ method, path string }{{http.MethodGet, "/nope"}, {http.MethodDelete, "/v1/things/abc"}} {
		if got := do(c.method, c.path).Code; got != http.StatusTeapot {
			t.Errorf("%s %s = %d, want the mux's own answer", c.method, c.path, got)
		}
	}
}
