package http

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogSafeStripsLineBreaks(t *testing.T) {
	for in, want := range map[string]string{
		"/v1/domains/wms":                     "/v1/domains/wms",
		"/v1/domains/x\nlevel=ERROR msg=fake": "/v1/domains/xlevel=ERROR msg=fake",
		"a\r\nb\rc\n":                         "abc",
		"":                                    "",
	} {
		if got := logSafe(in); got != want {
			t.Fatalf("logSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

// A request whose path carries an encoded CR/LF cannot forge a log line: the failure is logged
// on one line with the matched route pattern and the path stripped of line breaks.
func TestAFailingRequestLogsOneLine(t *testing.T) {
	var buf bytes.Buffer
	h := NewHandler(nil, nil, slog.New(slog.NewTextHandler(&buf, nil))) // a nil service panics on use
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/domains/x%0D%0Alevel=ERROR%20msg=forged", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	out := buf.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, `route="GET /v1/domains/{domainId}"`) ||
		!strings.Contains(out, "path=\"/v1/domains/xlevel=ERROR msg=forged\"") {
		t.Fatalf("log = %q", out)
	}
}
