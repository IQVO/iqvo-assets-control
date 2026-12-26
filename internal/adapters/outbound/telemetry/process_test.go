package telemetry_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/telemetry"
)

func TestLogLevel(t *testing.T) {
	for in, want := range map[string]slog.Level{"debug": slog.LevelDebug, "WARN": slog.LevelWarn, "error": slog.LevelError,
		"": slog.LevelInfo, "loud": slog.LevelInfo} {
		if got := telemetry.LogLevel(in); got != want {
			t.Errorf("LogLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestFlushBoundsAndSwallowsTheShutdown(t *testing.T) {
	called := false
	telemetry.Flush(func(ctx context.Context) error {
		_, called = ctx.Deadline()
		return errors.New("no collector")
	})
	if !called {
		t.Fatal("shutdown was not called with a deadline")
	}
}
