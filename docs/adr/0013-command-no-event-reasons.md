---
id: 0013-command-no-event-reasons
slug: /adr/0013-command-no-event-reasons
title: "13. Why a command raises no event"
sidebar_label: "13. Why a command raises no event"
sidebar_position: 13
description: "The x-no-event-reason OpenAPI extension: the command-side twin of x-no-consumer-reason. Declared by the
  producer, read by the registry; retired and deprecated operations are skipped by the no-outcome hot spot."
---

# 0013. Why a command raises no event

## Status

Accepted (2026-12-04). Extends ADR 0002 (a new derivation input) and ADR 0004 (one field on a message). Nothing else is replaced.

## Context

The event storming view flags a command that triggers no declared event as a `no-outcome` hot spot ("what changes when it
is called?"). On 2026-12-04 it listed 21 commands. Reading the producers showed three different causes: operations that
are retired (they answer 410) or always refused (405), so they can never raise an event; commands that change local state
only and say so in their own contract ("No event is raised", "publishes no domain event, see ADR-0014"); and commands
that do publish events but belong to contexts with no System Assets bundle, so the registry cannot link them. Only the
third is a gap in the registry's data. Inventing events for the first two would corrupt the contract.

## Decision

1. A producer declares the reason on the OpenAPI operation: `x-no-event-reason: "<why this write raises no event>"`
   (non-empty text, one or two sentences). It mirrors `x-no-consumer-reason` on events: native in the producer's spec,
   authored where the contract lives.
2. An operation marked `x-retired: true` or `deprecated: true` carries an implied reason (retired or frozen); it needs no
   extension.
3. The registry reads the reason from the asset's OpenAPI document into `Message.noEventReason` (REST and MCP, optional
   string). The `no-outcome` hot spot skips a command with a reason; the message page shows it. A command with a trigger
   is unaffected, and a command with neither stays a hot spot: the finding keeps meaning "undeclared".
4. The reason never creates a trigger, a flow step or a dependency. It only silences the hot spot.

## Consequences

- Producers add the extension in their next contract PR; until a bundle carrying it is imported, the hot spot stays.
- Not read from the catalog: the generator drops `x-` extensions, so the source is the bundle's OpenAPI document.
- Unreasoned commands in contexts with a bundle remain the work list; contexts without a bundle are a separate onboarding
  task.
