package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestObservedLogsRequestsButNotProbes(t *testing.T) {
	var logs bytes.Buffer
	h := observed(newRouter(http.NotFoundHandler(), "1"), "svc", slog.New(slog.NewJSONHandler(&logs, nil)))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if logs.Len() != 0 {
		t.Fatalf("probe logged: %s", logs.String())
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if !strings.Contains(logs.String(), `"route":"/mcp"`) {
		t.Fatalf("request log: %s", logs.String())
	}
}
