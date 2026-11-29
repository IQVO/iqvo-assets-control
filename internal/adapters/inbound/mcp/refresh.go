package mcp

import (
	"context"
	"errors"
	"net/url"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/snapshot"
)

// Refresher is the ONE write this surface has (ADR 0007, superseding ADR 0005's "read-only"):
// queueing an import, through the SAME use case as POST /v1/snapshots (*usecases.SnapshotRequester).
// Pushing a System Assets bundle stays REST-only.
type Refresher interface {
	RequestImportInitiatedBy(ctx context.Context, idempotencyKey string, by snapshot.Initiator) (usecases.SnapshotView, bool, error)
}

type refreshInput struct {
	IdempotencyKey string `json:"idempotency_key" jsonschema:"a key you choose for this request (1-128 printable ASCII characters): calling again with the same key answers the same snapshot instead of queueing another import"`
	InitiatedBy    string `json:"initiated_by,omitempty" jsonschema:"optional: the agent or person you act for (recorded on the snapshot request as initiatedBy, via mcp), e.g. agent:ops-agent"`
}

// refreshPayload answers request_snapshot_refresh.
type refreshPayload struct {
	Snapshot usecases.SnapshotView `json:"snapshot"`
	// Replayed is true when the key was already used: the answer is that earlier request.
	Replayed bool `json:"replayed"`
	// Location is the REST resource of the snapshot (poll its status there or with get_resource).
	Location string `json:"location"`
}

// registerRefreshTool adds request_snapshot_refresh: authority L3 (it changes state; the caller is
// accountable), not destructive (it only queues an import, which never changes a completed
// snapshot), idempotent through its key.
func (d Deps) registerRefreshTool(server *mcp.Server) {
	closedWorld, notDestructive := false, false
	addTool(server, &mcp.Tool{Name: "request_snapshot_refresh",
		Description: "Request a fresh import of every source (the ecosystem catalog, each repository's System Assets bundle " +
			"and contracts/pinned.json), exactly what POST /v1/snapshots does. Answers the pending snapshot; when an import " +
			"is already pending or running it answers that one instead of queueing another, and a repeated idempotency_key " +
			"answers the same snapshot (replayed). The import runs in the API's worker within seconds and takes about a " +
			"minute: poll get_resource(collection = snapshots, id). This WRITES (authority L3): it queues an import, " +
			"it never changes or deletes a completed snapshot.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &notDestructive, IdempotentHint: true,
			OpenWorldHint: &closedWorld},
		Meta: authorityMeta(authorityL3)}, d.requestSnapshotRefresh)
}

// validKey is REST's Idempotency-Key rule: 1-128 printable ASCII characters.
func validKey(k string) error {
	if k == "" {
		return invalid("idempotency_key", "is required")
	}
	if len(k) > 128 {
		return invalid("idempotency_key", "is longer than 128 characters")
	}
	for _, c := range k {
		if c < 0x20 || c > 0x7e {
			return invalid("idempotency_key", "must be printable ASCII")
		}
	}
	return nil
}

func (d Deps) requestSnapshotRefresh(ctx context.Context, in refreshInput) (refreshPayload, error) {
	if err := validKey(in.IdempotencyKey); err != nil {
		return refreshPayload{}, err
	}
	by, err := snapshot.NewInitiator(in.InitiatedBy, snapshot.ViaMCP)
	if errors.Is(err, snapshot.ErrInvalidInitiator) {
		return refreshPayload{}, invalid("initiated_by", "must be at most 128 characters without a control character")
	}
	if d.Refresh == nil {
		return refreshPayload{}, toolError(slugInternal, "this server was started without the import queue")
	}
	v, replayed, err := d.Refresh.RequestImportInitiatedBy(ctx, in.IdempotencyKey, by)
	if err != nil {
		return refreshPayload{}, mapError(ctx, err)
	}
	return refreshPayload{Snapshot: v, Replayed: replayed, Location: "/v1/snapshots/" + url.PathEscape(v.ID)}, nil
}
