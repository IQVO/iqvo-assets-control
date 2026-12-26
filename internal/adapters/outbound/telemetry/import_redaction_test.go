package telemetry_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/telemetry"
)

// An import fails on Postgres or document decode errors, whose texts quote values.
func TestImportSpanNeverCarriesErrorText(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	o, err := telemetry.NewImportObserver()
	if err != nil {
		t.Fatal(err)
	}
	_, done := o.ImportStarted(context.Background())
	done("failed", "persist", errors.New(`invalid input syntax: "s3cret"`))

	span := rec.Ended()[0]
	out := span.Status().Description
	for _, ev := range span.Events() {
		out += fmt.Sprint(ev.Attributes)
	}
	if strings.Contains(out, "s3cret") {
		t.Errorf("error text on the span: %s", out)
	}
}
