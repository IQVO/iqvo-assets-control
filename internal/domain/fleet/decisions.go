package fleet

import (
	"slices"
	"strconv"
	"strings"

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
