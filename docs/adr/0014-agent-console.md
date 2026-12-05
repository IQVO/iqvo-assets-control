---
id: 0014-agent-console
slug: /adr/0014-agent-console
title: "14. Agent console: the browser is an A2A client"
sidebar_label: "14. Agent console"
sidebar_position: 14
description: "The web UI talks to the fleet's A2A agents itself, over JSON-RPC with the official A2A JS SDK, through the
  deployment's agent edge at <a2aBaseUrl>/<system>. Same contract on k3s (Agent Router + CORS) and Docker Compose (the
  edge, same origin). The registry's backends gain no outbound call."
---

# 0014. Agent console: the browser is an A2A client

## Status

Accepted (2026-12-05). Extends ADR 0010 (the agent registry gets a live view of the agents it lists). Nothing is replaced.

## Context

ADR 0010 made the registry list every MCP tool and A2A skill of the fleet with its declared authority, and gave the
registry its own read-only agent. People could read those surfaces but not try them: asking an agent something meant
a hand-written JSON-RPC call against a port-forward. The owner wants a UI experience that consumes the agents, every
A2A agent in the registry and not only this one, and wants it to work the same on the k3s cluster and on the Docker
Compose deployment (the public VPS copy runs on Compose).

Three shapes were weighed. A REST relay in `cmd/api` would keep browsers off A2A but make the registry's api an A2A
client of every context (rule 4, outbound calls to siblings) and hide the protocol the page exists to show. Calling the
REST twins of the skills would not consume an agent at all. The owner chose the browser as the A2A client.

## Decision

1. **The browser speaks A2A.** The Agent console (`/agents`, `/agents/:system`) uses the official A2A JS SDK
   (`@a2a-js/sdk`, protocol 1.0, JSON-RPC binding; the fleet's servers are `a2aproject/a2a-go/v2`) in a lazy chunk.
   `cmd/api`, `cmd/mcp` and `cmd/a2a` gain no outbound call and no new endpoint; the registry still reads no runtime
   state. The console is the one page that talks to running agents, and it says so.
2. **One address contract, every deployment.** The UI reaches the agent of system `<id>` at `<a2aBaseUrl>/<id>`
   (JSON-RPC at that URL, the card at `<that>/.well-known/agent-card.json`): the fleet's public path `/api/a2a/<context>`
   (fleet A2A rule, infra ADR 0014). `a2aBaseUrl` is runtime config (`/config.json`, chart `web.config.a2aBaseUrl`);
   absent means the console is off and says so.
   - k3s: `http://localhost:8010/api/a2a`, the Agent Router's localhost edge. The page (`http://localhost`) is another
     origin, so the Agent Router grants CORS to the web origin (warehouse-infra, amending its ADR 0014) and the chart's
     CSP `connect-src` adds the origin of an absolute `a2aBaseUrl`, as it does for `apiBaseUrl`.
   - Docker Compose (this repo and the VPS copy): `/api/a2a` on the page's own origin. The edge proxies
     `/api/a2a/iqvo-assets-control/` to the `a2a` service, prefix stripped, so no CORS and the image's CSP `'self'`
     holds. Agents that do not run in that deployment answer 404 at the edge and the console shows them unreachable.
3. **The transport URL is the edge, never the card's.** Fleet cards advertise in-cluster addresses
   (`http://<ctx>-a2a.warehouse-systems.svc.cluster.local:8093/`) that a browser cannot reach. The console fetches the
   live card through the edge and binds the JSON-RPC transport to the edge URL; it shows the advertised URL as a fact.
4. **Which agents.** The list comes from the snapshot (`GET /v1/agent-surfaces?kind=a2a-skill`, grouped by system) with
   each skill's declared authority. The released card (`/v1/systems/{id}/specifications/a2a`) and the live card are
   both shown; skills the live card adds or drops are labelled, never reconciled. Versions are shown, not compared
   (fleet cards carry their image tag, the snapshot the bundle's release number).
5. **Authority gates the send, in the client** (fleet agent-authority rule: an unauthenticated endpoint cannot verify a
   human, so the confirmation lives in the client). A skill that declares `L1` or `L2` sends at once. `L3`, `L4` and an
   undeclared authority (`unknown`, which may be a write) need an explicit confirmation naming the system, the skill and
   the level before the message leaves. Free text with no skill chosen counts as the agent's highest declared level.
6. **Messages follow the fleet convention** without baking it into the protocol layer: the composer pre-fills a Data
   part `{"skill": <id>, "arguments": {...}}` from the skill's first card example; a plain Text part is also possible.
   Answers render per part (data as JSON, text as text, an RFC 7807 `problem` highlighted); a Task answer shows its
   state and artifacts and is polled with `GetTask` until terminal. One `contextId` per conversation, reset on demand.
7. **No auth** (fleet decision 2026-09-11): the SDK client sends no credentials and the CORS grant allows none.

## Consequences

- The console works wherever the edge routes the agent: on k3s every deployed agent, on Compose only this registry's.
- Infra: the Agent Router gets one CORS policy for the web origin, which also covers MCP routes on that Gateway; the
  app's helm-values enable `a2a` and set `web.config.a2aBaseUrl`. Compose gains an `a2a` service and an edge location.
- A write skill (L3, or undeclared) can now be executed from a browser after one confirmation. That is the fleet's
  posture (no auth); the confirmation and the visible authority are the guard, as for the ops agent.
- The console chunk with the SDK (~140 kB, ~30 kB gzipped) loads only on the console routes.
