// The MCP view, native: no embeddable design-time MCP viewer exists (the MCP Inspector is an app
// that connects to a live server). The server card (name, version, transport, endpoint) and the
// primitives: tools (authority, behaviour hints, input/output schema trees in the schema-tree style
// of the Redoc and AsyncAPI viewers), resources, resource templates and prompts.
import { useState } from "react";
import { arr, mcpTools, obj, str, type Authority, type McpTool } from "../../lib/spec";
import { Prose, SchemaTree } from "./SchemaTree";

export function AuthorityTag({ a }: { a: Authority | string | undefined }) {
  if (!a) return <span className="auth auth--none">authority not declared</span>;
  const level = typeof a === "string" ? a : a.level;
  const derived = typeof a !== "string" && !a.declared;
  return (
    <span className={`auth auth--${level.toLowerCase()}`} title={derived ? "derived from the readOnlyHint: the tool declares no authority" : "declared authority"}>
      {level}
      {derived && <span className="auth__derived">from hints</span>}
    </span>
  );
}

function Hint({ on, label, unset }: { on?: boolean; label: string; unset?: string }) {
  if (on === undefined) return unset ? <span className="hint hint--unset">{unset}</span> : null;
  return <span className={`hint${on ? " hint--on" : ""}`}>{on ? label : `not ${label}`}</span>;
}

function ToolCard({ t }: { t: McpTool }) {
  const [open, setOpen] = useState(false);
  return (
    <details className="ptool" open={open} onToggle={(e) => setOpen((e.currentTarget as HTMLDetailsElement).open)}>
      <summary>
        <span className="mono ptool__name">{t.name}</span>
        <AuthorityTag a={t.authority} />
        <span className="ptool__hints">
          <Hint on={t.readOnly} label="read-only" />
          <Hint on={t.destructive} label="destructive" />
          <Hint on={t.idempotent} label="idempotent" />
          <Hint on={t.openWorld} label="open-world" />
        </span>
        <span className="ptool__desc">{t.title || t.description}</span>
      </summary>
      {open && (
        <div className="ptool__body">
          <Prose text={t.description} />
          {t.inputSchema !== undefined && (
            <section aria-label="Input schema">
              <h4>Input</h4>
              <SchemaTree schema={t.inputSchema} root={t.inputSchema} />
            </section>
          )}
          {t.outputSchema !== undefined && (
            <section aria-label="Output schema">
              <h4>Output</h4>
              <SchemaTree schema={t.outputSchema} root={t.outputSchema} />
            </section>
          )}
        </div>
      )}
    </details>
  );
}

function Remotes({ card }: { card: Record<string, unknown> }) {
  const remotes = arr(card.remotes);
  if (!remotes.length) return null;
  return (
    <div className="tbl-wrap">
      <table className="tbl tbl--compact">
        <caption className="sr">Transports</caption>
        <thead>
          <tr>
            <th>Transport</th>
            <th>Endpoint</th>
            <th>Protocol versions</th>
          </tr>
        </thead>
        <tbody>
          {remotes.map((r, i) => (
            <tr key={i}>
              <td className="mono">{str(obj(r).type)}</td>
              <td className="mono">{str(obj(r).url)}</td>
              <td className="mono">{arr(obj(r).protocolVersions).map(str).join(", ")}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function ServerCardView({ card }: { card: unknown }) {
  const c = obj(card);
  return (
    <section className="card pcard" aria-label="Server card">
      <h3>
        {str(c.title) || str(c.name)} <span className="chip chip--mono">v{str(c.version)}</span>
      </h3>
      <p className="mono muted">{str(c.name)}</p>
      <Prose text={str(c.description)} />
      <Remotes card={c} />
      <dl className="kv">
        {str(c.websiteUrl) && (
          <>
            <dt>Website</dt>
            <dd>
              <a href={str(c.websiteUrl)} target="_blank" rel="noreferrer">
                {str(c.websiteUrl)}
              </a>
            </dd>
          </>
        )}
        {str(obj(c.repository).url) && (
          <>
            <dt>Repository</dt>
            <dd>
              <a href={str(obj(c.repository).url)} target="_blank" rel="noreferrer">
                {str(obj(c.repository).url).replace(/^https:\/\/github\.com\//, "")}
              </a>
            </dd>
          </>
        )}
      </dl>
    </section>
  );
}

export function PrimitivesView({ primitives }: { primitives: unknown }) {
  const p = obj(primitives);
  const tools = mcpTools(primitives);
  const resources = arr(p.resources);
  const templates = arr(p.resourceTemplates);
  const prompts = arr(p.prompts);
  return (
    <div className="prims">
      <section aria-labelledby="tools-title">
        <h3 className="section-title" id="tools-title">
          Tools <span className="count">{tools.length}</span>
        </h3>
        {tools.map((t) => (
          <ToolCard key={t.name} t={t} />
        ))}
        {!tools.length && <p className="muted">No tools.</p>}
      </section>
      <div className="grid grid--2">
        <section className="card" aria-labelledby="res-title">
          <h3 className="section-title" id="res-title">
            Resources <span className="count">{resources.length + templates.length}</span>
          </h3>
          <ul className="plist">
            {resources.map((r, i) => (
              <li key={`r${i}`}>
                <span className="mono">{str(obj(r).uri)}</span> <span className="chip chip--mono">{str(obj(r).mimeType) || "resource"}</span>
                <span className="sub">{str(obj(r).name)} {str(obj(r).description)}</span>
              </li>
            ))}
            {templates.map((r, i) => (
              <li key={`t${i}`}>
                <span className="mono">{str(obj(r).uriTemplate)}</span> <span className="chip chip--mono">template</span>
                {str(obj(r).mimeType) && <span className="chip chip--mono">{str(obj(r).mimeType)}</span>}
                <span className="sub">
                  {str(obj(r).name)}
                  {str(obj(r).description) ? `: ${str(obj(r).description)}` : ""}
                </span>
              </li>
            ))}
          </ul>
          {!resources.length && !templates.length && <p className="muted">No resources.</p>}
        </section>
        <section className="card" aria-labelledby="prompt-title">
          <h3 className="section-title" id="prompt-title">
            Prompts <span className="count">{prompts.length}</span>
          </h3>
          <ul className="plist">
            {prompts.map((r, i) => (
              <li key={i}>
                <span className="mono">{str(obj(r).name)}</span>
                {arr(obj(r).arguments).length > 0 && (
                  <span className="chip chip--mono">
                    ({arr(obj(r).arguments)
                      .map((a) => str(obj(a).name) + (obj(a).required === true ? "" : "?"))
                      .join(", ")})
                  </span>
                )}
                <span className="sub">{str(obj(r).description)}</span>
              </li>
            ))}
          </ul>
          {!prompts.length && <p className="muted">No prompts.</p>}
        </section>
      </div>
    </div>
  );
}
