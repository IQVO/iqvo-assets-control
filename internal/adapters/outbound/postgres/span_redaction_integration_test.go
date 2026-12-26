//go:build integration

package postgres_test

import (
	"fmt"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// Postgres error texts quote values; query spans must not carry them.
func TestQuerySpansNeverCarryErrorText(t *testing.T) {
	url := pgtest.URL(t)
	rec := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	pool, err := postgres.NewPool(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	c, parent := otel.Tracer("test").Start(ctx, "parent")
	var n int
	err = pool.QueryRow(c, "SELECT CAST($1::text AS int)", "s3cret").Scan(&n)
	parent.End()
	if err == nil || !strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("want a quoting Postgres error, got %v", err)
	}

	keptState := false
	for _, s := range rec.Ended() {
		out := s.Status().Description + fmt.Sprint(s.Attributes())
		for _, ev := range s.Events() {
			out += fmt.Sprint(ev.Attributes)
		}
		if strings.Contains(out, "s3cret") {
			t.Errorf("span %s carries the value: %s", s.Name(), out)
		}
		keptState = keptState || strings.Contains(out, "22P02")
	}
	if !keptState {
		t.Error("the failed query span lost the SQLSTATE")
	}
}
