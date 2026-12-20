---
id: 0016-decision-records
slug: /adr/0016-decision-records
title: "16. Decision records: the ADRs of every repository, read next to the contracts they explain"
sidebar_label: "16. Decision records"
sidebar_position: 16
description: "The registry reads every repository's docs/adr at the import's commit, files each record under its system (or the
  fleet), stores its text once per digest next to the specification documents and serves it on REST, MCP and the UI: a
  Decisions section on the system and service pages, a fleet list, and a record page that sits beside the system's OpenAPI,
  AsyncAPI, MCP and A2A pages. ADR mentions in message descriptions become links."
---

# 0016. Decision records: the ADRs of every repository, read next to the contracts they explain

## Status

Accepted (2026-12-19). Extends ADR 0002 (sources), ADR 0006 (REST resource model), ADR 0007 (read parity) and ADR 0008
(specification documents, whose store it shares). Nothing is replaced.

## Context

The contracts the registry shows (OpenAPI, AsyncAPI, MCP, A2A) and the messages it derives from them cite decisions as
text: "(ADR 0009)", "ADR 0024 decision 3". The owner's report: several parts of the system point to an ADR and, to be honest,
it is very hard to understand. Today a reader of a message page sees a number and nothing to follow. The records exist
(about 1,200 files in 61 repositories, `docs/adr/NNNN-<slug>.md`), but a reader has to know which repository holds the
number, find the file on GitHub and then find the contract it explains in the registry.

What the records look like (measured over the fleet's `develop` and `main` trees):

- 46 % carry Docusaurus front matter (`id`, `title`, `description`, `slug`); the rest start at `# <number>. <title>`.
- The status is the first line of a `## Status` section (`Accepted (2026-11-29). ...`), or a `Status:` line under the title
  (143 files), sometimes followed by a blockquote note about a later amendment.
- Relations are written in that line: `Supersedes ADR 0002`, `Amends [ADR 0003](./0003-x.md)`, `Superseded by ...`.
- They live under `docs/adr/`, `docs/docs/adr/` (a Docusaurus site's docs folder) or, in `warehouse-docs`, under a
  domain folder (`network/docs/adr`, `yard/docs/adr`).
- Numbers repeat across repositories (every repository has an `0001`), so a number alone names nothing.

## Decision

1. **A decision record is a registry resource** of type `decision`, one row per record of a completed snapshot, read from
   GitHub at the import's commits (no live read, like every other source).
2. **Sources.** Every non-archived repository of the organisation: one recursive tree call finds the files matching
   `(<folder>/)docs/(docs/)?adr/NNNN-<slug>.md`, the raw host serves their bytes (at most 512 KiB each, 500 per
   repository). A repository that cannot be read is logged and skipped; it never fails the import.
3. **Filing.** The record's *collection* is the system id for the `docs/adr` of a system's repository (scope `system`,
   the record names its system); any other repository, or a nested folder, files under the repository name with `.<folder>`
   (`warehouse-docs.network`, scope `fleet`). The record id is `<collection>:<number>`; a number repeated in one collection
   gets `-2`, `-3`.
4. **What is parsed** (`internal/domain/fleet/decisions.go`, never a regex over the whole text and never invented): the
   title (front matter, else the first heading, else the slug), the status keyword and its first paragraph, the first date
   of that paragraph, the summary (front matter `description`, else the first prose paragraph of Context, else of
   Decision), and the relations the Status section states (`supersedes`, `superseded-by`, `amends`, `amended-by`,
   `extends`, `follows`, `implements`), each resolved to a record of the same collection when it has that number. A record
   whose status names none is `unknown`, shown as "No status", never guessed. Measured on the fleet: 1,121 accepted, 54
   superseded, 13 proposed, 3 amended, 29 unknown of 1,220; 1,202 relations.
5. **Storage.** The text is stored once per sha256 in `specification_documents` (ADR 0008's content-addressed store): an
   unchanged record costs nothing in the 50 retained snapshots. Migration `0008_decisions` adds the `decision` resource
   type and an index on `resources.doc->>'sha256'` so the prune keeps a text while a retained snapshot's decision row names
   it. Snapshots completed before keep their model and simply have no decisions.
6. **REST** (additive): `GET /v1/decisions` (filters `system`, `collection`, `scope`, `status`, `q`; opt-in pagination),
   `GET /v1/decisions/{decisionId}` and `GET /v1/decisions/{decisionId}/text` (the Markdown byte for byte, `text/markdown`
   or `text/plain`, strong ETag = sha256, `Repr-Digest`, immutable caching under `?snapshot=`). An unknown id is
   `404 decision-not-found`.
7. **MCP** (read parity, ADR 0007): `list_decisions` and `get_decision` (L1; the text is cut at 128 KiB with a notice naming
   the REST resource), so the tool set is 33.
8. **UI.** Decisions are documentation of a system, so they sit with its other documentation:
   - the system page header's tab bar ("Documentation": Overview, OpenAPI, AsyncAPI, MCP, Agents, **Decisions**), a
     **Decision records** section on the system and the service page (the latest six with their status, and the way to all of
     them) and a **Decisions** count in the key counts;
   - **Catalog / Decisions** (`/decisions`, `g r`): every record, filtered by system (with the fleet's folders as their own
     group), scope, status and text;
   - **the record page** (`/decisions/<id>`): the text rendered as elements by a small Markdown renderer (no HTML string is
     ever built, links are `http(s)` and `mailto` only, so the production CSP and a hostile record are both safe), the status
     with what it means, a note pointing a superseded record at the one that replaced it, and a quick reference with the
     source file at its commit, **the system's contract documents** (OpenAPI, AsyncAPI, MCP, A2A, each linking its rendered
     page), the records it relates to (what it states and what other records state about it), and previous / next in its
     collection;
   - **ADR mentions become links**: the "Decision records" line of a message page, and `ADR 0003` or `./0003-x.md` inside a
     record's text, resolve against the records of the same system. A number the system has no record for stays text.
9. **Not in v1** (named so they can be asked for): decisions are not graph nodes (no relationships, no search hits, no
   Ask-panel briefing), a record is not linked to the individual operation or event it explains (no producer contract states
   which; the link is system-wide), and no finding is raised for a repository without ADRs.

## Consequences

- A reader of "(ADR 0009)" on a message page lands on the record, and from the record on the system's OpenAPI or AsyncAPI.
- The import reads one more tree and about 1,200 small files per run (raw host, not rate limited; ETag-cached trees); the
  snapshot grows by about 1,200 small JSON rows and, only when a record changed, its text.
- REST changes are additive and `web/src/api/types.ts` is regenerated; every place that pins the MCP tool set moves to 33
  (registry golden, governance test, `cmd/mcp` test, `features/mcp.feature`, the read-only agent allowlists).
- The parser reads conventions, not a schema. A record that follows none still lists (title from its slug, status
  "No status"); the 29 such records of today are visible in the status filter and can be fixed in their repository.
- Records sit under the repository's name, so a repository renamed in the organisation files its records under the new name
  from the next import; an old snapshot keeps the old.

## Alternatives considered

- **Link out to GitHub only.** Cheapest, but the text, its status and its relations cannot be searched, filtered or read in
  the registry, and an MCP agent could not read a decision at all.
- **Store each text per snapshot.** Simple, and 1,200 texts times 50 snapshots, repeated although almost none change.
- **Make decisions graph resources** with `documents` relationships to the contracts. Rejected for v1: no source says which
  contract a record explains, so every edge would be inferred; the system-wide link is what the records prove.
