---
id: 0011-agent-surface-governance-findings
slug: /adr/0011-agent-surface-governance-findings
title: "11. Agent-surface governance findings"
sidebar_label: "11. Agent-surface findings"
sidebar_position: 11
description: "Five report-only findings over the agent surfaces of the release bundles (AC-F2): a tool or skill with no authority,
  a write declared below L3, more than two skills in a card, an A2A write with no MCP write behind it, and an MCP context with no
  agent. Same findings model, REST and MCP filter by rule id."
---

# 0011. Agent-surface governance findings

## Status

Accepted (2026-12-02). Extends ADR 0010 (AC-F1: the agent surfaces) with AC-F2. Nothing of ADR 0002, 0004 or 0010 is
replaced: the findings are rows of the existing findings model, not a second one.

## Context

ADR 0010 made every MCP tool and A2A skill of a release bundle a registry resource with the authority level it declares
(`L1`..`L4`, else `unknown`, never inferred). It said AC-F2 would turn the gaps into findings. Until now the fleet rules
(`agent-authority.md`, `a2a.md`) were checked by a hand-run survey and a stale catalogue file:

- every tool and skill declares exactly one level;
- a write is L3 (L4 only with an ADR);
- an A2A agent has at most two goal-shaped skills;
- an A2A write skill exists only when the MCP surface already offers that exact write;
- a context with an MCP server normally has an agent too.

The findings must ship **report-only**: the bundles in the wild do not all comply yet (on 2026-12-02, 87 of the 244 tools and
skills of the 37 systems with agent assets, in 14 of those systems, declare no authority), so a gate would fail imports for
reasons nobody has had the chance to fix.

## Decision

### Same model, new rules

The five rules run in the fleet model builder, right after the agent surfaces are read (`internal/domain/fleet/agent_findings*.go`),
and append to `Model.Findings` like the catalog rules of ADR 0004. They are persisted in the `findings` table with the others
(no migration: the document column carries the new fields), counted in each system's finding count, diffed between snapshots
by id and served by the existing endpoints. **Report-only is a property of the rules**: each is `warning` or `info`, none is
`error`, and the import has no path that fails on a finding.

A finding is `{id, code, rule, severity, subject, system, message, evidence[]}`:

- `rule` (new, optional) is the rule id in kebab case, the identity this ADR uses; `code` stays the UPPER_SNAKE form the other
  findings use (`agent-surface-no-authority` is `AGENT_SURFACE_NO_AUTHORITY`), so the existing `code` filter, UI buttons and
  diff keep working. Findings of other rules have no `rule`.
- `subject` is the surface (`type: agent-surface`, id `<system>:<kind>:<name>`) for a rule about one tool or skill, and the
  system's service for a rule about a whole card or context. Its `version` is the **release** of the bundle the descriptor was
  read from. The release is not in the id, so a finding keeps its id from release to release and the snapshot diff shows it
  as unchanged, not as one resolved and one opened.
- `system` is the system (bounded context).
- `evidence[]` points at the descriptor: `{repository, commit, path, field, note}`. `path` is the file in the repository
  (`system/<release>/mcp/primitives.json`, `.../a2a/agent-card.json`, `.../system-assets.yaml`); the new `field` is the RFC 6901
  JSON pointer of the field judged, or of the object that lacks the field it should have
  (`/tools/1/_meta/com.warehouse~1authority`, `/skills/0/tags`, `/skills`, `/assets/1`); `note` says what was seen.
