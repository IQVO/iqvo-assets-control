package fleet

import (
	"regexp"
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// The Markdown helpers of the decision parser (ADR 0016), one rule per case.

func TestUnquoteDropsOneMatchingPairOfQuotes(t *testing.T) {
	for in, want := range map[string]string{`"a"`: "a", `'a'`: "a", `" a "`: "a", `""`: "", `''`: "", `"`: `"`, `'`: `'`,
		`"a'`: `"a'`, `'a"`: `'a"`, `a"`: `a"`, `a'`: `a'`, `"a`: `"a`, `'a`: `'a`, "a": "a", "": ""} {
		if got := unquote(in); got != want {
			t.Errorf("unquote(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestSectionIsTheLinesUnderItsHeadingUpToTheNextOfTheSameLevel(t *testing.T) {
	status := regexp.MustCompile(`(?i)^status\b`)
	lines := strings.Split("# Status of the title\nintro\n## Status\nA\n### Detail\nB\n## Context\nC\n# Next\nD", "\n")
	if got := strings.Join(section(lines, status), "|"); got != "A|### Detail|B" {
		t.Fatalf("section = %q", got)
	}
	// the last section runs to the end; a heading in a fence is no heading; a level-1 heading is the title, never a section
	lines = strings.Split("# Status\nT\n## Status\n```\n## Context\n```\nA", "\n")
	if got := strings.Join(section(lines, status), "|"); got != "```|## Context|```|A" {
		t.Fatalf("section = %q", got)
	}
	if got := section(strings.Split("# Status\nT", "\n"), status); got != nil {
		t.Fatalf("a title is no section: %q", got)
	}
	// a deeper heading than the section's ends nothing; a higher one ends it
	lines = strings.Split("### Status\nA\n#### Sub\nB\n## Up\nC", "\n")
	if got := strings.Join(section(lines, status), "|"); got != "A|#### Sub|B" {
		t.Fatalf("section = %q", got)
	}
}

func TestFirstParagraphStopsAtABlankLineATableOrAFence(t *testing.T) {
	cases := []struct{ in, want string }{
		{"\n\na\nb\n\nc", "a b"},
		{"a\n| t |\nc", "a"},
		{"a\n```\nc", "a"},
		{"| t |\n```\na\n> b", "a b"},
		{"> q\n>\n> r", "q"},
	}
	for _, c := range cases {
		if got := firstParagraph(strings.Split(c.in, "\n")); got != c.want {
			t.Errorf("firstParagraph(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// shorten keeps a text of n runes whole; a longer one is cut at its last sentence end past the half,
// else at its last word break (never at a leading space), with an ellipsis.
func TestShortenCutsAtASentenceOrAWord(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"abcdefghij", 10, "abcdefghij"},
		{"abcdefgh. more text", 10, "abcdefgh."},
		{"abcde.ghijkl", 10, "abcde.ghij…"},
		{"abcdef.hijkl", 10, "abcdef."},
		{"one two three four", 10, "one two…"},
		{"one, two three", 6, "one…"},
		{" abcdefghij", 5, " abcd…"},
		{"ééééééé", 3, "ééé…"},
	}
	for _, c := range cases {
		if got := shorten(c.in, c.n); got != c.want {
			t.Errorf("shorten(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

// firstProse skips the lists, tables, quotes and fences a section opens with; once prose started, a
// numbered line is prose too.
func TestFirstProseSkipsWhatIsNotProse(t *testing.T) {
	cases := []struct{ in, want string }{
		{"- a\n* b\n1. c\n0) d\n9. e\n> q\n| t |\n```\nThe prose.\n1. still prose\n\nnext", "The prose. 1. still prose"},
		{"12", "12"},
		{"1.", "1."},
		{"/. x", "/. x"},
		{":) x", ":) x"},
		{"5x y", "5x y"},
	}
	for _, c := range cases {
		if got := firstProse(strings.Split(c.in, "\n")); got != c.want {
			t.Errorf("firstProse(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The status paragraph is the first naming a status outside a blockquote, even after a quoted one that
// names a status too.
func TestStatusParagraphPrefersTheUnquotedStatement(t *testing.T) {
	lines := strings.Split("> Superseded once ADR 0009 lands.\n\nAccepted (2026-01-01).", "\n")
	if got := statusParagraph(lines); got != "Accepted (2026-01-01)." {
		t.Fatalf("statusParagraph = %q", got)
	}
	if got := statusParagraph(strings.Split("> Superseded by ADR 0009.\n\nNo keyword here.", "\n")); got != "Superseded by ADR 0009." {
		t.Fatalf("only a quoted status = %q", got)
	}
	if got := statusParagraph(strings.Split("First words.\n\nSecond words.", "\n")); got != "First words." {
		t.Fatalf("no status word = %q", got)
	}
}

// A third record of the same number in one collection is -3, after -2.
func TestBuildDecisionsNumbersEveryDuplicateOnward(t *testing.T) {
	b := &builder{systems: map[string]*System{}}
	b.in.Decisions = []landscape.DecisionFile{
		{Repository: "IQVO/pricing", Path: "docs/adr/0004-a.md", Raw: []byte("# A\n")},
		{Repository: "IQVO/pricing", Path: "docs/adr/0004-b.md", Raw: []byte("# B\n")},
		{Repository: "IQVO/pricing", Path: "docs/adr/0004-c.md", Raw: []byte("# C\n")},
	}
	got, _ := b.buildDecisions()
	ids := []string{}
	for _, d := range got {
		ids = append(ids, d.ID)
	}
	if strings.Join(ids, ",") != "pricing:0004,pricing:0004-2,pricing:0004-3" {
		t.Fatalf("ids = %v", ids)
	}
	if r := got[1].Ref(); r.Key() != "decision:pricing:0004-2" || r.Name != "0004 B" {
		t.Fatalf("ref = %+v", r)
	}
}
