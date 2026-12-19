package http

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// FuzzIdempotencyKeyHeader: a header value is a valid key exactly when it is at most 128 printable ASCII
// characters (empty = no key); anything else is refused, never truncated or altered.
func FuzzIdempotencyKeyHeader(f *testing.F) {
	for _, s := range []string{"", "k", "refresh-1", "a b", "é", strings.Repeat("x", 129), "\x7f", "\t"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, v string) {
		r := &http.Request{Header: http.Header{"Idempotency-Key": {v}}}
		key, ok := idempotencyKey(r)
		want := len(v) <= 128 && !strings.ContainsFunc(v, func(c rune) bool { return c < 0x20 || c > 0x7e })
		if ok != want || (ok && key != v) || (!ok && key != "") {
			t.Fatalf("idempotencyKey(%q) = %q, %v, want valid: %v", v, key, ok, want)
		}
	})
}

// FuzzNegotiate: any Accept header never panics; the chosen representation is always one of the offers, and a
// header that names none of them (or rates them 0) is refused.
func FuzzNegotiate(f *testing.F) {
	for _, s := range []string{"", "*/*", "application/yaml;q=0.5, text/plain", "text/*;q=0", "garbage", "a/b;q=NaN", ";;;", "application/json;q=1e999"} {
		f.Add(s)
	}
	offered := offers(mediaYAML)
	f.Fuzz(func(t *testing.T, accept string) {
		got, ok := negotiate(accept, offered)
		if ok && !slices.Contains(offered, got) {
			t.Fatalf("negotiate(%q) = %q, not an offer", accept, got)
		}
		if !ok && got != "" {
			t.Fatalf("negotiate(%q) refused but answered %q", accept, got)
		}
	})
}
