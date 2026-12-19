package mcp

import (
	"strings"
	"testing"
	"unicode"
)

// FuzzParseURIs: any URI never panics; an accepted system URI round-trips (prefix + id, no slash, no control
// character), an accepted specification URI too (each of the system id and the kind on its own), and the two
// shapes never overlap. Ids are opaque catalog keys with no charset grammar (REST hands the path value straight
// to the lookup), so stray bytes of invalid UTF-8 are accepted and simply resolve to not-found: see PBT.md, O6.
func FuzzParseURIs(f *testing.F) {
	for _, s := range []string{systemURIPrefix + "alpha", systemURIPrefix + "alpha/specifications/openapi", systemURIPrefix, systemURIPrefix + "a/b", "", systemURIPrefix + "\x00", systemURIPrefix + "a/specifications/", systemURIPrefix + "\xc2/specifications/\x87"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, uri string) {
		id, ok := parseSystemURI(uri)
		sysID, kind, specOK := parseSpecificationURI(uri)
		if ok && (uri != systemURIPrefix+id || id == "" || strings.Contains(id, "/") || strings.ContainsFunc(id, unicode.IsControl)) {
			t.Fatalf("parseSystemURI(%q) = %q", uri, id)
		}
		if specOK && (uri != systemURIPrefix+sysID+specificationURISuffix+kind || sysID == "" || kind == "" ||
			!plainPart(sysID) || !plainPart(kind)) {
			t.Fatalf("parseSpecificationURI(%q) = %q, %q", uri, sysID, kind)
		}
		if ok && specOK {
			t.Fatalf("%q is both a system and a specification URI", uri)
		}
	})
}

// plainPart: a URI component with no slash and no control character (checked on its own, never joined to a
// neighbour, which could build a control character out of two stray bytes).
func plainPart(s string) bool {
	return !strings.Contains(s, "/") && !strings.ContainsFunc(s, unicode.IsControl)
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
