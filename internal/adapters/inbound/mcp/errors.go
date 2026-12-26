package mcp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/IQVO/iqvo-assets-control/internal/application/errdesc"
	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
)

// Slugs a read can fail with: the SAME codes the REST adapter puts in its problem `code`
// (internal/adapters/inbound/http/server.go), so a client sees one error vocabulary over both
// surfaces. A missing resource is "<resource>-not-found" (system-not-found, message-not-found, ...).
const (
	slugSnapshotNotFound     = "snapshot-not-found"
	slugSnapshotNotCompleted = "snapshot-not-completed"
	slugInvalidParameter     = "invalid-parameter"
	slugInternal             = "internal-error"
)

// toolError builds "<slug>: <detail>". Returned from a handler it becomes an isError tool result,
// never a transport failure.
func toolError(slug, detail string) error {
	return fmt.Errorf("%s: %s", slug, detail)
}

// invalid is the tool error of a malformed argument.
func invalid(name, reason string) error {
	return toolError(slugInvalidParameter, name+": "+reason)
}

// slugFor returns the REST code of a use-case error; ok is false for an untyped error.
func slugFor(err error) (string, bool) {
	var nf *usecases.NotFoundError
	var ip *usecases.InvalidParameterError
	switch {
	case errors.Is(err, usecases.ErrSnapshotNotFound):
		return slugSnapshotNotFound, true
	case errors.Is(err, usecases.ErrSnapshotNotCompleted):
		return slugSnapshotNotCompleted, true
	case errors.As(err, &nf):
		return strings.ReplaceAll(nf.Resource, " ", "-") + "-not-found", true
	case errors.As(err, &ip):
		return slugInvalidParameter, true
	}
	return "", false
}

// mapError turns a use-case or repository error into the tool error the model sees. Typed errors
// keep their slug and message; anything else is logged and reported generically, so
// infrastructure details (DSNs, SQL) never reach the model.
func mapError(ctx context.Context, err error) error {
	if slug, ok := slugFor(err); ok {
		detail := err.Error()
		if slug == slugSnapshotNotFound {
			detail = "no completed snapshot matches; omit snapshot to read the latest"
		}
		return toolError(slug, detail)
	}
	slog.ErrorContext(ctx, "mcp tool failed with an unexpected error", "error", logReplacer.Replace(errdesc.Safe(err)))
	return toolError(slugInternal, "an unexpected internal error occurred")
}

// logReplacer strips CR and LF from a request-derived value (an error's text) before it is
// logged, so the value cannot start a forged log line (CWE-117, CodeQL go/log-injection).
var logReplacer = strings.NewReplacer("\r", "", "\n", "")
