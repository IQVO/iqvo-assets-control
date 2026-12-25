package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
)

func TestObservedLogsRequestsButNotProbes(t *testing.T) {
	var logs bytes.Buffer
	h := observed(newRouter(http.NotFoundHandler(), &a2a.AgentCard{}), "svc", slog.New(slog.NewJSONHandler(&logs, nil)))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if logs.Len() != 0 {
		t.Fatalf("probe logged: %s", logs.String())
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/a2a", nil))
	if !strings.Contains(logs.String(), `"route":"/a2a"`) {
		t.Fatalf("request log: %s", logs.String())
	}
}
