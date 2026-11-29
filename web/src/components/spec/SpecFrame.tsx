// The frame every specification view shares: the document header (source,
// version, digest, integrity, size, download) with the raw / rendered switch, the raw view
// (syntax-highlighted, copy, download) and the empty state of a kind the system does not publish.
import { useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { seg } from "../../api/client";
import { useRawText, useRawUrl } from "../../api/specs";
import type { SpecificationDocumentRef } from "../../api/types";
import { formatBytes, highlight, langOf } from "../../lib/spec";
import { Async, SLink } from "../ui";

const SOURCE_LABEL: Record<string, string> = { bundle: "System Assets bundle", ecosystem: "EventCatalog copy" };
const INTEGRITY_TITLE: Record<string, string> = {
  verified: "SHA256SUMS of the bundle lists this digest",
  mismatch: "SHA256SUMS lists another digest: a SPECIFICATION_DIGEST_MISMATCH finding",
  unlisted: "SHA256SUMS of the bundle does not list this document: a SPECIFICATION_DIGEST_MISMATCH finding",
  unchecked: "nothing to verify against (an ecosystem copy, or a bundle without SHA256SUMS)",
};

export function useView(): ["rendered" | "raw", (v: "rendered" | "raw") => void] {
  const [sp, setSp] = useSearchParams();
  const view = sp.get("view") === "raw" ? "raw" : "rendered";
  return [
    view,
    (v) => {
      const next = new URLSearchParams(sp);
      if (v === "raw") next.set("view", "raw");
      else next.delete("view");
      setSp(next, { replace: true });
    },
  ];
}

/** The header of one document: where it comes from and what its bytes are. */
export function SpecHeader({ doc, title }: { doc: SpecificationDocumentRef; title?: string }) {
  const url = useRawUrl(doc);
  const file = doc.path.split("/").pop() ?? doc.path;
  return (
    <div className="spechead">
      <div className="spechead__title">
        {title && <h2>{title}</h2>}
        <span className={`spec-src spec-src--${doc.source}`}>{SOURCE_LABEL[doc.source] ?? doc.source}</span>
        {doc.version && <span className="chip chip--mono">v{doc.version}</span>}
        {doc.specVersion && <span className="chip chip--mono">{doc.kind.startsWith("mcp") ? "MCP" : doc.kind === "a2a-agent-card" ? "A2A" : doc.kind === "openapi" ? "OpenAPI" : "AsyncAPI"} {doc.specVersion}</span>}
        <span className={`spec-int spec-int--${doc.integrity}`} title={INTEGRITY_TITLE[doc.integrity]}>
          {doc.integrity}
        </span>
      </div>
      <dl className="spechead__meta">
        <div>
          <dt>Path</dt>
          <dd className="mono">{doc.path}</dd>
        </div>
        <div>
          <dt>sha256</dt>
          <dd className="mono" title={doc.sha256}>
            {doc.sha256.slice(0, 16)}…
          </dd>
        </div>
        <div>
          <dt>Size</dt>
          <dd>{formatBytes(doc.size)}</dd>
        </div>
        <div>
          <dt>Media type</dt>
          <dd className="mono">{doc.mediaType}</dd>
        </div>
        {doc.commit && (
          <div>
            <dt>Commit</dt>
            <dd className="mono">{doc.repository.replace(/^IQVO\//, "")}@{doc.commit.slice(0, 7)}</dd>
          </div>
        )}
      </dl>
      {url && (
        <a className="btn btn--ghost btn--sm" href={url} download={file}>
          Download {file}
        </a>
      )}
    </div>
  );
}

const RAW_LINES = 800;

/** The document as stored, highlighted, with copy and download. */
export function RawView({ doc }: { doc: SpecificationDocumentRef }) {
  const raw = useRawText(doc, true);
  const url = useRawUrl(doc);
  const [all, setAll] = useState(false);
  const [copied, setCopied] = useState(false);
  const lines = useMemo(() => (raw.data ? highlight(raw.data, langOf(doc.mediaType)) : []), [raw.data, doc.mediaType]);
  const shown = all ? lines : lines.slice(0, RAW_LINES);
  const copy = () => {
    if (!raw.data) return;
    void navigator.clipboard?.writeText(raw.data).then(() => setCopied(true));
  };
  return (
    <section className="rawview" aria-label={`${doc.path} as stored`}>
      <div className="rawview__bar">
        <span className="mono">{doc.path}</span>
        <span className="muted">{lines.length ? `${lines.length.toLocaleString("en")} lines` : ""}</span>
        <button type="button" className="btn btn--ghost btn--sm" onClick={copy} disabled={!raw.data}>
          {copied ? "Copied" : "Copy"}
        </button>
        {url && (
          <a className="btn btn--ghost btn--sm" href={url} download={doc.path.split("/").pop()}>
            Download
          </a>
        )}
      </div>
      <Async state={raw} rows={8}>
        {() => (
          <>
            <pre className="rawview__code">
              <code>
                {shown.map((toks, i) => (
                  <span key={i} className="rawview__line">
                    {toks.map((t, j) => (t.k === "plain" ? t.v : <span key={j} className={`tk tk--${t.k}`}>{t.v}</span>))}
                    {"\n"}
                  </span>
                ))}
              </code>
            </pre>
            {!all && lines.length > RAW_LINES && (
              <button type="button" className="btn btn--ghost rawview__more" onClick={() => setAll(true)}>
                Show all {lines.length.toLocaleString("en")} lines
              </button>
            )}
          </>
        )}
      </Async>
    </section>
  );
}

/** The empty state of a kind the system does not publish in this snapshot. */
export function SpecEmpty({ system, name, label, standard }: { system: string; name: string; label: string; standard?: string }) {
  return (
    <div className="spec-empty">
      <h2>No {label} document</h2>
      <p>
        {name} publishes no {label} specification in this snapshot.{" "}
        {standard === "bundle"
          ? "Its System Assets bundle declares no such asset, and the ecosystem's EventCatalog has no copy of one."
          : "It has no System Assets bundle (catalog only), and the ecosystem's EventCatalog has no copy of one."}
      </p>
      <SLink className="btn btn--ghost" to={`/systems/${seg(system)}`}>
        Back to {name}
      </SLink>
    </div>
  );
}
