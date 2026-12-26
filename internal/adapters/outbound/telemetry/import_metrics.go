package telemetry

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"

	"github.com/IQVO/iqvo-assets-control/internal/application/ports"
)

// scopeName scopes this service's own instruments and spans.
const scopeName = "github.com/IQVO/iqvo-assets-control"

const (
	importsCounterName = "assets_control.snapshot.imports"
	pushesCounterName  = "assets_control.bundle.pushes"
	importSpanName     = "snapshot.import"
)

// ImportObserver implements ports.ImportObserver on the global providers (no-ops until Setup).
type ImportObserver struct {
	imports, pushes metric.Int64Counter
}

var _ ports.ImportObserver = (*ImportObserver)(nil)

// NewImportObserver registers the business counters; it fails only on an invalid instrument name.
func NewImportObserver() (*ImportObserver, error) {
	meter := otel.Meter(scopeName)
	imports, err := meter.Int64Counter(importsCounterName,
		metric.WithDescription("Snapshot imports by outcome and, when failed, reason."), metric.WithUnit("{import}"))
	if err != nil {
		return nil, err
	}
	pushes, err := meter.Int64Counter(pushesCounterName,
		metric.WithDescription("Pushed system bundles by outcome and, when not accepted, reason."), metric.WithUnit("{bundle}"))
	if err != nil {
		return nil, err
	}
	return &ImportObserver{imports: imports, pushes: pushes}, nil
}

// ImportStarted starts the span of one import run, the parent of its GitHub and database spans.
func (o *ImportObserver) ImportStarted(ctx context.Context) (context.Context, func(string, string, error)) {
	ctx, span := otel.Tracer(scopeName).Start(ctx, importSpanName)
	return ctx, func(outcome, reason string, err error) {
		if err != nil {
			span.RecordError(errors.New(reason)) // the cause's text quotes values
			span.SetStatus(codes.Error, reason)
		}
		o.imports.Add(ctx, 1, attrs(outcome, reason))
		span.End()
	}
}

// ImportsAbandoned counts imports failed because their worker stopped.
func (o *ImportObserver) ImportsAbandoned(ctx context.Context, n int) {
	if n > 0 {
		o.imports.Add(ctx, int64(n), attrs("failed", "abandoned"))
	}
}

// BundlePushed counts one pushed bundle.
func (o *ImportObserver) BundlePushed(ctx context.Context, outcome, reason string) {
	o.pushes.Add(ctx, 1, attrs(outcome, reason))
}

func attrs(outcome, reason string) metric.AddOption {
	kv := []attribute.KeyValue{attribute.String("outcome", outcome)}
	if reason != "" {
		kv = append(kv, attribute.String("reason", reason))
	}
	return metric.WithAttributes(kv...)
}
