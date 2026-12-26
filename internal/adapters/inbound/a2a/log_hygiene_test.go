package a2a

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

// lhForged is a request-derived value that tries to start a forged log line.
const lhForged = "x-1\r\nlevel=INFO msg=forged"

// lhRecorder keeps the string form of every attribute value of every record.
type lhRecorder struct{ values *[]string }

func (h lhRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (h lhRecorder) WithAttrs([]slog.Attr) slog.Handler       { return h }
func (h lhRecorder) WithGroup(string) slog.Handler            { return h }
func (h lhRecorder) Handle(_ context.Context, r slog.Record) error {
	r.Attrs(func(a slog.Attr) bool {
		*h.values = append(*h.values, a.Value.String())
		return true
	})
	return nil
}

// An unexpected use-case error on a request path can carry request text; it must be logged on one line.
func TestLogHygiene_A2AUnexpectedErrorIsLoggedOnOneLine(t *testing.T) {
	var values []string
	prev := slog.Default()
	slog.SetDefault(slog.New(lhRecorder{values: &values}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	_ = problemFromUseCase(context.Background(), errors.New(lhForged))
	if len(values) == 0 {
		t.Fatal("an unexpected A2A skill error logged nothing")
	}
	for _, v := range values {
		if strings.ContainsAny(v, "\r\n") {
			t.Fatalf("logged attribute %q holds a line break", v)
		}
	}
}
