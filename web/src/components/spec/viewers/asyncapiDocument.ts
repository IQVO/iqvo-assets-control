// An AsyncAPI document the official viewer (@asyncapi/react-component, its parser-less build) can
// render, built WITHOUT the parser's validation step. `Parser.parse` validates with Spectral and
// Ajv, and Ajv compiles every schema with `new Function`: the production CSP has no 'unsafe-eval',
// so that path cannot run in the browser (ADR 0008). The registry shows published documents, it
// does not validate them (the producing repository's CI did), so this module does what `parse`
// does after validation, with the parser's own models and custom operations:
//   1. dereference the local `$ref`s into one object graph (a recursive schema becomes a cycle,
//      as the parser's resolver leaves it),
//   2. applyUniqueIds, createAsyncAPIDocument, the x-parser-spec-parsed / api-version markers,
//   3. checkCircularRefs, applyTraits (2.x and 3.x) and anonymousNaming.
// Nothing here evaluates code.
import type { AsyncAPIDocumentInterface } from "@asyncapi/parser";
import { createAsyncAPIDocument } from "@asyncapi/parser/esm/document";
import { ParserAPIVersion } from "@asyncapi/parser/esm/models";
import { applyUniqueIds } from "@asyncapi/parser/esm/custom-operations/apply-unique-ids";
import { applyTraitsV2, applyTraitsV3 } from "@asyncapi/parser/esm/custom-operations/apply-traits";
import { anonymousNaming } from "@asyncapi/parser/esm/custom-operations/anonymous-naming";
import { checkCircularRefs } from "@asyncapi/parser/esm/custom-operations/check-circular-refs";
import { xParserApiVersion, xParserSpecParsed } from "@asyncapi/parser/esm/constants";
import { createDetailedAsyncAPI, setExtension } from "@asyncapi/parser/esm/utils";

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj => typeof v === "object" && v !== null && !Array.isArray(v);

function pointer(root: unknown, ref: string): unknown {
  let cur: unknown = root;
  for (const raw of ref.slice(2).split("/")) {
    const key = decodeURIComponent(raw).replace(/~1/g, "/").replace(/~0/g, "~");
    if (Array.isArray(cur)) cur = cur[Number(key)];
    else if (isObj(cur)) cur = cur[key];
    else return undefined;
  }
  return cur;
}

/**
 * A deep copy of `doc` with every local `$ref` replaced by the object it names. Each target is
 * copied once and shared (the components entry and every use are one object), so a schema that refers to itself becomes a cycle in the graph (the
 * viewer marks it "circular"). An external or broken reference stays a `$ref`.
 */
export function dereference(doc: unknown): Obj {
  const copies = new Map<object, unknown>();
  const walk = (v: unknown): unknown => {
    if (!isObj(v) && !Array.isArray(v)) return v;
    if (isObj(v) && typeof v.$ref === "string" && v.$ref.startsWith("#/")) {
      const target = pointer(doc, v.$ref);
      return target === undefined ? { ...v } : walk(target);
    }
    const seen = copies.get(v);
    if (seen !== undefined) return seen;
    if (Array.isArray(v)) {
      const out: unknown[] = [];
      copies.set(v, out);
      for (const x of v) out.push(walk(x));
      return out;
    }
    // registered before the children are walked, so a reference back into the chain closes a cycle
    const out: Obj = {};
    copies.set(v, out);
    for (const [k, x] of Object.entries(v)) out[k] = walk(x);
    return out;
  };
  return walk(doc) as Obj;
}

/** The viewer's document, or the error that made it impossible (an unsupported version). */
export function toViewerDocument(json: unknown): AsyncAPIDocumentInterface {
  const parsed = dereference(json);
  if (typeof parsed.asyncapi !== "string") throw new Error("not an AsyncAPI document: no `asyncapi` version field");
  applyUniqueIds(parsed);
  const detailed = createDetailedAsyncAPI(parsed as unknown as Parameters<typeof createDetailedAsyncAPI>[0], json as Parameters<typeof createDetailedAsyncAPI>[1]);
  const document = createAsyncAPIDocument(detailed);
  setExtension(xParserSpecParsed, true, document);
  setExtension(xParserApiVersion, ParserAPIVersion, document);
  checkCircularRefs(document);
  if (detailed.semver.major === 2) applyTraitsV2(detailed.parsed as Parameters<typeof applyTraitsV2>[0]);
  else applyTraitsV3(detailed.parsed as Parameters<typeof applyTraitsV3>[0]);
  anonymousNaming(document);
  return document;
}
