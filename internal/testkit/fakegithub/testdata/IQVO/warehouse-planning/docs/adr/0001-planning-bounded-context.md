---
id: 0001-planning-bounded-context
slug: /adr/0001-planning-bounded-context
title: "1. warehouse-planning is a bounded context"
description: "Planning turns demand into per-shift capacity plans and publishes them as Published Language; it never calls a sibling context."
---

# 0001. warehouse-planning is a bounded context

## Status

Accepted (2026-11-01).

## Context

Capacity is planned per shift from demand forecasts held elsewhere. Planning must stay usable when a sibling context is down.

## Decision

Create the context, with its own store and a Published Language of plan events.
