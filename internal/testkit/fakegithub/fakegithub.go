// Package fakegithub is a test double of the GitHub REST API and raw.githubusercontent.com that
// serves REAL fixture copies of fleet files from a directory tree `<root>/<org>/<repo>/...`
// (testdata/ holds copies of IQVO/ecosystem specs, a System Assets bundle and pinned.json files).
// Tests only: nothing under cmd/ imports it.
package fakegithub

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha1" //nolint:gosec // a fake commit id, not a security primitive
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Server is a running fake.
type Server struct {
	*httptest.Server
	root string
	mu   sync.Mutex
	hits map[string]int
	// RateLimited makes every API request answer 403 with no remaining quota.
	RateLimited bool
}

// Dir is the bundled fixture tree.
func Dir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "testdata")
}

// JourneysDir is the folder of the fixture journeys (config/journeys of a registry whose fleet
// is the fixture tree, ADR 0012).
func JourneysDir() string { return filepath.Join(Dir(), "journeys") }

// New starts a fake serving root.
func New(root string) *Server {
	s := &Server{root: root, hits: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// RawURL is the base URL of the raw file host.
func (s *Server) RawURL() string { return s.URL + "/raw" }

// Hits counts the requests whose path starts with prefix.
func (s *Server) Hits(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for p, c := range s.hits {
		if strings.HasPrefix(p, prefix) {
			n += c
		}
	}
	return n
}

// Commit is the fake commit SHA of a repository (stable per repository).
func Commit(repository string) string {
	sum := sha1.Sum([]byte(repository)) //nolint:gosec // see import
	return hex.EncodeToString(sum[:])
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.hits[r.URL.Path]++
	s.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if parts[0] == "raw" && len(parts) >= 5 {
		s.raw(w, parts[1]+"/"+parts[2], strings.Join(parts[4:], "/"))
		return
	}
	if s.RateLimited {
		w.Header().Set("X-RateLimit-Remaining", "0")
		http.Error(w, "rate limited", http.StatusForbidden)
		return
	}
	s.api(w, r, parts)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request, parts []string) {
	switch {
	case len(parts) == 3 && parts[0] == "orgs" && parts[2] == "repos":
		s.repos(w, r, parts[1])
	case len(parts) >= 5 && parts[0] == "repos":
		s.repo(w, r, parts)
	default:
		http.NotFound(w, r)
	}
}

// repo answers the /repos/{owner}/{repo}/... endpoints.
func (s *Server) repo(w http.ResponseWriter, r *http.Request, parts []string) {
	switch {
	case parts[3] == "commits":
		s.commit(w, r, parts[1]+"/"+parts[2])
	case len(parts) == 5 && parts[3] == "tarball":
		s.tarball(w, parts[1]+"/"+parts[2])
	case parts[3] == "contents":
		s.contents(w, parts[1]+"/"+parts[2], strings.Join(parts[4:], "/"))
	case len(parts) == 6 && parts[3] == "git" && parts[4] == "trees":
		s.tree(w, r, parts[1]+"/"+parts[2])
	default:
		http.NotFound(w, r)
	}
}

// under confines a slash-separated path taken from a request to the fixture root: it refuses any
// ".." segment or NUL byte, cleans the path as rooted, and accepts it only when filepath.Rel keeps
// it inside the root. The returned path is the root joined with that relative path.
func (s *Server) under(rel string) (string, bool) {
	if strings.Contains(rel, "..") || strings.ContainsRune(rel, 0) {
		return "", false
	}
	clean := filepath.Clean("/" + rel)
	inside, err := filepath.Rel(s.root, filepath.Join(s.root, filepath.FromSlash(clean)))
	if err != nil || !filepath.IsLocal(inside) && inside != "." {
		return "", false
	}
	return filepath.Join(s.root, inside), true
}

func (s *Server) repoDir(repository string) (string, bool) {
	dir, ok := s.under(repository)
	if !ok {
		return "", false
	}
	info, err := os.Stat(dir)
	return dir, err == nil && info.IsDir()
}

func (s *Server) repos(w http.ResponseWriter, r *http.Request, org string) {
	type repo struct {
		Name          string `json:"name"`
		FullName      string `json:"full_name"`
		Archived      bool   `json:"archived"`
		DefaultBranch string `json:"default_branch"`
	}
	out := []repo{}
	if r.URL.Query().Get("page") == "1" || r.URL.Query().Get("page") == "" {
		dir, ok := s.under(org)
		var entries []os.DirEntry
		if ok {
			entries, _ = os.ReadDir(dir)
		}
		for _, e := range entries {
			if e.IsDir() {
				out = append(out, repo{Name: e.Name(), FullName: org + "/" + e.Name(), DefaultBranch: "develop"})
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) commit(w http.ResponseWriter, r *http.Request, repository string) {
	if _, ok := s.repoDir(repository); !ok {
		http.NotFound(w, r)
		return
	}
	sha := Commit(repository)
	etag := `"` + sha + `"`
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("ETag", etag)
	_, _ = w.Write([]byte(sha)) //nolint:gosec // G705: a hex digest, never rendered as HTML
}

func (s *Server) contents(w http.ResponseWriter, repository, path string) {
	target, ok := s.under(repository + "/" + path)
	if _, isRepo := s.repoDir(repository); !ok || !isRepo {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	type entry struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	out := []entry{}
	for _, e := range entries {
		t := "file"
		if e.IsDir() {
			t = "dir"
		}
		out = append(out, entry{Name: e.Name(), Type: t})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// tree answers the recursive git tree of a repository: every file of its fixture folder.
func (s *Server) tree(w http.ResponseWriter, r *http.Request, repository string) {
	dir, ok := s.repoDir(repository)
	if !ok {
		http.NotFound(w, r)
		return
	}
	type entry struct {
		Path string `json:"path"`
		Type string `json:"type"`
	}
	out := struct {
		Tree []entry `json:"tree"`
	}{Tree: []entry{}}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error { //nolint:gosec // G703: dir is confined by under
		if err == nil && p != dir {
			rel, _ := filepath.Rel(dir, p)
			t := "blob"
			if d.IsDir() {
				t = "tree"
			}
			out.Tree = append(out.Tree, entry{Path: filepath.ToSlash(rel), Type: t})
		}
		return err
	})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *Server) raw(w http.ResponseWriter, repository, path string) {
	target, ok := s.under(repository + "/" + path)
	if _, isRepo := s.repoDir(repository); !ok || !isRepo {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	body, err := os.ReadFile(target) //nolint:gosec // G304: confined to the fixture root by under
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	_, _ = w.Write(body) //nolint:gosec // G705: fixture bytes, never rendered as HTML
}

func (s *Server) tarball(w http.ResponseWriter, repository string) {
	dir, ok := s.repoDir(repository)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	body, err := Tarball(dir, strings.ReplaceAll(repository, "/", "-")+"-"+Commit(repository)[:7])
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-gzip")
	_, _ = w.Write(body) //nolint:gosec // G705: a gzip tarball of fixtures, never rendered as HTML
}

// Tarball packs dir as a GitHub tarball: tar.gz with one top-level folder named prefix.
func Tarball(dir, prefix string) ([]byte, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error { //nolint:gosec // G703: dir is confined by under
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		body, err := os.ReadFile(f) //nolint:gosec // test fixture tree
		if err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(dir, f)
		h := &tar.Header{Name: prefix + "/" + filepath.ToSlash(rel), Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(body); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
