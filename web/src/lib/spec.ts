// Pure helpers of the specification pages (/systems/:id/openapi|asyncapi|mcp|agents, ADR 0008):
// which document kinds a page shows, $ref resolution, the MCP primitives with their authority, and a tiny YAML/JSON
// tokenizer for the raw view. No DOM.
import type { SpecificationDocumentRef, SpecificationKind } from "../api/types";

export type Obj = Record<string, unknown>;
export const isObj = (v: unknown): v is Obj => typeof v === "object" && v !== null && !Array.isArray(v);
export const obj = (v: unknown): Obj => (isObj(v) ? v : {});
export const arr = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
export const str = (v: unknown): string => (typeof v === "string" ? v : typeof v === "number" || typeof v === "boolean" ? String(v) : "");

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

/** The documents of the page's first kind, the bundle's first (the API lists them so). */
export function documentsOf(items: SpecificationDocumentRef[], kind: SpecificationKind): SpecificationDocumentRef[] {
  return items.filter((d) => d.kind === kind).sort((a, b) => (a.source === b.source ? 0 : a.source === "bundle" ? -1 : 1));
}

/** Resolves a local JSON pointer `#/a/b~1c` against the document root. */
export function resolveRef(root: unknown, ref: string): unknown {
  if (!ref.startsWith("#/")) return undefined;
  let cur: unknown = root;
  for (const raw of ref.slice(2).split("/")) {
    const key = decodeURIComponent(raw).replace(/~1/g, "/").replace(/~0/g, "~");
    if (!isObj(cur) && !Array.isArray(cur)) return undefined;
    cur = (cur as Obj)[key];
  }
  return cur;
}

export const refName = (ref: string) => ref.split("/").pop() ?? ref;

/** Follows $ref chains (at most 16 hops) to the object they name. */
export function deref(root: unknown, v: unknown): Obj {
  let cur = v;
  for (let i = 0; i < 16 && isObj(cur) && typeof cur.$ref === "string"; i++) cur = resolveRef(root, cur.$ref);
  return obj(cur);
}

// ---------- MCP ----------

export type Authority = { level: string; declared: boolean };
export const AUTHORITY_KEY = "com.warehouse/authority";

export type McpTool = { name: string; title: string; description: string; authority: Authority; readOnly: boolean; destructive?: boolean; idempotent?: boolean; openWorld?: boolean; inputSchema?: unknown; outputSchema?: unknown };

/** A tool's authority: its declared `_meta` level, else L1 for a read-only hint and L3 otherwise (derived). */
export function toolAuthority(t: Obj): Authority {
  const declared = str(obj(t._meta)[AUTHORITY_KEY]);
  if (declared) return { level: declared, declared: true };
  return { level: obj(t.annotations).readOnlyHint === true ? "L1" : "L3", declared: false };
}

const hint = (v: unknown) => (typeof v === "boolean" ? v : undefined);

export function mcpTools(primitives: unknown): McpTool[] {
  return arr(obj(primitives).tools).map((x) => {
    const t = obj(x);
    const a = obj(t.annotations);
    return { name: str(t.name), title: str(t.title) || str(a.title), description: str(t.description), authority: toolAuthority(t), readOnly: a.readOnlyHint === true, destructive: hint(a.destructiveHint), idempotent: hint(a.idempotentHint), openWorld: hint(a.openWorldHint), inputSchema: t.inputSchema, outputSchema: t.outputSchema };
  });
}

// ---------- raw view ----------

export type Token = { k: "key" | "str" | "num" | "bool" | "null" | "punct" | "comment" | "plain"; v: string };

const JSON_RE = /("(?:[^"\\]|\\.)*")(\s*:)?|(-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)|(true|false)|(null)|([{}[\],:])|(\s+)|([^\s"{}[\],:]+)/g;

function jsonLine(line: string): Token[] {
  const out: Token[] = [];
  for (const m of line.matchAll(JSON_RE)) {
    if (m[1] !== undefined) {
      out.push({ k: m[2] ? "key" : "str", v: m[1] });
      if (m[2]) out.push({ k: "punct", v: m[2] });
    } else if (m[3] !== undefined) out.push({ k: "num", v: m[3] });
    else if (m[4] !== undefined) out.push({ k: "bool", v: m[4] });
    else if (m[5] !== undefined) out.push({ k: "null", v: m[5] });
    else if (m[6] !== undefined) out.push({ k: "punct", v: m[6] });
    else out.push({ k: "plain", v: m[0] });
  }
  return out;
}

function yamlScalar(v: string): Token["k"] {
  const t = v.trim();
  if (/^(true|false|yes|no|on|off)$/i.test(t)) return "bool";
  if (/^(null|~)$/i.test(t)) return "null";
  if (/^-?\d+(\.\d+)?$/.test(t)) return "num";
  return "str";
}

function yamlLine(line: string): Token[] {
  const out: Token[] = [];
  const m = /^(\s*)(- )?(?:((?:"[^"]*"|'[^']*'|[^\s#:'"][^#:]*?))(:)(?=\s|$))?(.*)$/.exec(line);
  if (!m) return [{ k: "plain", v: line }];
  const [, indent, dash, key, colon, rest] = m;
  if (indent) out.push({ k: "plain", v: indent });
  if (dash) out.push({ k: "punct", v: dash });
  if (key !== undefined) {
    out.push({ k: "key", v: key });
    out.push({ k: "punct", v: colon });
  }
  const hash = rest.search(/(^|\s)#/);
  const value = hash >= 0 ? rest.slice(0, hash) : rest;
  const comment = hash >= 0 ? rest.slice(hash) : "";
  if (value.trim().startsWith("#") || (key === undefined && !dash && line.trim().startsWith("#"))) return [...out, { k: "comment", v: rest }];
  if (value) {
    const lead = value.match(/^\s*/)![0];
    if (lead) out.push({ k: "plain", v: lead });
    const body = value.slice(lead.length);
    if (body) out.push({ k: /^[|>][-+]?$/.test(body.trim()) || /^[{[]/.test(body) ? "punct" : yamlScalar(body), v: body });
  }
  if (comment) out.push({ k: "comment", v: comment });
  return out;
}

/** Tokenizes a document line by line for the raw view (good enough to colour, never to parse). */
export function highlight(text: string, lang: "yaml" | "json"): Token[][] {
  return text.split("\n").map((l) => (lang === "json" ? jsonLine(l) : yamlLine(l)));
}

export const langOf = (mediaType: string): "yaml" | "json" => (mediaType.endsWith("json") ? "json" : "yaml");

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KiB`;
  return `${(n / 1024 / 1024).toFixed(1)} MiB`;
}
