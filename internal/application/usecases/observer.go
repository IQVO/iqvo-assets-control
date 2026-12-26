package usecases

import "context"

// The outcomes and reasons of the business counters (ports.ImportObserver).
const (
	outcomeCompleted = "completed"
	outcomeFailed    = "failed"
	outcomeStored    = "stored"
	outcomeUnchanged = "unchanged"
	outcomeReplayed  = "replayed"
	outcomeRejected  = "rejected"

	reasonFetch         = "fetch"
	reasonPersist       = "persist"
	reasonPrune         = "prune"
	reasonInvalidBundle = "invalid-bundle"
	reasonKeyReused     = "idempotency-key-reused"
	reasonVersionExists = "bundle-version-exists"
	reasonStore         = "store"
)

// noObserver is the ImportObserver of a service built without telemetry.
type noObserver struct{}

func (noObserver) ImportStarted(ctx context.Context) (context.Context, func(string, string, error)) {
	return ctx, func(string, string, error) {}
}
func (noObserver) ImportsAbandoned(context.Context, int)        {}
func (noObserver) BundlePushed(context.Context, string, string) {}
