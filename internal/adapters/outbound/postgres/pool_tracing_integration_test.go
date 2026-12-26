//go:build integration

package postgres_test

import (
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/postgres"
	"github.com/IQVO/iqvo-assets-control/internal/testkit/pgtest"
)

// Both pools are traced under the caller's span, and no bound value reaches a span.
func TestPoolsTraceQueriesWithoutArgumentValues(t *testing.T) {
	url := pgtest.URL(t)
	rec := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	for name, open := range map[string]func() error{
		"read-write": func() error {
			pool, err := postgres.NewPool(ctx, url)
			if err != nil {
				return err
			}
			defer pool.Close()
			c, parent := tp.Tracer("test").Start(ctx, "parent")
			defer parent.End()
			var v string
			return pool.QueryRow(c, "SELECT $1::text", "secret-value").Scan(&v)
		},
		"read-only": func() error {
			pool, err := postgres.NewReadOnlyPool(ctx, url)
			if err != nil {
				return err
			}
			defer closeWithin(t, pool.Close)
			c, parent := tp.Tracer("test").Start(ctx, "parent")
			defer parent.End()
			_, err = postgres.NewSnapshots(pool).LatestCompleted(c)
			return err
		},
	} {
		before := len(rec.Ended())
		if err := open(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		spans := rec.Ended()[before:]
		if len(spans) < 2 {
			t.Fatalf("%s: %d spans, want the query under its parent", name, len(spans))
		}
		for _, s := range spans {
			for _, kv := range s.Attributes() {
				if strings.Contains(kv.Value.String(), "secret-value") {
					t.Fatalf("%s: bound value in span attribute %s", name, kv.Key)
				}
			}
		}
	}
}
