package telemetry

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// flushTimeout bounds the final export; the chart's grace period covers it.
const flushTimeout = 5 * time.Second

// LogLevel maps LOG_LEVEL (debug, info, warn, error) to a slog level; anything else is info.
func LogLevel(v string) slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(strings.TrimSpace(v))); err != nil {
		return slog.LevelInfo
	}
	return l
}

// Flush runs the shutdown func Setup returned, within flushTimeout. A failed flush (no
// Collector) is logged at Debug: it never turns a clean shutdown into an error.
func Flush(shutdown func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		slog.Debug("flush telemetry", "error", err)
	}
}
