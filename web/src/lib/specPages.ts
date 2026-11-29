// The specification pages of a system (ADR 0008) and the document kinds each shows: apart from
// lib/spec.ts so the eager system and service pages (their header links) do not carry the viewers'
// helpers.
import type { SpecificationKind } from "../api/types";

export type SpecPage = "openapi" | "asyncapi" | "mcp" | "agents";
export const SPEC_PAGES: { id: SpecPage; label: string; kinds: SpecificationKind[] }[] = [
  { id: "openapi", label: "OpenAPI", kinds: ["openapi"] },
  { id: "asyncapi", label: "AsyncAPI", kinds: ["asyncapi"] },
  { id: "mcp", label: "MCP", kinds: ["mcp-server-card", "mcp-primitives"] },
  { id: "agents", label: "Agents (A2A)", kinds: ["a2a-agent-card"] },
];
export const isSpecPage = (p: string | undefined): p is SpecPage => SPEC_PAGES.some((x) => x.id === p);
export const specPage = (p: SpecPage) => SPEC_PAGES.find((x) => x.id === p)!;

/** The page that renders the specification of a service kind. */
export function pageForServiceKind(kind: string): SpecPage | undefined {
  return ({ api: "openapi", events: "asyncapi", mcp: "mcp", a2a: "agents" } as Record<string, SpecPage>)[kind];
}
