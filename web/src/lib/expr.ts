// Kiali-style Find / Hide expressions for the graph toolbar.
//
//   expr    := clause (("and" | "or" | "&&" | "||") clause)*      (and binds tighter)
//   clause  := ["!" | "not "] field op value | field | text
//   op      := = | != | > | >= | < | <= | ~ (contains) | !~
//
// Node fields: name (id or label), id, label, domain, kind, classification,
// type (application|domain|event), inbound, outbound, rank, findings.
// Edge fields: technology (tech), provenance (prov), weight, from, to.
// Bare words ("node", "edge", "orphan" ...) are presence tests on boolean
// flags; any other bare text matches id/label by substring. Matching is case-
// insensitive. Unknown fields never match (and are reported by parse()).
export type Subject = Record<string, string | number | boolean | string[] | undefined>;

type Cmp = { kind: "cmp"; field: string; op: string; value: string; neg: boolean };
type Text = { kind: "text"; text: string; neg: boolean };
type Clause = Cmp | Text;
export type Expr = { or: Clause[][] } | null;

export const NODE_FIELDS = ["name", "id", "label", "domain", "kind", "classification", "type", "inbound", "outbound", "rank", "findings"];
export const EDGE_FIELDS = ["technology", "tech", "provenance", "prov", "weight", "from", "to"];
const ALIASES: Record<string, string> = { tech: "technology", prov: "provenance", ns: "domain", namespace: "domain", app: "name" };
const KNOWN = new Set([...NODE_FIELDS, ...EDGE_FIELDS, ...Object.keys(ALIASES), "node", "edge", "orphan", "attention"]);

export type ParseResult = { expr: Expr; errors: string[] };

export function parse(input: string): ParseResult {
  const src = input.trim();
  if (!src) return { expr: null, errors: [] };
  const errors: string[] = [];
  const groups = src.split(/\s+(?:or|\|\|)\s+/i).map((g) => g.split(/\s+(?:and|&&)\s+/i));
  const or = groups.map((ands) =>
    ands.map((raw): Clause => {
      let s = raw.trim();
      let neg = false;
      if (s.startsWith("!") && !s.startsWith("!=")) {
        neg = true;
        s = s.slice(1).trim();
      } else if (/^not\s+/i.test(s)) {
        neg = true;
        s = s.replace(/^not\s+/i, "");
      }
      const m = /^([a-zA-Z]+)\s*(!=|>=|<=|!~|=|>|<|~)\s*(.+)$/.exec(s);
      if (m) {
        const field = (ALIASES[m[1].toLowerCase()] ?? m[1].toLowerCase()).trim();
        if (!KNOWN.has(field)) errors.push(`unknown field "${m[1]}"`);
        return { kind: "cmp", field, op: m[2], value: m[3].trim().replace(/^["']|["']$/g, "").toLowerCase(), neg };
      }
      return { kind: "text", text: s.toLowerCase(), neg };
    }),
  );
  return { expr: { or }, errors };
}

function value(subject: Subject, field: string): Subject[string] {
  if (field === "name") return [subject.id, subject.label].filter(Boolean).join(" ");
  return subject[field];
}

function test(c: Clause, s: Subject): boolean {
  if (c.kind === "text") {
    const flag = s[c.text];
    if (typeof flag === "boolean") return flag;
    if (KNOWN.has(c.text) && flag === undefined) return false;
    return `${s.id ?? ""} ${s.label ?? ""}`.toLowerCase().includes(c.text);
  }
  const v = value(s, c.field);
  if (v === undefined) return false;
  if (Array.isArray(v)) {
    const xs = v.map((x) => x.toLowerCase());
    switch (c.op) {
      case "=":
      case "~":
        return xs.some((x) => (c.op === "=" ? x === c.value : x.includes(c.value)));
      case "!=":
      case "!~":
        return !xs.some((x) => (c.op === "!=" ? x === c.value : x.includes(c.value)));
      default:
        return false;
    }
  }
  if (typeof v === "number") {
    const n = Number(c.value);
    if (Number.isNaN(n)) return false;
    switch (c.op) {
      case "=":
        return v === n;
      case "!=":
        return v !== n;
      case ">":
        return v > n;
      case ">=":
        return v >= n;
      case "<":
        return v < n;
      case "<=":
        return v <= n;
      default:
        return false;
    }
  }
  const sv = String(v).toLowerCase();
  switch (c.op) {
    case "=":
      return c.field === "name" ? sv.split(" ").includes(c.value) : sv === c.value;
    case "!=":
      return c.field === "name" ? !sv.split(" ").includes(c.value) : sv !== c.value;
    case "~":
      return sv.includes(c.value);
    case "!~":
      return !sv.includes(c.value);
    default:
      return false;
  }
}

export function matches(expr: Expr, s: Subject): boolean {
  if (!expr) return false;
  return expr.or.some((ands) => ands.every((c) => test(c, s) !== c.neg));
}
