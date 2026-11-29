package snapshot

import (
	"errors"
	"strings"
	"time"
	"unicode"
)

// ErrInvalidInitiator is an initiator name or channel that is too long or holds a control character.
var ErrInvalidInitiator = errors.New("snapshot: initiated_by must be 1-128 printable characters")

// Initiator attributes an import request to the agent that asked for it (Agentic Standard v2,
// initiated_by): Name is the agent (or person) the caller says it acts for, Via the surface it came
// through ("mcp"). The zero value is "not attributed": REST requests, the schedule and the boot import
// never stamp one.
type Initiator struct {
	Name string `json:"name"`
	Via  string `json:"via"`
}

// Channels an initiator can come through.
const (
	// ViaMCP is a request_snapshot_refresh call on the MCP server (ADR 0007).
	ViaMCP = "mcp"
)

// IsZero reports whether the request is not attributed.
func (i Initiator) IsZero() bool { return i.Name == "" && i.Via == "" }

// NewInitiator validates an attribution: an empty name is "not attributed" (the zero value); a name
// must otherwise be at most 128 characters without a control character, and so must via.
func NewInitiator(name, via string) (Initiator, error) {
	name, via = strings.TrimSpace(name), strings.TrimSpace(via)
	if name == "" {
		return Initiator{}, nil
	}
	for _, v := range []string{name, via} {
		if len(v) > 128 || strings.ContainsFunc(v, unicode.IsControl) {
			return Initiator{}, ErrInvalidInitiator
		}
	}
	return Initiator{Name: name, Via: via}, nil
}

// RequestBy creates a pending snapshot attributed to an initiator (Request with the zero Initiator
// is the unattributed request).
func RequestBy(id string, now time.Time, idempotencyKey string, by Initiator) (*Snapshot, error) {
	s, err := Request(id, now, idempotencyKey)
	if err != nil {
		return nil, err
	}
	s.initiatedBy = by
	return s, nil
}

// InitiatedBy is who the request is attributed to (zero when nobody).
func (s *Snapshot) InitiatedBy() Initiator { return s.initiatedBy }
