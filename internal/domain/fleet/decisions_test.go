package fleet

import (
	"strings"
	"testing"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

const docusaurusADR = `---
id: 0008-specification-documents
slug: /adr/0008-specification-documents
title: "8. Specification documents per system"
description: "Every snapshot stores each system's OpenAPI and AsyncAPI documents,
  content-addressed and checked against SHA256SUMS."
---

# 0008. Specification documents per system

## Status

Accepted (2026-11-29). Follows [ADR 0002](./0002-sources.md) and ADR 0003; amends ADR 0006.

## Context

Ignored because the front matter describes it.
`

const plainADR = `# ADR 0004: Dock appointments are aggregates

## Status

**Accepted.** Superseded by [ADR 0009](0009-appointments.md).

## Context

The yard needs to know which door a trailer is at. A second sentence follows.

## Decision

Do it.
`

func TestParseDecisionReadsFrontMatterStatusAndRelations(t *testing.T) {
	p := parseDecision([]byte(docusaurusADR), "specification-documents")
	if p.title != "Specification documents per system" {
		t.Fatalf("title = %q", p.title)
	}
	if p.status != DecisionAccepted || p.date != "2026-11-29" {
		t.Fatalf("status/date = %q/%q", p.status, p.date)
	}
	if want := "Every snapshot stores each system's OpenAPI and AsyncAPI documents, content-addressed and checked against SHA256SUMS."; p.summary != want {
		t.Fatalf("summary = %q", p.summary)
	}
	got := []string{}
	for _, r := range p.relations {
		got = append(got, r.Kind+":"+r.Number)
	}
	if want := "follows:0002,follows:0003,amends:0006"; strings.Join(got, ",") != want {
		t.Fatalf("relations = %v, want %s", got, want)
	}
}

func TestParseDecisionWithoutFrontMatterFallsBackToHeadingAndContext(t *testing.T) {
	p := parseDecision([]byte(plainADR), "dock-appointments")
	if p.title != "Dock appointments are aggregates" {
		t.Fatalf("title = %q", p.title)
	}
	if p.status != DecisionSuperseded {
		t.Fatalf("a record superseded by another is superseded, got %q", p.status)
	}
	if want := "The yard needs to know which door a trailer is at. A second sentence follows."; p.summary != want {
		t.Fatalf("summary = %q", p.summary)
	}
	if len(p.relations) != 1 || p.relations[0].Kind != RelationSupersededBy || p.relations[0].Number != "0009" {
		t.Fatalf("relations = %+v", p.relations)
	}
}

func TestParseDecisionWithoutStatusIsUnknownAndTitledFromItsSlug(t *testing.T) {
	p := parseDecision([]byte("Some text only.\n"), "every-problem-type-has-a-replay-class")
	if p.status != DecisionUnknown || p.title != "Every problem type has a replay class" {
		t.Fatalf("got status %q title %q", p.status, p.title)
	}
}

func TestShortenCutsAtASentenceOrWordAndNeverMidRune(t *testing.T) {
	long := strings.Repeat("é", 400)
	if got := shorten(long, 280); len([]rune(got)) > 281 {
		t.Fatalf("got %d runes", len([]rune(got)))
	}
	if got := shorten("One. "+strings.Repeat("word ", 100), 280); !strings.HasSuffix(got, "…") && !strings.HasSuffix(got, ".") {
		t.Fatalf("got %q", got)
	}
}

func TestBuildDecisionsFilesRecordsUnderTheirCollectionAndResolvesRelations(t *testing.T) {
	b := &builder{systems: map[string]*System{"checkout": {ID: "checkout", Name: "Checkout"}}}
	b.in.Decisions = []landscape.DecisionFile{
		{Repository: "IQVO/checkout", Commit: "c1", Path: "docs/adr/0003-b.md", Raw: []byte(plainADR)},
		{Repository: "IQVO/checkout", Commit: "c1", Path: "docs/adr/0009-appointments.md", Raw: []byte("# Appointments\n\n## Status\n\nAccepted (2026-01-02).\n")},
		{Repository: "IQVO/inventory-storage", Commit: "c2", Path: "docs/docs/adr/0001-x.md", Raw: []byte("# X\n")},
		{Repository: "IQVO/warehouse-docs", Commit: "c3", Path: "network/docs/adr/0001-n.md", Raw: []byte("# N\n")},
		{Repository: "IQVO/warehouse-docs", Commit: "c3", Path: "docs/adr/0001-n.md", Raw: []byte("# N\n")},
		{Repository: "IQVO/checkout", Commit: "c1", Path: "docs/adr/README.md", Raw: []byte("# not a record")},
	}
	got, docs := b.buildDecisions()
	ids := []string{}
	for _, d := range got {
		ids = append(ids, d.ID+"/"+d.Scope)
	}
	want := "checkout:0003/system,checkout:0009/system,inventory-storage:0001/fleet,warehouse-docs:0001/fleet,warehouse-docs.network:0001/fleet"
	if strings.Join(ids, ",") != want {
		t.Fatalf("decisions = %v\nwant %s", ids, want)
	}
	if got[0].System == nil || got[0].System.ID != "checkout" {
		t.Fatalf("a system record names its system: %+v", got[0].System)
	}
	if got[0].Relations[0].Decision != "checkout:0009" {
		t.Fatalf("the relation resolves inside the collection: %+v", got[0].Relations)
	}
	if len(docs) != 4 { // two records share the "# N" bytes
		t.Fatalf("documents = %d, want 4 (stored once per digest)", len(docs))
	}
}

func TestBuildDecisionsNumbersDuplicatesInTheSameCollection(t *testing.T) {
	b := &builder{systems: map[string]*System{"pricing": {ID: "pricing", Name: "Pricing"}}}
	b.in.Decisions = []landscape.DecisionFile{
		{Repository: "IQVO/pricing", Path: "docs/adr/0004-a.md", Raw: []byte("# A\n")},
		{Repository: "IQVO/pricing", Path: "docs/adr/0004-b.md", Raw: []byte("# B\n")},
	}
	got, _ := b.buildDecisions()
	if len(got) != 2 || got[0].ID != "pricing:0004" || got[1].ID != "pricing:0004-2" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseDecisionReadsAnInlineStatusLineAndSkipsQuotedNotes(t *testing.T) {
	inline := "# 8. Area closures\n\nStatus: Accepted (2026-12-05). Amends ADR 0003\nand extends ADR 0007.\n\n## Decisions\n\n1. one\n"
	p := parseDecision([]byte(inline), "area-closures")
	if p.title != "Area closures" || p.status != DecisionAccepted || p.date != "2026-12-05" {
		t.Fatalf("got title %q status %q date %q", p.title, p.status, p.date)
	}
	if len(p.relations) != 2 || p.relations[0].Kind != RelationAmends || p.relations[1].Kind != RelationExtends {
		t.Fatalf("relations = %+v", p.relations)
	}
	noted := "# T\n\n## Status\n\n> Status pointer: the later note.\n\nProposed (2026-01-01).\n"
	if p := parseDecision([]byte(noted), "t"); p.status != DecisionProposed {
		t.Fatalf("the status paragraph is the first outside a blockquote, got %q", p.status)
	}
}
