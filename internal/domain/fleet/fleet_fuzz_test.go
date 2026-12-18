package fleet

import (
	"path"
	"strings"
	"testing"
)

// FuzzParseTarget: any string never panics; an accepted target has a non-empty type without a colon and a
// non-empty id, and joins back to the input.
func FuzzParseTarget(f *testing.F) {
	for _, s := range []string{"system:alpha", "event:a:b", "system:", ":x", "no-colon", "", ":", "::", "actor:human:role"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		typ, id, ok := ParseTarget(s)
		if !ok {
			return
		}
		if typ == "" || id == "" || typ+":"+id != s {
			t.Fatalf("ParseTarget(%q) = %q, %q", s, typ, id)
		}
		for _, c := range typ {
			if c == ':' {
				t.Fatalf("type %q holds a colon", typ)
			}
		}
	})
}

// FuzzParseSums: any bytes never panic; a nil file is "no file"; every kept entry maps a clean path to a
// lowercase digest (the digest is not validated as hex: a non-hex field of 64 bytes is kept, and ToLower may lengthen invalid UTF-8, so no length is asserted).
func FuzzParseSums(f *testing.F) {
	for _, s := range []string{"", "x", "0000000000000000000000000000000000000000000000000000000000000000  a.yaml\n", strings.Repeat("A", 64) + " *dir/../b.yaml\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		sums, ok := parseSums(raw)
		if !ok {
			return
		}
		for p, sum := range sums {
			if p == "" || path.Clean(p) != p || sum == "" || sum != strings.ToLower(sum) {
				t.Fatalf("parseSums(%q) kept %q -> %q", raw, p, sum)
			}
		}
	})
}

// FuzzDocumentHeader: any YAML-ish bytes never panic and yield values without surrounding quotes (a quoted value keeps its inner spaces).
func FuzzDocumentHeader(f *testing.F) {
	for _, s := range []string{"", "openapi: 3.0.3\ninfo:\n  title: x\n  version: \"1.2.3\" # c\n", "info:\n\tversion: 1\n", "asyncapi: '2.6.0'\ninfo:\n version: 2"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		spec, version := documentHeader(raw)
		for _, v := range []string{spec, version} {
			// space inside quotes is part of a quoted value ("1.0 "), so only the quotes themselves are checked
			if strings.HasPrefix(v, `"`) || strings.HasSuffix(v, `"`) || strings.HasPrefix(v, "'") || strings.HasSuffix(v, "'") {
				t.Fatalf("documentHeader(%q) kept quotes around %q", raw, v)
			}
		}
	})
}
