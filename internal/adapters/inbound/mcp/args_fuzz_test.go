package mcp

import (
	"strings"
	"testing"
	"unicode"
)

// FuzzParseURIs: any URI never panics; an accepted system URI round-trips (prefix + id, no slash, no control
// character), an accepted specification URI too, and the two shapes never overlap.
func FuzzParseURIs(f *testing.F) {
	for _, s := range []string{systemURIPrefix + "alpha", systemURIPrefix + "alpha/specifications/openapi", systemURIPrefix, systemURIPrefix + "a/b", "", systemURIPrefix + "\x00", systemURIPrefix + "a/specifications/"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, uri string) {
		id, ok := parseSystemURI(uri)
		sysID, kind, specOK := parseSpecificationURI(uri)
		if ok && (uri != systemURIPrefix+id || !fuzzURIPartOK(id)) {
			t.Fatalf("parseSystemURI(%q) = %q", uri, id)
		}
		// Each part is its own argument (optionalID per part), so check each part on its own: concatenating
		// them can join two invalid UTF-8 bytes into a control rune neither part holds ("\xc2" + "\x92" is
		// U+0092), which is the regression seed testdata/fuzz/FuzzParseURIs/f501725ee9467e82.
		if specOK && (uri != systemURIPrefix+sysID+specificationURISuffix+kind || !fuzzURIPartOK(sysID) || !fuzzURIPartOK(kind)) {
			t.Fatalf("parseSpecificationURI(%q) = %q, %q", uri, sysID, kind)
		}
		if ok && specOK {
			t.Fatalf("%q is both a system and a specification URI", uri)
		}
	})
}

// fuzzURIPartOK is the oracle for one URI path part: non-empty, no slash, no control character.
func fuzzURIPartOK(part string) bool {
	return part != "" && !strings.Contains(part, "/") && !strings.ContainsFunc(part, unicode.IsControl)
}

// FuzzValidKey: an idempotency key is valid exactly when it is 1-128 printable ASCII characters (the REST
// Idempotency-Key rule), and the error is always an invalid-parameter tool error.
func FuzzValidKey(f *testing.F) {
	for _, s := range []string{"", "k", "refresh-1", "a b", "é", strings.Repeat("x", 129), "\x7f", "\t"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, k string) {
		err := validKey(k)
		want := k != "" && len(k) <= 128 && !strings.ContainsFunc(k, func(r rune) bool { return r < 0x20 || r > 0x7e })
		if (err == nil) != want {
			t.Fatalf("validKey(%q) = %v, want valid: %v", k, err, want)
		}
		if err != nil && !strings.HasPrefix(err.Error(), slugInvalidParameter+": ") {
			t.Fatalf("validKey(%q): %v is not an invalid-parameter tool error", k, err)
		}
	})
}

// FuzzOptionalIDAndCode: bounded, control-free ids and UPPER_SNAKE finding codes are the only ones accepted.
func FuzzOptionalIDAndCode(f *testing.F) {
	for _, s := range []string{"", "alpha", "ORPHAN_EVENT", "orphan", "A\x00", strings.Repeat("A", 65), strings.Repeat("a", 513)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, v string) {
		if err := optionalID("x", v); (err == nil) != (len(v) <= maxArgument && !strings.ContainsFunc(v, unicode.IsControl)) {
			t.Fatalf("optionalID(%q) = %v", v, err)
		}
		okCode := len(v) <= 64 && !strings.ContainsFunc(v, func(r rune) bool { return (r < 'A' || r > 'Z') && r != '_' })
		if err := validCode(v); (err == nil) != okCode {
			t.Fatalf("validCode(%q) = %v", v, err)
		}
	})
}
