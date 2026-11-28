//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

func getJSON(t *testing.T, url string, out any) int {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

// TestTheBinaryImportsTheFixtureFleet boots cmd/api against a testcontainers PostgreSQL and the
// fake GitHub: the worker runs the first periodic import on its own, the REST API answers it, and
// a cancelled context shuts both down.
func TestTheBinaryImportsTheFixtureFleet(t *testing.T) {
	fake := fakegithub.New(fakegithub.Dir())
	defer fake.Close()
	addr := freeAddr(t)
	env := map[string]string{"DATABASE_URL": pgtest.URL(t), "HTTP_ADDR": addr, "GITHUB_API_URL": fake.URL,
		"GITHUB_RAW_URL": fake.RawURL(), "IMPORT_INTERVAL": "1h", "IMPORT_POLL_INTERVAL": "100ms", "SNAPSHOT_RETENTION": "3"}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), func(k string) string { return env[k] })
	}()
	base := "http://" + addr
	deadline := time.Now().Add(60 * time.Second)
	var list struct {
		Items []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Stats  *struct {
				Applications int `json:"applications"`
				EventTypes   int `json:"eventTypes"`
			} `json:"stats"`
		} `json:"items"`
	}
	for time.Now().Before(deadline) {
		if getJSON(t, base+"/v1/snapshots", &list) == http.StatusOK && len(list.Items) > 0 && list.Items[0].Status == "completed" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if len(list.Items) != 1 || list.Items[0].Status != "completed" || list.Items[0].Stats.Applications < 40 || list.Items[0].Stats.EventTypes == 0 {
		t.Fatalf("snapshots = %+v", list)
	}
	if code := getJSON(t, base+"/readyz", nil); code != http.StatusOK {
		t.Fatalf("readyz = %d", code)
	}
	var app map[string]any
	if code := getJSON(t, base+"/v1/applications/warehouse-planning", &app); code != http.StatusOK ||
		fmt.Sprint(app["standard"]) != "map[bundleVersion:2.0.5 level:bundle]" {
		t.Fatalf("warehouse-planning = %d %v", code, app["standard"])
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shutdown = %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("no graceful shutdown")
	}
}

func TestTheBinaryRefusesToBootWithoutADatabase(t *testing.T) {
	err := run(context.Background(), slog.New(slog.NewTextHandler(io.Discard, nil)), func(string) string { return "" })
	if err == nil {
		t.Fatal("booted without DATABASE_URL")
	}
}