- The UI findings page renders findings generically (code, subject type, subject link, evidence links); it is unchanged. The
  resource type `agent-surface` joins the OpenAPI `ResourceType` enum (so a finding's subject validates) and the UI's type
  label table.

### Rules

| Rule id | Severity | Fires when |
|---|---|---|
| `agent-surface-no-authority` | warning | a tool or skill whose authority is `unknown`: none declared, or a value outside `L1`..`L4` |
| `agent-write-below-l3` | warning, or info | a tool or skill declared `L1` or `L2` that reads as a write (signals below) |
| `a2a-too-many-skills` | warning | an agent card lists more than two skills (distinct ids) |
| `a2a-skill-without-mcp-write` | warning, or info | a skill declared L3 or L4 with no L3-or-L4 MCP tool of the same system behind it (pairing below) |
| `context-mcp-without-agent` | info | a system whose bundle lists an `mcp` asset and no `a2a` asset, and that is not exempt |

A surface whose authority is `unknown` is only reported by `agent-surface-no-authority`: the other surface rules need a
declared level, so one gap is one finding.

### Which signals say "write" (`agent-write-below-l3`)

The registry never infers an authority (ADR 0010). It only **cross-checks the declaration against the bundle's own write
signals**, in this order; the first that applies decides, and a declared L1/L2 is reported:

1. MCP `annotations.destructiveHint == true` (explicit): warning. Field `/tools/<i>/annotations/destructiveHint`.
2. MCP `annotations.readOnlyHint == false` (explicit; an absent hint is no signal, the MCP default is not read as one):
   warning. Field `/tools/<i>/annotations/readOnlyHint`.
3. A2A skill tag `write`: warning. Field `/skills/<i>/tags`.
4. Otherwise, an explicit read signal ends the check: `readOnlyHint == true` on a tool, tag `read` on a skill.
5. Otherwise, the **name** (tool name, skill id) starts with a write verb: `create update delete remove register declare
   publish request book reschedule cancel mint inject clear reset set add approve assign submit close release write`
   (split on `_`, `-`, `.`): info, because a name is only a heuristic. Field `/tools/<i>/name` or `/skills/<i>/id`.

The hints are untrusted metadata (MCP spec): they are a reason to look, not a verdict, which is why they raise a report-only
finding and never change a surface's authority. L3 and L4 are never reported by this rule.

### Pairing an A2A write skill with an MCP write (`a2a-skill-without-mcp-write`)

The fleet rule is that a write skill exists only when the MCP surface offers that exact write. A skill is a write when its
authority is L3 or L4 (L4 is included deliberately: it is a write too). The MCP write is looked for among the **same
system's** tools declared L3 or L4.

1. **Declared pairing (preferred).** The skill names the tool(s) it wraps with a tag `mcpTool:<tool_name>` or the metadata
   key `com.warehouse/mcpTool` (a string or a list). The pairing holds when at least one named tool is an L3/L4 tool of the
   system. When none is, the finding is a **warning** (the card said what it wraps and the surface disagrees); the field is the
   tag list or the metadata key.
2. **Name pairing (when nothing is declared).** A tool pairs with a skill when every word of the tool name after its verb occurs
   in the skill id (words split on `_`, `-`, `.`): `request_move` pairs with `request_yard_move`, `book_appointment` and
   `reschedule_appointment` with `book_or_reschedule_appointment`, `create_capacity_plan` with `evaluate_capacity_plan`; a
   one-word tool name pairs when that word is in the skill id; a shared verb alone is no pairing. With no pairing the finding
   is a **warning** when the system has no L3/L4 MCP tool at all (no pairing is possible whatever the names), and an **info**
   when it has some (the pairing is a heuristic and a rename can hide it). Add the `mcpTool` tag to make it exact.

The wave-1 skills (`book_or_reschedule_appointment`, `request_yard_move`) pair by name with their MCP writes; a card that wants
certainty adds the tag.

### MCP-only contexts (`context-mcp-without-agent`)

A system with an MCP asset and no A2A asset raises the info finding unless its id is in the registry configuration
`config/applications.yaml`, section `agentGovernance.mcpOnly`, where each entry carries the ADR that makes it MCP-only (the
entry needs both `id` and `reason`; a repeated id is a configuration error). The exemption list is data, loaded with the
application registry (`landscape.Registry.MCPOnly`), never code. It starts with the two contexts the agentic-gap plan keeps
MCP-only on purpose:

| System | Reason |
|---|---|
| `equipment-emulator` | equipment-emulator ADR 0007: the MCP server lives in the emulator process beside the emulated world; no A2A agent |
| `payment-provider-simulator` | payment-provider-simulator ADR 0006: a test double with scenario reads and a token mint; MCP only |

Add an entry only with such an ADR. A context without a bundle has no surfaces and no finding.

### Read it

- REST: `GET /v1/findings` and `GET /v1/systems/{id}/findings` take `rule=<id or prefix>` (`agent-`, `a2a-`, `context-`, or a
  full id). Lower-case letters, digits and hyphens, at most 64; anything else is `400 invalid-parameter` (`parameter: rule`).
  Findings without a rule never match a rule filter. Additive: REST v1 does not change otherwise.
- MCP: `list_findings`, `list_resources(findings)` and `list_related(systems/findings)` take the same `rule`. The tool registry
  golden shows the added input field and the output schemas gaining `rule` and `field`; no tool is added and the registry's
  one write is unchanged.
- A2A and the UI are unchanged.

## Consequences

- The hand-run survey and the stale catalogue file are replaced by a rule set that runs on every import. The first real run
  over the 40 bundles on `develop` (see the PR) raised 90 findings: 87 `agent-surface-no-authority` in 14 systems (those
  releases predate the `com.warehouse/authority` declaration) and 3 `a2a-too-many-skills` (amr-fleet-control,
  material-flow-control, process-path-management). That is the rules doing their job, and it is why they ship report-only.
- A surface that declares no authority hides its writes from `agent-write-below-l3` until it declares one; the two rules
  are meant to be read together.
- `agent-write-below-l3` and the name pairing rest on heuristics (the verb list, the word match); both are info-grade when
  they rest on the name alone, and both are one table to extend.
- The write-signal verbs and the exemptions are reviewed in code and config, in a PR, like any rule.
- Declared against live (the live card and tool list through the Agent Router) stays AC-F3, with its own ADR.

## Alternatives considered

- **A new `AGENT_*` code family without `rule`**: workable, but the filter by family (`agent-`, `a2a-`, `context-`) would be a
  naming convention on codes. A `rule` field keeps the code stable and the filter explicit.
- **Fail the import on a missing authority**: rejected for now (report-only per the plan's risk): the bundles in the wild
  would all fail. Promotion to error is a later decision, per rule.
- **Infer the authority from the hints and report nothing**: rejected (ADR 0010): a registry that guesses is worse than one that
  says `unknown`.
- **Exempt MCP-only contexts in code**: rejected: the list needs ADR reasons and changes with the fleet, so it is configuration.
