package telemetry_test

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/telemetry"
)

func TestImportObserverRecordsSpanAndCounters(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	prevTP, prevMP := otel.GetTracerProvider(), otel.GetMeterProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetTracerProvider(prevTP); otel.SetMeterProvider(prevMP) })

	o, err := telemetry.NewImportObserver()
	if err != nil {
		t.Fatal(err)
	}
	_, done := o.ImportStarted(context.Background())
	done("failed", "fetch", errors.New("boom"))
	o.ImportsAbandoned(context.Background(), 2)
	o.ImportsAbandoned(context.Background(), 0)
	o.BundlePushed(context.Background(), "stored", "")

	spans := rec.Ended()
	if len(spans) != 1 || spans[0].Name() != "snapshot.import" || spans[0].Status().Code != codes.Error || len(spans[0].Events()) != 1 {
		t.Fatalf("spans = %+v", spans)
	}
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, p := range sum.DataPoints {
				outcome, _ := p.Attributes.Value("outcome")
				reason, _ := p.Attributes.Value("reason")
				got[m.Name+" "+outcome.AsString()+" "+reason.AsString()] = p.Value
			}
		}
	}
	want := map[string]int64{"assets_control.snapshot.imports failed fetch": 1,
		"assets_control.snapshot.imports failed abandoned": 2, "assets_control.bundle.pushes stored ": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q = %d, want %d (all %v)", k, got[k], v, got)
		}
	}
}
