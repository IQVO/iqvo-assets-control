package errdesc

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSafeNeverQuotesAYAMLValue(t *testing.T) {
	var n struct{ A int }
	err := yaml.Unmarshal([]byte("a: s3cret"), &n)
	got := Safe(fmt.Errorf("decode: %w", err))
	if err == nil || strings.Contains(got, "s3cret") || !strings.HasPrefix(got, "decode: invalid YAML") {
		t.Fatalf("Safe = %q (cause %v)", got, err)
	}
}
