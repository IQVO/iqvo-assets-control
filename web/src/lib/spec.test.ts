import { describe, expect, it } from "vitest";
import { dereference, toViewerDocument } from "../components/spec/viewers/asyncapiDocument";
import { specificationBody, specificationRefs, SAMPLE_SYSTEM } from "../mocks/specs";
import { cspNonce } from "./cspNonce";
import { documentsOf, formatBytes, highlight, isSpecPage, mcpTools, pageForServiceKind, toolAuthority } from "./spec";
import { readTokens, TOKEN_FALLBACK } from "./tokens";

describe("specification pages", () => {
  it("knows its four pages and the page of a service kind", () => {
    expect(["openapi", "asyncapi", "mcp", "agents"].every(isSpecPage)).toBe(true);
    expect(isSpecPage("swagger")).toBe(false);
    expect(isSpecPage(undefined)).toBe(false);
    expect(pageForServiceKind("mcp")).toBe("mcp");
    expect(pageForServiceKind("a2a")).toBe("agents");
  });

  it("picks the documents of a kind, the bundle's before the ecosystem copy", () => {
    const refs = specificationRefs(SAMPLE_SYSTEM) as unknown as Parameters<typeof documentsOf>[0];
    expect(documentsOf(refs, "openapi").map((d) => d.source)).toEqual(["bundle"]);
    expect(documentsOf(refs, "mcp-primitives")).toHaveLength(1);
    expect(specificationRefs("dock-scheduling")).toEqual([]);
    expect(specificationBody("dock-scheduling", "openapi")).toBeUndefined();
  });

  it("formats sizes and tokenizes the raw view", () => {
    expect(formatBytes(548)).toBe("548 B");
    expect(formatBytes(196005)).toMatch(/KiB$/);
    const lines = highlight('a: "x"\nb: 1', "yaml");
    expect(lines).toHaveLength(2);
    expect(lines[0].some((t) => t.k === "key")).toBe(true);
    expect(lines[1].some((t) => t.k === "num")).toBe(true);
  });
});

describe("MCP primitives", () => {
  it("reads a declared authority, else derives L1 from readOnlyHint", () => {
    expect(toolAuthority({ _meta: { "com.warehouse/authority": "L2" } })).toEqual({ level: "L2", declared: true });
    expect(toolAuthority({ annotations: { readOnlyHint: true } })).toMatchObject({ level: "L1", declared: false });
    const [t] = mcpTools(specificationBody(SAMPLE_SYSTEM, "mcp-primitives"));
    expect(t).toMatchObject({ name: "check_availability", readOnly: true, idempotent: true });
    expect(mcpTools(undefined)).toEqual([]);
  });
});

describe("AsyncAPI viewer document (no parser, no eval)", () => {
  it("dereferences into one shared object per target and closes recursive references as cycles", () => {
    const doc = {
      components: {
        schemas: {
          Node: { type: "object", properties: { child: { $ref: "#/components/schemas/Node" }, tag: { $ref: "#/components/schemas/Tag" } } },
          Tag: { type: "string" },
        },
      },
      use: { $ref: "#/components/schemas/Tag" },
      broken: { $ref: "#/components/schemas/Missing" },
    };
    const out = dereference(doc) as { components: { schemas: Record<string, { properties?: Record<string, unknown> }> }; use: unknown; broken: unknown };
    const node = out.components.schemas.Node;
    expect(node.properties?.child).toBe(node);
    expect(out.use).toBe(out.components.schemas.Tag);
    expect(out.broken).toEqual({ $ref: "#/components/schemas/Missing" });
    expect(doc.use).toEqual({ $ref: "#/components/schemas/Tag" });
  });

  it("builds a parsed 2.x document with the parser's models: channels, operations, named messages", () => {
    const d = toViewerDocument(specificationBody(SAMPLE_SYSTEM, "asyncapi"));
    expect(d.version()).toBe("2.6.0");
    expect(d.channels().all().map((c) => c.address())).toEqual(["inventory-storage.events"]);
    const msgs = d.messages().all();
    expect(msgs.map((m) => m.name())).toEqual(["ItemStowed"]);
    expect(msgs[0].payload()?.properties()?.sku?.type()).toBe("string");
    expect(d.json()["x-parser-spec-parsed"]).toBe(true);
  });

  it("builds a 3.x document and refuses something that is not AsyncAPI", () => {
    const v3 = {
      asyncapi: "3.0.0",
      info: { title: "t", version: "1" },
      channels: { c: { address: "c.events", messages: { M: { $ref: "#/components/messages/M" } } } },
      operations: { send: { action: "send", channel: { $ref: "#/channels/c" } } },
      components: { messages: { M: { payload: { type: "object" } } } },
    };
    const d = toViewerDocument(v3);
    expect(d.operations().all().map((o) => o.action())).toEqual(["send"]);
    expect(() => toViewerDocument({ openapi: "3.0.3" })).toThrow(/not an AsyncAPI document/);
  });
});

describe("CSP nonce and tokens", () => {
  it("reads the nonce nginx substituted and treats the placeholder as none", () => {
    const doc = document.implementation.createHTMLDocument("t");
    expect(cspNonce(doc)).toBeUndefined();
    doc.head.innerHTML = '<meta name="sc-nonce" content="__CSP_NONCE__">';
    expect(cspNonce(doc)).toBeUndefined();
    doc.head.innerHTML = '<meta name="sc-nonce" content="3e3a8dbd62238acc2d3c20c6a7f9b27b">';
    expect(cspNonce(doc)).toBe("3e3a8dbd62238acc2d3c20c6a7f9b27b");
  });

  it("falls back to app.css's values when the stylesheet is not loaded", () => {
    expect(readTokens()).toEqual(TOKEN_FALLBACK);
  });
});
