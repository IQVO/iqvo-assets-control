package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func shortRawBackoff(t *testing.T) {
	t.Helper()
	prev := rawBackoff
	rawBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { rawBackoff = prev })
}

// flakyRaw answers 404 the first misses times a path is asked, then its bytes.
func flakyRaw(misses int) *httptest.Server {
	var mu sync.Mutex
	seen := map[string]int{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.URL.Path]++
		n := seen[r.URL.Path]
		mu.Unlock()
		if n <= misses {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte("bytes of " + r.URL.Path))
	}))
}

// TestRawRereadsAFileTheHostAnswers404: a 404 for a file is not final, the host's cache answers
// it for a while for files a tree just listed.
func TestRawRereadsAFileTheHostAnswers404(t *testing.T) {
	shortRawBackoff(t)
	srv := flakyRaw(2)
	defer srv.Close()
	c := New(Config{RawBaseURL: srv.URL})
	body, err := c.raw(context.Background(), "IQVO/alpha", "c0", "charts/alpha/Chart.yaml")
	if err != nil || string(body) != "bytes of /IQVO/alpha/c0/charts/alpha/Chart.yaml" {
		t.Fatalf("body = %q, err = %v", body, err)
	}
	missing := flakyRaw(1 << 30)
	defer missing.Close()
	c = New(Config{RawBaseURL: missing.URL})
	_, err = c.raw(context.Background(), "IQVO/alpha", "c0", "nope.yaml")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound once the re-reads are spent", err)
	}
}

// TestRawReadStopsWhenTheCallerGivesUp: a cancelled read is not retried.
func TestRawReadStopsWhenTheCallerGivesUp(t *testing.T) {
	shortRawBackoff(t)
	rawBackoff = []time.Duration{time.Hour, time.Hour}
	srv := flakyRaw(1 << 30)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	c := New(Config{RawBaseURL: srv.URL})
	if _, err := c.raw(ctx, "IQVO/alpha", "c0", "nope.yaml"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
