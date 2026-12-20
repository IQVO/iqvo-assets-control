// A small, safe Markdown renderer for decision records (ADR 0016). It builds React nodes, never
// HTML strings, so nothing a repository holds can inject markup or script (the production CSP
// forbids it anyway): headings, paragraphs, lists (nested), tables, fenced code, quotes, rules,
// and inline code, emphasis and links. Links are http(s) and mailto only; a relative link to a
// sibling record (`0003-slug.md`) and every mention of `ADR 0003` become links to the record's page
// when the caller can resolve it.
import { Fragment, type ReactNode } from "react";
import { SLink } from "../components/ui";

export type MarkdownLinks = {
  /** The page of the record with this four-digit number in the same collection, if there is one. */
  adr?: (number: string) => string | undefined;
};

type Block =
  | { t: "heading"; level: number; text: string }
  | { t: "para"; text: string }
  | { t: "code"; lang: string; text: string }
  | { t: "quote"; lines: string[] }
  | { t: "list"; ordered: boolean; items: string[][] }
  | { t: "table"; head: string[]; align: ("left" | "right" | "center" | undefined)[]; rows: string[][] }
  | { t: "rule" };

const FENCE = /^\s*(```+|~~~+)\s*([\w+-]*)\s*$/;
const HEADING = /^(#{1,6})\s+(.*?)\s*#*\s*$/;
const RULE = /^\s*([-*_])(\s*\1){2,}\s*$/;
const BULLET = /^(\s*)([-*+])\s+(.*)$/;
const ORDERED = /^(\s*)(\d+)[.)]\s+(.*)$/;
const TABLE_SEP = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/;

/** Removes a leading `---` front matter block. */
export function stripFrontMatter(src: string): string {
  const s = src.replace(/\r\n/g, "\n");
  if (!s.startsWith("---\n")) return s;
  const end = s.indexOf("\n---", 4);
  if (end < 0) return s;
  const nl = s.indexOf("\n", end + 4);
  return nl < 0 ? "" : s.slice(nl + 1);
}

function splitRow(line: string): string[] {
  let t = line.trim();
  if (t.startsWith("|")) t = t.slice(1);
  if (t.endsWith("|") && !t.endsWith("\\|")) t = t.slice(0, -1);
  const cells: string[] = [];
  let cur = "";
  let tick = false;
  for (let i = 0; i < t.length; i++) {
    const c = t[i];
    if (c === "`") tick = !tick;
    if (c === "\\" && t[i + 1] === "|") {
      cur += "|";
      i++;
    } else if (c === "|" && !tick) {
      cells.push(cur.trim());
      cur = "";
    } else cur += c;
  }
  cells.push(cur.trim());
  return cells;
}

const indentOf = (l: string) => l.length - l.trimStart().length;

/** Parses lines into blocks. */
export function parseBlocks(lines: string[]): Block[] {
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (!line.trim()) {
      i++;
      continue;
    }
    const fence = FENCE.exec(line);
    if (fence) {
      const body: string[] = [];
      i++;
      while (i < lines.length && !lines[i].trim().startsWith(fence[1].slice(0, 3))) body.push(lines[i++]);
      i++; // the closing fence
      out.push({ t: "code", lang: fence[2], text: body.join("\n") });
      continue;
    }
    const h = HEADING.exec(line);
    if (h) {
      out.push({ t: "heading", level: h[1].length, text: h[2] });
      i++;
      continue;
    }
    if (RULE.test(line)) {
      out.push({ t: "rule" });
      i++;
      continue;
    }
    if (line.trimStart().startsWith(">")) {
      const q: string[] = [];
      while (i < lines.length && lines[i].trimStart().startsWith(">")) q.push(lines[i++].trimStart().replace(/^>\s?/, ""));
      out.push({ t: "quote", lines: q });
      continue;
    }
    if (line.includes("|") && i + 1 < lines.length && TABLE_SEP.test(lines[i + 1]) && lines[i + 1].includes("-")) {
      const head = splitRow(line);
      const align = splitRow(lines[i + 1]).map((c) => (c.startsWith(":") && c.endsWith(":") ? "center" : c.endsWith(":") ? "right" : c.startsWith(":") ? "left" : undefined));
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim() && lines[i].includes("|")) rows.push(splitRow(lines[i++]));
      out.push({ t: "table", head, align, rows });
      continue;
    }
    const b = BULLET.exec(line) ?? ORDERED.exec(line);
    if (b) {
      const ordered = !BULLET.test(line);
      const base = b[1].length;
      const items: string[][] = [];
      while (i < lines.length) {
        const m = (ordered ? ORDERED : BULLET).exec(lines[i]);
        if (m && m[1].length === base) {
          items.push([m[3]]);
          i++;
          continue;
        }
        // a continuation or a nested block: deeper than the marker, or a lazy line right under the item
        const startsBlock = BULLET.test(lines[i]) || ORDERED.test(lines[i]) || HEADING.test(lines[i]) || FENCE.test(lines[i]) || RULE.test(lines[i]) || lines[i].trimStart().startsWith(">");
        const prevBlank = !lines[i - 1]?.trim();
        if (items.length && lines[i].trim() && (indentOf(lines[i]) > base || (!prevBlank && !startsBlock))) {
          items[items.length - 1].push(lines[i].slice(Math.min(indentOf(lines[i]), base + 2)));
          i++;
          continue;
        }
        if (items.length && !lines[i].trim() && i + 1 < lines.length && indentOf(lines[i + 1]) > base && lines[i + 1].trim()) {
          items[items.length - 1].push("");
          i++;
          continue;
        }
        break;
      }
      out.push({ t: "list", ordered, items });
      continue;
    }
    // a paragraph runs to a blank line or the start of another block
    const para: string[] = [];
    while (i < lines.length && lines[i].trim() && !FENCE.test(lines[i]) && !HEADING.test(lines[i]) && !RULE.test(lines[i]) &&
      !lines[i].trimStart().startsWith(">") && !(para.length && (BULLET.test(lines[i]) || ORDERED.test(lines[i])))) {
      if (para.length && lines[i].includes("|") && i + 1 < lines.length && TABLE_SEP.test(lines[i + 1])) break;
      para.push(lines[i++]);
    }
    if (!para.length) para.push(lines[i++]);
    out.push({ t: "para", text: para.map((l) => l.trim()).join(" ") });
  }
  return out;
}

