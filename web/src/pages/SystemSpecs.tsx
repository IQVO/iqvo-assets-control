// /systems/:id/openapi | asyncapi | mcp | agents: a system's specification documents (ADR 0008),
// read from GET /v1/systems/{id}/specifications. OpenAPI in Redoc, AsyncAPI in the official
// AsyncAPI React component, the A2A agent card in the ORD a2a-editor's read-only card view: each a
// lazy chunk, so the graph and catalog pages never download them. MCP has no embeddable
// design-time viewer: a native one (server card + primitives).
import { lazy, Suspense, type ReactNode } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { seg } from "../api/client";
import { useApi } from "../api/hooks";
import { useSpecJSON, useSpecList } from "../api/specs";
import type { SpecificationDocumentRef, SpecificationKind, System } from "../api/types";
import { PrimitivesView, ServerCardView } from "../components/spec/McpView";
import { RawView, SpecEmpty, SpecHeader, useView } from "../components/spec/SpecFrame";
import { SpecTabs } from "../components/spec/SpecTabs";
import { Async, Empty, Loading, Seg, SLink, TypeBadge } from "../components/ui";
import { documentsOf, isSpecPage, specPage, type SpecPage } from "../lib/spec";
import "../styles/spec.css";

const RedocViewer = lazy(() => import("../components/spec/viewers/RedocViewer"));
const AsyncApiViewer = lazy(() => import("../components/spec/viewers/AsyncApiViewer"));
const A2AViewer = lazy(() => import("../components/spec/viewers/A2AViewer"));

const viewer = (label: string, el: ReactNode) => <Suspense fallback={<Loading label={`Loading the ${label} viewer`} />}>{el}</Suspense>;

/** One document: its header, then the rendered view or the raw bytes. */
function DocumentPanel({ doc, title, render }: { doc: SpecificationDocumentRef; title?: string; render: (json: unknown) => ReactNode }) {
  const [view] = useView();
  const json = useSpecJSON(view === "raw" ? undefined : doc);
  return (
    <section className="docpanel" aria-label={title ?? doc.path}>
      <SpecHeader doc={doc} title={title} />
      {view === "raw" ? <RawView doc={doc} /> : <Async state={json}>{(d) => render(d)}</Async>}
    </section>
  );
}

/** The documents of the page, with the source the user picked (?source=, default the bundle's). */
function usePicked(items: SpecificationDocumentRef[], kinds: SpecificationKind[]) {
  const [sp, setSp] = useSearchParams();
  const sources = [...new Set(kinds.flatMap((k) => documentsOf(items, k).map((d) => d.source)))];
  const wanted = sp.get("source");
  const source = wanted && sources.includes(wanted as SpecificationDocumentRef["source"]) ? wanted : sources[0];
  const pathParam = sp.get("path");
  const pick = (k: SpecificationKind) => {
    const docs = documentsOf(items, k).filter((d) => d.source === source);
    return docs.find((d) => d.path === pathParam) ?? docs[0];
  };
  const setSource = (s: string) => {
    const next = new URLSearchParams(sp);
    next.set("source", s);
    next.delete("path");
    setSp(next, { replace: true });
  };
  const setPath = (p: string) => {
    const next = new URLSearchParams(sp);
    next.set("path", p);
    setSp(next, { replace: true });
  };
  return { sources, source, pick, setSource, setPath, all: (k: SpecificationKind) => documentsOf(items, k).filter((d) => d.source === source) };
}

function Toolbar({ picked, kind }: { picked: ReturnType<typeof usePicked>; kind: SpecificationKind }) {
  const [view, setView] = useView();
  const several = picked.all(kind);
  const current = picked.pick(kind);
  return (
    <div className="spectool">
      {picked.sources.length > 1 && (
        <Seg
          label="Source"
          value={picked.source as string}
          onChange={picked.setSource}
          options={picked.sources.map((s) => ({ id: s, label: s === "bundle" ? "Bundle (declared)" : "Ecosystem copy", title: s === "bundle" ? "The System Assets bundle of the repository" : "The copy next to the service in the ecosystem's EventCatalog" }))}
        />
      )}
      {several.length > 1 && (
        <label className="field">
          <span>Document</span>
          <select className="select" value={current?.path} onChange={(e) => picked.setPath(e.target.value)}>
            {several.map((d) => (
              <option key={d.path} value={d.path}>
                {d.path.split("/").pop()}
              </option>
            ))}
          </select>
        </label>
      )}
      <Seg
        label="View"
        value={view}
        onChange={setView}
        options={[
          { id: "rendered", label: "Rendered" },
          { id: "raw", label: "Raw" },
        ]}
      />
    </div>
  );
}

function PageBody({ page, items, system }: { page: SpecPage; items: SpecificationDocumentRef[]; system: System }) {
  const meta = specPage(page);
  const picked = usePicked(items, meta.kinds);
  const docs = meta.kinds.map((k) => picked.pick(k)).filter((d): d is SpecificationDocumentRef => !!d);
  if (!docs.length) return <SpecEmpty system={system.id} name={system.name} label={meta.label} standard={system.standard.level} />;
  return (
    <>
      <Toolbar picked={picked} kind={meta.kinds[0]} />
      {page === "openapi" && <DocumentPanel key={docs[0].path} doc={docs[0]} render={(d) => viewer("OpenAPI", <RedocViewer spec={d} />)} />}
      {page === "asyncapi" && <DocumentPanel key={docs[0].path} doc={docs[0]} render={(d) => viewer("AsyncAPI", <AsyncApiViewer spec={d} />)} />}
      {page === "agents" && <DocumentPanel key={docs[0].path} doc={docs[0]} render={(d) => viewer("agent card", <A2AViewer card={d} />)} />}
      {page === "mcp" &&
        docs.map((d) => (
          <DocumentPanel key={d.path} doc={d} title={d.kind === "mcp-server-card" ? "Server card" : "Primitives"} render={(j) => (d.kind === "mcp-server-card" ? <ServerCardView card={j} /> : <PrimitivesView primitives={j} />)} />
        ))}
    </>
  );
}

export default function SystemSpecs() {
  const { id = "", spec } = useParams();
  const sys = useApi<System>(`/v1/systems/${seg(id)}`);
  const list = useSpecList(id);
  if (!isSpecPage(spec)) {
    return (
      <Empty title="No such specification page">
        <p>
          A system has the pages <span className="mono">openapi</span>, <span className="mono">asyncapi</span>, <span className="mono">mcp</span> and <span className="mono">agents</span>.
        </p>
      </Empty>
    );
  }
  const meta = specPage(spec);
  return (
    <article className="rpage specpage">
      <Async state={sys} skeleton="page">
        {(s) => (
          <>
            <header className="rhead">
              <div className="ph__eyebrow">
                <SLink to="/systems">Systems</SLink>
                <span aria-hidden="true">/</span>
                <SLink to={`/systems/${seg(s.id)}`} className="mono">
                  {s.id}
                </SLink>
                <span aria-hidden="true">/</span>
                <span>{meta.label}</span>
              </div>
              <div className="rhead__title">
                <TypeBadge type="system" />
                <h1>{s.name}</h1>
                <span className="chip chip--mono specpage__kind">{meta.label}</span>
              </div>
              {s.summary && <p className="rhead__summary">{s.summary}</p>}
              <SpecTabs system={s.id} active={spec} />
            </header>
            <div className="specpage__body">
              <Async state={list}>{(l) => <PageBody page={spec} items={l.items} system={s} />}</Async>
            </div>
          </>
        )}
      </Async>
    </article>
  );
}
