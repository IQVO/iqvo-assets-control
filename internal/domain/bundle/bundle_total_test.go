package bundle

import (
	"errors"
	"strings"
	"testing"
)

// TestNewTotalSizeBoundary: the files of a bundle may hold exactly MaxTotal bytes; one byte more is refused.
func TestNewTotalSizeBoundary(t *testing.T) {
	files := map[string]string{"application.yaml": "", "system-assets.yaml": ""}
	for i := 0; i < MaxTotal/MaxFileBytes; i++ {
		files[strings.Repeat("t", i+1)] = strings.Repeat("x", MaxFileBytes)
	}
	if _, err := New("a", "1.0.0", files, t0, ""); err != nil {
		t.Fatalf("a bundle of exactly %d bytes was refused: %v", MaxTotal, err)
	}
	files["application.yaml"] = "x"
	if _, err := New("a", "1.0.0", files, t0, ""); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "exceed") {
		t.Fatalf("a bundle of %d bytes: err %v, want the total-size refusal", MaxTotal+1, err)
	}
}
