package fleet

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The Markdown helpers of the decision parser (ADR 0016).

// splitFrontMatter separates a leading `---` block (flat `key: value` pairs, with folded
// continuation lines indented) from the Markdown.
func splitFrontMatter(s string) (map[string]string, string) {
	front := map[string]string{}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	rest, ok := strings.CutPrefix(s, "---\n")
	if !ok {
		return front, s
	}
	block, body, ok := strings.Cut(rest, "\n---")
	if !ok {
		return front, s
	}
	_, body, _ = strings.Cut(body, "\n")
	key := ""
	for _, l := range strings.Split(block, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if l[0] == ' ' || l[0] == '\t' {
			if key != "" {
				front[key] = strings.TrimSpace(front[key] + " " + strings.TrimSpace(l))
			}
			continue
		}
		k, v, found := strings.Cut(l, ":")
		if !found {
			key = ""
			continue
		}
		key = strings.TrimSpace(k)
		front[key] = strings.TrimSpace(v)
	}
	for k, v := range front {
		front[k] = unquote(strings.TrimSpace(v))
	}
	return front, body
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		return strings.TrimSpace(v[1 : len(v)-1])
	}
	return v
}

// section returns the lines under the first heading whose text matches head, up to the next
// heading of the same or a higher level.
func section(lines []string, head *regexp.Regexp) []string {
	start, level := -1, 0
	inFence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			inFence = !inFence
		}
		if inFence {
			continue
		}
		m := headingRE.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if start >= 0 && len(m[1]) <= level {
			return lines[start:i]
		}
		if start < 0 && len(m[1]) > 1 && head.MatchString(strings.Trim(m[2], "*_ ")) {
			start, level = i+1, len(m[1])
		}
	}
	if start < 0 {
		return nil
	}
	return lines[start:]
}

// firstParagraph is the first run of non-blank lines, joined with spaces, its blockquote markers
// dropped.
func firstParagraph(lines []string) string {
	var para []string
	for _, l := range lines {
		t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(l), ">"))
		if t == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(t, "|") || strings.HasPrefix(t, "```") {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, t)
	}
	return strings.Join(para, " ")
}

// relationsOf reads the links a Status section states: after each relation verb, every ADR number
// up to the next verb.
func relationsOf(lines []string) []DecisionRelation {
	text := strings.Join(lines, " ")
	verbs := relationRE.FindAllStringSubmatchIndex(text, -1)
	var out []DecisionRelation
	seen := map[string]bool{}
	for i, v := range verbs {
		end := len(text)
		if i+1 < len(verbs) {
			end = verbs[i+1][0]
		}
		kind := relationKind(strings.ToLower(text[v[2]:v[3]]))
		for _, n := range adrNumberRE.FindAllStringSubmatch(text[v[1]:end], -1) {
			if key := kind + n[1]; !seen[key] {
				seen[key] = true
				out = append(out, DecisionRelation{Kind: kind, Number: n[1]})
			}
		}
	}
	return out
}

func relationKind(verb string) string {
	switch verb {
	case "superseded by":
		return RelationSupersededBy
	case "supersedes", "replaces":
		return RelationSupersedes
	case "amended by":
		return RelationAmendedBy
	case "amends", "refines", "narrows":
		return RelationAmends
	case "extended by", "extends":
		return RelationExtends
	case "implements":
		return RelationImplements
	}
	return RelationFollows
}

// cleanTitle drops the numbering a title may carry (`8. Specification documents`, `ADR 0008:`).
func cleanTitle(t string) string {
	t = strings.TrimSpace(plain(t))
	return strings.TrimSpace(numberedRE.ReplaceAllString(t, ""))
}

// humanize turns a file slug into a sentence.
func humanize(slug string) string {
	s := strings.ReplaceAll(slug, "-", " ")
	if s == "" {
		return slug
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// plain strips Markdown emphasis, code ticks and link syntax from one line of prose.
func plain(s string) string {
	s = linkRE.ReplaceAllString(s, "$1")
	s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// shorten cuts s to at most n runes, at the last sentence end or word break, adding an ellipsis.
func shorten(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	cut := []rune(s)[:n]
	text := string(cut)
	if i := strings.LastIndexAny(text, ".!?"); i > n/2 {
		return text[:i+1]
	}
	if i := strings.LastIndex(text, " "); i > 0 {
		text = text[:i]
	}
	return strings.TrimRight(text, " ,;:") + "…"
}

// inlineStatus reads the `Status: Accepted (...)` line some records open with in place of a Status
// section: that line and the lines under it up to the first blank line.
func inlineStatus(lines []string) []string {
	for i, l := range lines {
		m := inlineStatusRE.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		out := []string{m[1]}
		for _, next := range lines[i+1:] {
			if strings.TrimSpace(next) == "" {
				break
			}
			out = append(out, next)
		}
		return out
	}
	return nil
}

// statusParagraph picks the paragraph of a Status section that states the status: the first
// that names a status keyword outside a blockquote (a note under the status is a blockquote), else
// the first that names one, else the first paragraph.
func statusParagraph(lines []string) string {
	var paras [][]string
	var cur []string
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			if len(cur) > 0 {
				paras = append(paras, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, l)
	}
	if len(cur) > 0 {
		paras = append(paras, cur)
	}
	for _, quoted := range []bool{false, true} {
		for _, para := range paras {
			isQuote := strings.HasPrefix(strings.TrimSpace(para[0]), ">")
			if isQuote == quoted && statusWordRE.MatchString(firstParagraph(para)) {
				return firstParagraph(para)
			}
		}
	}
	if len(paras) > 0 {
		return firstParagraph(paras[0])
	}
	return ""
}

// firstProse is the first paragraph of a section that is prose: not a list, table, quote or fence.
func firstProse(lines []string) string {
	var para []string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if len(para) == 0 && (strings.HasPrefix(t, "|") || strings.HasPrefix(t, ">") || strings.HasPrefix(t, "```") ||
			strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || (len(t) > 2 && t[0] >= '0' && t[0] <= '9' && strings.ContainsAny(t[1:3], ".)"))) {
			continue
		}
		para = append(para, t)
	}
	return strings.Join(para, " ")
}
