package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/config"
	inboundmcp "github.com/IQVO/iqvo-assets-control/internal/adapters/inbound/mcp"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/appconfig"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/github"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/memory"
	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/fakegithub"
)

// testVersion is the MCP_SERVER_VERSION the tests serve.
const testVersion = "0.1.0-test"

// world is one completed import of the fakegithub fixture fleet into the memory store, the way
// cmd/api would produce it, and a usecases.Reader over the same store: the seam cmd/mcp wires over
// Postgres. The store is written ONLY here (through the write use cases); the MCP surface has no
// write path.
type world struct {
	reader   *usecases.Reader
	snapshot string
	store    *memory.Store
}

func newWorld(t testing.TB) world {
	t.Helper()
	return newWorldWith(t, nil)
}

// newWorldWith is newWorld over a registry that also carries journeys (ADR 0012).
func newWorldWith(t testing.TB, journeys []landscape.Journey) world {
	t.Helper()
	fake := fakegithub.New(fakegithub.Dir())
	t.Cleanup(fake.Close)
	reg, err := appconfig.Parse(config.Applications)
	if err != nil {
		t.Fatal(err)
	}
	reg = reg.WithJourneys(journeys)
	store := memory.NewStore()
	gh := github.New(github.Config{APIBaseURL: fake.URL, RawBaseURL: fake.RawURL()})
	svc, err := usecases.New(usecases.DefaultConfig(), usecases.Deps{Snapshots: store, Models: store,
		Fetcher: gh, Decisions: gh, Registry: reg,
		Bundles: &memory.Bundles{}, Decoder: github.Decoder{}, Clock: system.Clock{}, IDs: system.IDs{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := svc.RequestImport(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunNextImport(context.Background()); err != nil {
		t.Fatal(err)
	}
	r, err := usecases.NewReader(store, store)
	if err != nil {
		t.Fatal(err)
	}
	return world{reader: r, snapshot: snap.ID, store: store}
}

// emptySnapshots is a store that never completed an import.
type emptySnapshots struct{}

func (emptySnapshots) Get(context.Context, string) (*snapshot.Snapshot, error)     { return nil, nil }
func (emptySnapshots) List(context.Context) ([]*snapshot.Snapshot, error)          { return nil, nil }
func (emptySnapshots) LatestCompleted(context.Context) (*snapshot.Snapshot, error) { return nil, nil }
func (emptySnapshots) PreviousCompleted(context.Context, string) (*snapshot.Snapshot, error) {
	return nil, nil
}
func (emptySnapshots) Load(context.Context, string) (*fleet.Model, error) { return nil, nil }

// connect is an in-memory MCP client session on the real server over reads.
func connect(t testing.TB, reads inboundmcp.Reads) *sdk.ClientSession {
	t.Helper()
	return connectDeps(t, inboundmcp.Deps{Reads: reads, Version: testVersion})
}

// connectDeps is an in-memory MCP client session on the real server over deps.
func connectDeps(t testing.TB, deps inboundmcp.Deps) *sdk.ClientSession {
	t.Helper()
	ctx := context.Background()
	clientTransport, serverTransport := sdk.NewInMemoryTransports()
	serverSession, err := inboundmcp.NewServer(deps).Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// harness is a connected client over a fresh world.
type harness struct {
	t       *testing.T
	session *sdk.ClientSession
	world   world
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	w := newWorld(t)
	return &harness{t: t, session: connect(t, w.reader), world: w}
}

func (h *harness) call(name, args string) *sdk.CallToolResult {
	h.t.Helper()
	res, err := h.session.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
	if err != nil {
		h.t.Fatalf("call %s: %v", name, err)
	}
	return res
}

// structured calls a tool that must succeed and decodes its structured content into out.
func (h *harness) structured(name, args string, out any) {
	h.t.Helper()
	res := h.call(name, args)
	if res.IsError {
		h.t.Fatalf("%s %s errored: %s", name, args, errorText(res))
	}
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, out); err != nil {
		h.t.Fatalf("decode %s: %v", raw, err)
	}
}

// failure calls a tool that must fail and returns its error text.
func (h *harness) failure(name, args string) string {
	h.t.Helper()
	res := h.call(name, args)
	if !res.IsError {
		raw, _ := json.Marshal(res.StructuredContent)
		h.t.Fatalf("%s %s succeeded, want an error: %s", name, args, raw)
	}
	return errorText(res)
}

// errorText is the text of an isError result ("" when the call succeeded).
func errorText(res *sdk.CallToolResult) string {
	if !res.IsError || len(res.Content) == 0 {
		return ""
	}
	if tc, ok := res.Content[0].(*sdk.TextContent); ok {
		return tc.Text
	}
	raw, _ := json.Marshal(res.Content)
	return string(raw)
}
