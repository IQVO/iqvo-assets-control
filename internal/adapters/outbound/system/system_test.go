package system_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/IQVO/iqvo-assets-control/internal/adapters/outbound/system"
)

func TestClockAndIDs(t *testing.T) {
	now := system.Clock{}.Now()
	if now.Location() != time.UTC || now.Nanosecond()%1000 != 0 || time.Since(now) > time.Minute {
		t.Fatalf("now = %v", now)
	}
	a, b := system.IDs{}.NewID(), system.IDs{}.NewID()
	if a == b || !regexp.MustCompile(`^\d{8}T\d{6}Z-[0-9a-f]{8}$`).MatchString(a) {
		t.Fatalf("ids = %s %s", a, b)
	}
}