const SAFE_URL = /^(https?:\/\/|mailto:)/i;
const ADR_MENTION = /\bADR[ -]?(\d{4})\b/g;
const SIBLING = /^(?:\.\/)?(\d{4})-[^/#?]+\.md(?:#.*)?$/;

/** Inline spans: code, bold, italic, links; ADR mentions in plain text become links. */
export function renderInline(text: string, links: MarkdownLinks, key = "i"): ReactNode[] {
  const out: ReactNode[] = [];
  const re = /(`+)([^`]|[^`][\s\S]*?[^`])\1(?!`)|\*\*([^*]+?)\*\*|\*([^*\s][^*]*?)\*|\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g;
  let last = 0;
  let n = 0;
  const plain = (s: string) => {
    if (!s) return;
    if (!links.adr) {
      out.push(s);
      return;
    }
    let at = 0;
    for (const m of s.matchAll(ADR_MENTION)) {
      const to = links.adr(m[1]);
      if (!to) continue;
      if (m.index > at) out.push(s.slice(at, m.index));
      out.push(
        <SLink key={`${key}-a${n++}`} to={to}>
          {m[0]}
        </SLink>,
      );
      at = m.index + m[0].length;
    }
    if (at < s.length) out.push(s.slice(at));
  };
  for (const m of text.matchAll(re)) {
    plain(text.slice(last, m.index));
    last = m.index + m[0].length;
    const k = `${key}-${n++}`;
    if (m[2] !== undefined) {
      out.push(
        <code key={k} className="mono">
          {m[2].trim()}
        </code>,
      );
    } else if (m[3] !== undefined) {
      out.push(<strong key={k}>{renderInline(m[3], links, k)}</strong>);
    } else if (m[4] !== undefined) {
      out.push(<em key={k}>{renderInline(m[4], links, k)}</em>);
    } else {
      const label = m[5];
      const href = m[6];
      const sib = SIBLING.exec(href);
      const to = sib ? links.adr?.(sib[1]) : undefined;
      if (to) {
        out.push(
          <SLink key={k} to={to}>
            {renderInline(label, { ...links, adr: undefined }, k)}
          </SLink>,
        );
      } else if (SAFE_URL.test(href)) {
        out.push(
          <a key={k} href={href} target="_blank" rel="noopener noreferrer">
            {renderInline(label, { ...links, adr: undefined }, k)}
          </a>,
        );
      } else {
        // a relative or anchor link points into the repository, not into the registry: keep the words
        out.push(
          <span key={k} title={href}>
            {renderInline(label, links, k)}
          </span>,
        );
      }
    }
  }
  plain(text.slice(last));
  return out;
}

function renderBlocks(blocks: Block[], links: MarkdownLinks, key: string): ReactNode[] {
  return blocks.map((b, i) => {
    const k = `${key}-${i}`;
    switch (b.t) {
      case "heading": {
        const Tag = `h${Math.min(6, Math.max(3, b.level + 1))}` as "h3" | "h4" | "h5" | "h6";
        return <Tag key={k}>{renderInline(b.text, links, k)}</Tag>;
      }
      case "para":
        return <p key={k}>{renderInline(b.text, links, k)}</p>;
      case "code":
        return (
          <pre key={k} className="md__code">
            <code>{b.text}</code>
          </pre>
        );
      case "quote":
        return <blockquote key={k}>{renderBlocks(parseBlocks(b.lines), links, k)}</blockquote>;
      case "rule":
        return <hr key={k} />;
      case "list": {
        const Tag = b.ordered ? "ol" : "ul";
        return (
          <Tag key={k}>
            {b.items.map((lines, j) => {
              const [first, ...rest] = lines;
              const sub = parseBlocks(rest);
              return (
                <li key={`${k}-${j}`}>
                  {renderInline(first, links, `${k}-${j}`)}
                  {sub.length > 0 && <Fragment>{renderBlocks(sub, links, `${k}-${j}`)}</Fragment>}
                </li>
              );
            })}
          </Tag>
        );
      }
      case "table":
        return (
          <div key={k} className="md__table tbl-wrap">
            <table className="tbl">
              <thead>
                <tr>
                  {b.head.map((c, j) => (
                    <th key={j} style={{ textAlign: b.align[j] }}>
                      {renderInline(c, links, `${k}-h${j}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {b.rows.map((r, j) => (
                  <tr key={j}>
                    {b.head.map((_, c) => (
                      <td key={c} style={{ textAlign: b.align[c] }}>
                        {renderInline(r[c] ?? "", links, `${k}-${j}-${c}`)}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        );
    }
  });
}

/** The record's text as page content. Its first level-1 heading (the title) is dropped: the page header shows it. */
export function Markdown({ source, links = {} }: { source: string; links?: MarkdownLinks }) {
  const lines = stripFrontMatter(source).split("\n");
  const first = lines.findIndex((l) => l.trim());
  if (first >= 0 && /^#\s/.test(lines[first])) lines.splice(first, 1);
  return <div className="md">{renderBlocks(parseBlocks(lines), links, "md")}</div>;
}
