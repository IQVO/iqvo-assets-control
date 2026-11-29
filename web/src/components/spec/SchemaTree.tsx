// An expandable JSON Schema tree (MCP tool input and output schemas): one row per
// property with its type, constraints and description; objects, arrays and allOf/oneOf/anyOf
// expand (native <details>, children rendered only once opened); local $refs are resolved
// against the document and a recursive one is shown, never followed.
import { useState, type ReactNode } from "react";
import { arr, deref, isObj, obj, refName, str, type Obj } from "../../lib/spec";

function typeLabel(s: unknown): string {
  const so = obj(s);
  if (typeof so.$ref === "string") return refName(so.$ref);
  const t = Array.isArray(so.type) ? so.type.map(str).join(" | ") : str(so.type);
  if (t === "array") return `${typeLabel(so.items) || "any"}[]`;
  if (t) return so.format ? `${t} (${str(so.format)})` : t;
  if (arr(so.allOf).length) return "allOf";
  if (arr(so.oneOf).length) return "oneOf";
  if (arr(so.anyOf).length) return "anyOf";
  if (isObj(so.properties)) return "object";
  return "";
}

function constraints(so: Obj): string[] {
  const out: string[] = [];
  if (so.const !== undefined) out.push(`const ${JSON.stringify(so.const)}`);
  if (Array.isArray(so.enum)) out.push(`enum ${so.enum.map((v) => JSON.stringify(v)).join(", ")}`);
  for (const k of ["minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "minLength", "maxLength", "minItems", "maxItems", "pattern"]) {
    if (so[k] !== undefined && typeof so[k] !== "boolean") out.push(`${k} ${str(so[k])}`);
  }
  if (so.default !== undefined) out.push(`default ${JSON.stringify(so.default)}`);
  if (so.nullable === true) out.push("nullable");
  if (so.readOnly === true) out.push("read-only");
  if (so.deprecated === true) out.push("deprecated");
  return out;
}

type Child = { name: string; schema: unknown; required?: boolean; note?: string };

function childrenOf(s: Obj): Child[] {
  const req = new Set(arr(s.required).map(str));
  const out: Child[] = Object.entries(obj(s.properties)).map(([name, schema]) => ({ name, schema, required: req.has(name) }));
  if (s.items !== undefined && str(s.type) === "array") out.push({ name: "[ ]", schema: s.items, note: "items" });
  for (const k of ["allOf", "oneOf", "anyOf"]) arr(s[k]).forEach((x, i) => out.push({ name: `${k}[${i}]`, schema: x, note: typeLabel(x) }));
  if (isObj(s.additionalProperties)) out.push({ name: "{ * }", schema: s.additionalProperties, note: "additional properties" });
  return out;
}

export function SchemaTree({ schema, root, name, required, depth = 0, path = [] }: { schema: unknown; root: unknown; name?: string; required?: boolean; depth?: number; path?: string[] }) {
  const ref = str(obj(schema).$ref);
  const recursive = ref !== "" && path.includes(ref);
  const s = deref(root, schema);
  const kids = recursive ? [] : childrenOf(s);
  const [open, setOpen] = useState(depth < 1);
  const head: ReactNode = (
    <span className="stree__head">
      {name !== undefined && <span className="stree__name">{name}</span>}
      {required && (
        <span className="stree__req" title="required">
          required
        </span>
      )}
      <span className="stree__type">{typeLabel(schema) || "any"}</span>
      {recursive && <span className="stree__note">recursive: see above</span>}
      {constraints(s).map((c) => (
        <span key={c} className="stree__cons">
          {c}
        </span>
      ))}
      {str(s.description) && <span className="stree__desc">{str(s.description)}</span>}
    </span>
  );
  if (!kids.length) return <div className={`stree__row${depth === 0 ? " stree--root" : ""}`}>{head}</div>;
  return (
    <details className={`stree${depth === 0 ? " stree--root" : ""}`} open={open} onToggle={(e) => setOpen((e.currentTarget as HTMLDetailsElement).open)}>
      <summary>{head}</summary>
      {open && (
        <div className="stree__kids">
          {kids.map((k) => (
            <SchemaTree key={k.name} schema={k.schema} root={root} name={k.name} required={k.required} depth={depth + 1} path={ref ? [...path, ref] : path} />
          ))}
        </div>
      )}
    </details>
  );
}

export function Prose({ text, className }: { text?: string; className?: string }) {
  if (!text?.trim()) return null;
  return (
    <div className={`spec-prose${className ? ` ${className}` : ""}`}>
      {text
        .trim()
        .split(/\n\s*\n/)
        .map((p, i) => (
          <p key={i}>{p.replace(/\s*\n\s*/g, " ")}</p>
        ))}
    </div>
  );
}
