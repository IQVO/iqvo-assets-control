package mcp

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/IQVO/iqvo-assets-control/internal/application/usecases"
	"github.com/IQVO/iqvo-assets-control/internal/domain/fleet"
)

// The decision records (ADR 0016): list_decisions and get_decision read the architecture decision
// records the import read from every repository's docs/adr. Both are L1: they inform, they change
// nothing, and they never fetch from GitHub.

// maxDecisionText caps the Markdown get_decision hands the model (128 KiB); the REST resource
// serves the whole text. A var only so a test can lower it.
var maxDecisionText = 128 << 10

type listDecisionsInput struct {
	System     string `json:"system,omitempty" jsonschema:"optional: only the records of this system id (the repository name), e.g. dock-scheduling"`
	Collection string `json:"collection,omitempty" jsonschema:"optional: only the records of this collection: a system id, or the repository name with .<folder> for a nested folder, e.g. warehouse-docs.network"`
	Scope      string `json:"scope,omitempty" jsonschema:"optional: system (a record of a system's repository) or fleet (any other repository or folder)"`
	Status     string `json:"status,omitempty" jsonschema:"optional: accepted, proposed, amended, superseded, deprecated, rejected or unknown"`
	Q          string `json:"q,omitempty" jsonschema:"optional: only the records whose id, title or summary contains this text"`
	pageArgs
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

type getDecisionInput struct {
	ID       string `json:"id" jsonschema:"the decision record id: <collection>:<number>, e.g. dock-scheduling:0003 or warehouse-docs.network:0001; list_decisions names them"`
	Snapshot string `json:"snapshot,omitempty" jsonschema:"optional: the id of the completed snapshot to read; omitted (or latest) reads the newest completed import"`
}

// decisionPayload answers get_decision: the record and its Markdown, capped.
type decisionPayload struct {
	Snapshot usecases.SnapshotRef `json:"snapshot"`
	Decision fleet.Decision       `json:"decision"`
	// Text is the record's Markdown; cut at the cap when Truncated.
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
	Notice    string `json:"notice,omitempty"`
}

// registerDecisionTools adds list_decisions and get_decision, each read-only, idempotent,
// closed-world, L1.
func (d Deps) registerDecisionTools(server *mcp.Server) {
	closedWorld := false
	addTool(server, &mcp.Tool{Name: "list_decisions",
		Description: "List the architecture decision records (ADRs) of the fleet: the docs/adr of every repository, each with id " +
			"(<collection>:<number>), title, status (accepted, proposed, amended, superseded, deprecated, rejected, unknown), " +
			"date, a one-paragraph summary, its links to other records (supersedes, amends, extends...) and its system. " +
			"Filters: system, collection, scope (system or fleet), status, q, and opt-in pagination (limit 1-500, cursor). " +
			"An unknown system fails with system-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.listDecisions)
	addTool(server, &mcp.Tool{Name: "get_decision",
		Description: "Read one architecture decision record: its metadata and its Markdown text. A text over 128 KiB is cut, with " +
			"truncated true and a notice naming the REST resource that serves it whole. An unknown id fails with " +
			"decision-not-found. Read-only.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closedWorld},
		Meta:        authorityMeta(authorityL1)}, d.getDecision)
}

func (d Deps) listDecisions(ctx context.Context, in listDecisionsInput) (usecases.List[fleet.Decision], error) {
	var zero usecases.List[fleet.Decision]
	sel, err := snapshotOf(in.Snapshot)
	if err != nil {
		return zero, err
	}
	f := usecases.DecisionFilter{System: strings.TrimSpace(in.System), Collection: strings.TrimSpace(in.Collection),
		Scope: strings.TrimSpace(in.Scope), Status: strings.TrimSpace(in.Status), Q: strings.TrimSpace(in.Q)}
	if err := optionalID("system", f.System); err != nil {
		return zero, err
	}
	if err := optionalID("collection", f.Collection); err != nil {
		return zero, err
	}
	p, err := pageRequest(in.pageArgs)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	if f.System != "" { // an unknown system is a not-found, never an empty list
		if _, err := d.Reads.GetSystem(ctx, sel, f.System); err != nil {
			return zero, mapError(ctx, err)
		}
	}
	l, err := d.Reads.ListDecisions(ctx, sel, f)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	page, err := usecases.PageList(l, p)
	if err != nil {
		return zero, mapError(ctx, err)
	}
	return page, nil
}

func (d Deps) getDecision(ctx context.Context, in getDecisionInput) (decisionPayload, error) {
	sel, id, err := selectorAndID(in.Snapshot, "id", in.ID)
	if err != nil {
		return decisionPayload{}, err
	}
	doc, err := d.Reads.GetDecisionText(ctx, sel, id)
	if err != nil {
		return decisionPayload{}, mapError(ctx, err)
	}
	out := decisionPayload{Snapshot: doc.Snapshot, Decision: doc.Decision, Text: string(doc.Content)}
	if len(doc.Content) > maxDecisionText {
		cut := maxDecisionText
		for cut > 0 && !utf8.RuneStart(doc.Content[cut]) { // never split a character
			cut--
		}
		out.Text, out.Truncated = string(doc.Content[:cut]), true
		out.Notice = "truncated: the first " + strconv.Itoa(maxDecisionText) + " of " + strconv.Itoa(len(doc.Content)) +
			" bytes; GET /v1/decisions/" + id + "/text (REST) serves the whole text"
	}
	return out, nil
}
