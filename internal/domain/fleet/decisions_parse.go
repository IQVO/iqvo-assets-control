package fleet

import (
	"regexp"
	"strings"
)

// Reading one decision record's text (ADR 0016): conventions, never a schema.

type parsedDecision struct {
	title, status, statusText, date, summary string
	relations                                []DecisionRelation
}

var (
	headingRE      = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	statusHeadRE   = regexp.MustCompile(`(?i)^status\b`)
	contextHeadRE  = regexp.MustCompile(`(?i)^(context|background|problem)\b`)
	decisionHeadRE = regexp.MustCompile(`(?i)^(decision|summary|overview)\b`)
	inlineStatusRE = regexp.MustCompile(`(?i)^\**status\**\s*:\s*\**\s*(.*)$`)
	numberedRE     = regexp.MustCompile(`^(?:ADR[ -]?)?\d+[.:)]\s+`)
	dateRE         = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	statusWordRE   = regexp.MustCompile(`(?i)\b(accepted|proposed|amended|superseded|deprecated|rejected|draft|withdrawn)\b`)
	adrNumberRE    = regexp.MustCompile(`(?i)\bADR[ -]?(\d{4})\b`)
	relationRE     = regexp.MustCompile(`(?i)\b(superseded by|supersedes|amended by|amends|extended by|extends|follows|implements|refines|narrows|replaces)\b`)
	linkRE         = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

// parseDecision reads a record's front matter and Markdown for what the registry shows. slug is
// the file name after the number, the title of last resort.
func parseDecision(raw []byte, slug string) parsedDecision {
	front, body := splitFrontMatter(string(raw))
	lines := strings.Split(body, "\n")
	p := parsedDecision{title: cleanTitle(front["title"]), status: DecisionUnknown}
	if p.title == "" {
		for _, l := range lines {
			if m := headingRE.FindStringSubmatch(l); m != nil && len(m[1]) == 1 {
				p.title = cleanTitle(m[2])
				break
			}
		}
	}
	if p.title == "" {
		p.title = humanize(slug)
	}
	statusLines := section(lines, statusHeadRE)
	if len(statusLines) == 0 {
		statusLines = inlineStatus(lines)
	}
	p.statusText = statusParagraph(statusLines)
	if p.statusText == "" {
		p.statusText = front["status"]
	}
	if m := statusWordRE.FindString(p.statusText); m != "" {
		p.status = normaliseStatus(m)
	}
	if strings.Contains(strings.ToLower(p.statusText), "superseded by") {
		p.status = DecisionSuperseded
	}
	p.date = dateRE.FindString(p.statusText)
	p.relations = relationsOf(statusLines)
	p.summary = shorten(plain(front["description"]), 280)
	for _, head := range []*regexp.Regexp{contextHeadRE, decisionHeadRE} {
		if p.summary == "" {
			p.summary = shorten(plain(firstProse(section(lines, head))), 280)
		}
	}
	p.statusText = shorten(plain(p.statusText), 400)
	return p
}

func normaliseStatus(word string) string {
	switch strings.ToLower(word) {
	case "draft":
		return DecisionProposed
	case "withdrawn":
		return DecisionRejected
	}
	return strings.ToLower(word)
}
