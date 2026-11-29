package fakegithub

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnderConfinesPathsToTheFixtureRoot(t *testing.T) {
	s := &Server{root: Dir()}
	for rel, want := range map[string]string{
		"IQVO/ecosystem":                "IQVO/ecosystem",
		"IQVO/ecosystem/specs/../specs": "",
		"../../etc/passwd":              "",
		"IQVO/..":                       "",
		"/IQVO//ecosystem/":             "IQVO/ecosystem",
		"IQVO/ecosystem\x00.yaml":       "",
		"":                              ".",
	} {
		got, ok := s.under(rel)
		if want == "" {
			if ok {
				t.Fatalf("under(%q) = %q, want refused", rel, got)
			}
			continue
		}
		if !ok || got != filepath.Join(Dir(), filepath.FromSlash(want)) {
			t.Fatalf("under(%q) = %q %v", rel, got, ok)
		}
	}
}

func TestTraversalRequestsAreNotFound(t *testing.T) {
	s := New(filepath.Join(Dir(), "IQVO", "ecosystem"))
	defer s.Close()
	for _, path := range []string{
		"/raw/specs/..%2F..%2F..%2Ffakegithub.go/develop/x",
		"/raw/specs/pricing/develop/..%2F..%2F..%2F..%2Ffakegithub.go",
		"/repos/specs/pricing/contents/..%2F..%2F..",
		"/repos/..%2F..%2F../x/commits/develop",
	} {
		resp, err := http.Get(s.URL + path) //nolint:noctx // a local test server
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", path, resp.StatusCode)
		}
	}
	// an organisation outside the root lists no repository at all
	resp, err := http.Get(s.URL + "/orgs/..%2F..%2F../repos") //nolint:noctx // a local test server
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(body), "full_name") {
		t.Fatalf("repos outside the root = %s", body)
	}
}
