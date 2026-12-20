package fleet

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Decision records (ADR 0016): the architecture decision records each repository keeps under
// `docs/adr/` (and the fleet's own repositories: warehouse-docs, warehouse-infra), read at the
// import's commit, parsed into what a reader needs to find and understand one, and stored once per
// digest next to the specification documents.

// TypeDecision is the resource type of a decision record.
const TypeDecision = "decision"

// Ref is the reference to the record.
func (d *Decision) Ref() Ref {
	return Ref{Type: TypeDecision, ID: d.ID, Name: d.Number + " " + d.Title}
}

// Scopes of a decision record.
const (
	// DecisionScopeSystem: the record sits in the repository of a system of the snapshot.
	DecisionScopeSystem = "system"
	// DecisionScopeFleet: the record belongs to a repository that is no system (the fleet's docs,
	// a nested decision folder such as warehouse-docs `network/docs/adr`).
	DecisionScopeFleet = "fleet"
)

// Status of a decision record, the keyword its Status section opens with. `unknown` is a record
// whose Status section names none of them (or has no Status section).
const (
	DecisionAccepted   = "accepted"
	DecisionProposed   = "proposed"
	DecisionAmended    = "amended"
	DecisionSuperseded = "superseded"
	DecisionDeprecated = "deprecated"
	DecisionRejected   = "rejected"
	DecisionUnknown    = "unknown"
)

// DecisionStatuses lists every status, in display order.
var DecisionStatuses = []string{DecisionAccepted, DecisionProposed, DecisionAmended, DecisionSuperseded, DecisionDeprecated, DecisionRejected, DecisionUnknown}

// DecisionMediaType is the media type of a stored decision record.
const DecisionMediaType = "text/markdown"

// Relations a record's Status section states towards another record of the same collection.
const (
	RelationSupersedes   = "supersedes"
	RelationSupersededBy = "superseded-by"
	RelationAmends       = "amends"
	RelationAmendedBy    = "amended-by"
	RelationExtends      = "extends"
	RelationFollows      = "follows"
	RelationImplements   = "implements"
)

// DecisionRelation is one link a record's Status section states to another record by number.
type DecisionRelation struct {
	Kind   string `json:"kind"`
	Number string `json:"number"`
	// Decision is the id of the record in the same collection with that number ("" when the
	// collection has none).
	Decision string `json:"decision,omitempty"`
}

// Decision is one decision record of one snapshot. Its text is stored once per SHA256 (read it
// through ports.DecisionReader).
type Decision struct {
	// ID is `<collection>:<number>` (`-2`, `-3` after the number when a collection has several
	// records with it).
	ID string `json:"id"`
	// Collection is the folder the record sits in: the system id for `docs/adr/` of a system's
	// repository, else the repository name, followed by `.<folder>` for a nested folder
	// (`warehouse-docs.network`).
	Collection string `json:"collection"`
	Scope      string `json:"scope"`
	// System is the system the record belongs to (scope system).
	System *Ref `json:"system,omitempty"`
	// Number is the four digits the file name starts with.
	Number string `json:"number"`
	Title  string `json:"title"`
	// Status is the keyword of the Status section (DecisionStatuses); StatusText is that section's
	// first paragraph as written.
	Status     string `json:"status"`
	StatusText string `json:"statusText,omitempty"`
	// Date is the first yyyy-mm-dd of the Status section ("" when it names none).
	Date string `json:"date,omitempty"`
	// Summary is the record's own one-paragraph description: its front matter `description`, else
	// the first paragraph of its Context.
	Summary    string             `json:"summary,omitempty"`
	Relations  []DecisionRelation `json:"relations"`
	Path       string             `json:"path"`
	Repository string             `json:"repository"`
	Commit     string             `json:"commit,omitempty"`
	SHA256     string             `json:"sha256"`
	Size       int                `json:"size"`
}

// IsDecisionPath reports whether a repository path is a decision record.
func IsDecisionPath(p string) bool { _, _, _, ok := landscape.DecisionPath(p); return ok }

// buildDecisions parses every decision record the import read, files it under its collection and
// stores its bytes with the documents.
func (b *builder) buildDecisions() ([]Decision, []SpecificationDocument) {
	files := slices.Clone(b.in.Decisions)
	slices.SortStableFunc(files, func(x, y landscape.DecisionFile) int {
		return strings.Compare(x.Repository+"\x00"+x.Path, y.Repository+"\x00"+y.Path)
	})
	var out []Decision
	docs := map[string]*SpecificationDocument{}
	used := map[string]bool{}
	for _, f := range files {
		d, ok := b.decisionOf(f)
		if !ok {
			continue
		}
		d.ID = d.Collection + ":" + d.Number
		for n := 2; used[d.ID]; n++ {
			d.ID = d.Collection + ":" + d.Number + "-" + strconv.Itoa(n)
		}
		used[d.ID] = true
		out = append(out, d)
		if _, ok := docs[d.SHA256]; !ok {
			docs[d.SHA256] = &SpecificationDocument{SHA256: d.SHA256, Content: f.Raw}
		}
	}
	resolveRelations(out)
	slices.SortStableFunc(out, func(x, y Decision) int {
		return strings.Compare(x.Collection+"\x00"+x.ID, y.Collection+"\x00"+y.ID)
	})
	list := make([]SpecificationDocument, 0, len(docs))
	for _, d := range docs {
		list = append(list, *d)
	}
	return out, list
}

// decisionOf parses one file into a record, without its id; ok is false for a path that is no record.
func (b *builder) decisionOf(f landscape.DecisionFile) (Decision, bool) {
	folder, number, slug, ok := landscape.DecisionPath(f.Path)
	if !ok {
		return Decision{}, false
	}
	repo := f.Repository[strings.LastIndex(f.Repository, "/")+1:]
	collection, scope := repo, DecisionScopeFleet
	if folder != "" {
		collection += "." + strings.ReplaceAll(folder, "/", ".")
	} else if _, isSystem := b.systems[repo]; isSystem {
		scope = DecisionScopeSystem
	}
	p := parseDecision(f.Raw, slug)
	d := Decision{Collection: collection, Scope: scope, Number: number, Title: p.title, Status: p.status, StatusText: p.statusText,
		Date: p.date, Summary: p.summary, Path: f.Path, Repository: f.Repository, Commit: f.Commit,
		SHA256: Digest(f.Raw), Size: len(f.Raw), Relations: []DecisionRelation{}}
	if scope == DecisionScopeSystem {
		ref := b.systemRef(repo)
		d.System = &ref
	}
	for _, r := range p.relations {
		d.Relations = append(d.Relations, DecisionRelation{Kind: r.Kind, Number: r.Number})
	}
	return d, true
}

// resolveRelations points each relation at the record of its collection that has the number
// (the first, when a collection repeats one).
func resolveRelations(all []Decision) {
	byNumber := map[string]string{}
	for _, d := range all {
		if key := d.Collection + "|" + d.Number; byNumber[key] == "" {
			byNumber[key] = d.ID
		}
	}
	for i := range all {
		for j := range all[i].Relations {
			all[i].Relations[j].Decision = byNumber[all[i].Collection+"|"+all[i].Relations[j].Number]
		}
	}
}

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
