//go:build integration

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// get performs a GET with optional headers and answers the status, headers and body.
func get(t *testing.T, url string, header map[string]string) (int, http.Header, []byte) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, body
}

// TestTheBinaryServesTheResourceModel boots cmd/api on a testcontainers PostgreSQL and checks the
// ADR 0006 surface over the real stack: paging with a next Link, ETag + 304, immutable caching of a
// pinned read, a sub-collection, a successor and the deprecation headers of its predecessor.
func TestTheBinaryServesTheResourceModel(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	addr := freeAddr(t)
	env := map[string]string{"DATABASE_URL": pgtest.URL(t), "HTTP_ADDR": addr, "GITHUB_API_URL": fake.URL,
		"GITHUB_RAW_URL": fake.RawURL(), "IMPORT_INTERVAL": "1h", "IMPORT_POLL_INTERVAL": "100ms"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), func(k string) string { return env[k] })
	}()
	base := "http://" + addr
	var snapID string
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline) && snapID == ""; time.Sleep(200 * time.Millisecond) {
		var list struct {
			Items []struct{ ID, Status string } `json:"items"`
		}
		if getJSON(t, base+"/v1/snapshots", &list) == http.StatusOK && len(list.Items) > 0 && list.Items[0].Status == "completed" {
			snapID = list.Items[0].ID
		}
	}
	if snapID == "" {
		t.Fatal("no completed import")
	}

	status, h, body := get(t, base+"/v1/messages?limit=5", nil)
	var page struct {
		Items      []map[string]any      `json:"items"`
		NextCursor string                `json:"nextCursor"`
		Page       struct{ Next string } `json:"page"`
	}
	_ = json.Unmarshal(body, &page)
	if status != http.StatusOK || len(page.Items) != 5 || page.NextCursor == "" || !strings.Contains(page.Page.Next, "snapshot="+snapID) ||
		h.Get("Link") != "<"+page.Page.Next+`>; rel="next"` || page.Items[0]["self"] == nil {
		t.Fatalf("page = %d %v %s", status, h, body)
	}
	if status, _, _ = get(t, base+page.Page.Next, nil); status != http.StatusOK {
		t.Fatalf("next page = %d", status)
	}

	_, h, _ = get(t, base+"/v1/systems/warehouse-planning?snapshot="+snapID, nil)
	if h.Get("Cache-Control") != "public, max-age=31536000, immutable" || h.Get("ETag") == "" {
		t.Fatalf("pinned headers = %v", h)
	}
	if status, _, body = get(t, base+"/v1/systems/warehouse-planning", map[string]string{"If-None-Match": h.Get("ETag")}); status != http.StatusNotModified || len(body) != 0 {
		t.Fatalf("revalidation = %d %q", status, body)
	}

	if status, _, body = get(t, base+"/v1/systems/warehouse-planning/services", nil); status != http.StatusOK || !strings.Contains(string(body), `"self":"/v1/services/`) {
		t.Fatalf("services = %d %s", status, body)
	}
	_, _, successor := get(t, base+"/v1/systems/warehouse-planning/context-map", nil)
	status, h, old := get(t, base+"/v1/context-map?system=warehouse-planning", map[string]string{"X-Forwarded-Prefix": "/api/iqvo-assets-control"})
	if status != http.StatusOK || string(old) != string(successor) || h.Get("Deprecation") != "@1795910400" ||
		h.Get("Sunset") != "Tue, 01 Jun 2027 00:00:00 GMT" ||
		h.Get("Link") != `</api/iqvo-assets-control/v1/systems/warehouse-planning/context-map>; rel="successor-version"` {
		t.Fatalf("deprecated context map = %d %v", status, h)
	}
	if status, _, body = get(t, base+"/v1/systems?scope=bogus", nil); status != http.StatusBadRequest || !strings.Contains(string(body), `"parameter":"scope"`) {
		t.Fatalf("strict 400 = %d %s", status, body)
	}
}
