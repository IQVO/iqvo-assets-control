package mcp

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// systemReads answers get_system: "p" exists, anything else is not found. Every other read is
// unused here (the embedded nil interface).
type systemReads struct{ Reads }

func (systemReads) GetSystem(_ context.Context, _, id string) (fleet.System, error) {
	if id != "p" {
		return fleet.System{}, &usecases.NotFoundError{Resource: "system", ID: id}
	}
	return fleet.System{ID: "p", Name: "P"}, nil
}

func session(t *testing.T, d Deps) *mcp.ClientSession {
	t.Helper()
	st, ct := mcp.NewInMemoryTransports()
	if _, err := NewServer(d).Connect(context.Background(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// recordSpans installs a span recorder as the global tracer provider for one test.
func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return sr
}

func spanAttrs(s sdktrace.ReadOnlySpan) map[attribute.Key]string {
	out := map[attribute.Key]string{}
	for _, kv := range s.Attributes() {
		out[kv.Key] = kv.Value.String()
	}
	return out
}

// Every tool call is one "mcp.tool <name>" span carrying the GenAI operation and the tool's
// authority; a failed call records the error and marks the span Error with the slug only (the raw
// input never lands in a trace's status).
func TestEveryToolCallIsOneSpanWithTheAuthority(t *testing.T) {
	sr := recordSpans(t)
	cs := session(t, Deps{Reads: systemReads{}, Version: "1"})
	for _, id := range []string{"p", "secret-id-9"} {
		if _, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_system", Arguments: map[string]any{"id": id}}); err != nil {
			t.Fatal(err)
		}
	}
	var tools []sdktrace.ReadOnlySpan
	for _, s := range sr.Ended() {
		if s.Name() == "mcp.tool get_system" {
			tools = append(tools, s)
		}
	}
	if len(tools) != 2 {
		t.Fatalf("tool spans = %d, want 2", len(tools))
	}
	assertToolSpans(t, tools)
}

// assertToolSpans checks the attributes of both spans, the success and the failure.
func assertToolSpans(t *testing.T, tools []sdktrace.ReadOnlySpan) {
	t.Helper()
	for _, s := range tools {
		a := spanAttrs(s)
		if a["gen_ai.operation.name"] != "execute_tool" || a["gen_ai.tool.name"] != "get_system" || a["warehouse.authority"] != "L1" {
			t.Errorf("attributes = %v", a)
		}
	}
	if tools[0].Status().Code != codes.Unset || len(tools[0].Events()) != 0 {
		t.Errorf("the successful call = %+v %v", tools[0].Status(), tools[0].Events())
	}
	if tools[1].Status().Code != codes.Error || tools[1].Status().Description != "system-not-found" ||
		len(tools[1].Events()) != 1 || tools[1].Events()[0].Name != "exception" {
		t.Errorf("the failed call = %+v %v", tools[1].Status(), tools[1].Events())
	}
}

func TestSlugForEveryReadError(t *testing.T) {
	for _, c := range []struct {
		err  error
		slug string
	}{
		{usecases.ErrSnapshotNotFound, "snapshot-not-found"},
		{usecases.ErrSnapshotNotCompleted, "snapshot-not-completed"},
		{&usecases.NotFoundError{Resource: "focus resource", ID: "x"}, "focus-resource-not-found"},
		{&usecases.InvalidParameterError{Name: "depth", Reason: "bad"}, "invalid-parameter"},
	} {
		if got, ok := slugFor(c.err); !ok || got != c.slug {
			t.Errorf("slugFor(%v) = %q %v, want %q", c.err, got, ok, c.slug)
		}
	}
	if _, ok := slugFor(context.Canceled); ok {
		t.Error("an untyped error has no slug")
	}
	if got := mapError(context.Background(), usecases.ErrSnapshotNotCompleted).Error(); got != "snapshot-not-completed: snapshot is not completed" {
		t.Errorf("mapError = %q", got)
	}
}
