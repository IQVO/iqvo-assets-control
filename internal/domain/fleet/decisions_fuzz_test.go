package fleet

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzParseDecision: whatever bytes a repository holds under docs/adr, the parser answers a title,
// a known status and a bounded summary, and never panics.
func FuzzParseDecision(f *testing.F) {
	for _, seed := range []string{docusaurusADR, plainADR, "", "---\n", "---\ntitle: x\n---", "## Status\n\n> > >\n", "Status:", "# \x00\n## Status\n\nADR 0001 ADR 0002 supersedes"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		p := parseDecision([]byte(src), "some-slug")
		if strings.TrimSpace(p.title) == "" {
			t.Fatalf("empty title for %q", src)
		}
		known := false
		for _, s := range DecisionStatuses {
			known = known || s == p.status
		}
		if !known {
			t.Fatalf("status %q is not one of DecisionStatuses", p.status)
		}
		if utf8.RuneCountInString(p.summary) > 281 || utf8.RuneCountInString(p.statusText) > 401 {
			t.Fatalf("unbounded text: summary %d, status %d", utf8.RuneCountInString(p.summary), utf8.RuneCountInString(p.statusText))
		}
	})
}
