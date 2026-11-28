// Package system holds the runtime clock and id generator.
package system

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// Clock is the wall clock. It implements ports.Clock.
type Clock struct{}

// Now is the current UTC time, truncated to microseconds (PostgreSQL's resolution).
func (Clock) Now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// IDs mints time-ordered snapshot ids: `<UTC yyyymmddThhmmssZ>-<8 random hex>`. It implements
// ports.IDs.
type IDs struct{}

// NewID returns a new id.
func (IDs) NewID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(b[:])
}
