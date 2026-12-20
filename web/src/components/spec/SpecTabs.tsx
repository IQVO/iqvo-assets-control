// The entry points to a system's specification pages (ADR 0008), used outside the lazy
// specifications chunk: the tab bar (system overview + one tab per page, with document counts) and
// a service's link to its system's page. Their styles are spec-tabs.css, so the catalog pages do
// not load the viewers' stylesheet.
import { seg } from "../../api/client";
import { useDecisions } from "../../api/decisions";
import { useSpecList } from "../../api/specs";
import { pageForServiceKind, SPEC_PAGES, specPage, type SpecPage } from "../../lib/specPages";
import "../../styles/spec-tabs.css";
import { SLink } from "../ui";

/** The specification page of a service (its system's OpenAPI, AsyncAPI, MCP or Agents page). */
export function SpecLink({ service }: { service: { kind: string; system: { id: string } } }) {
  const page = pageForServiceKind(service.kind);
  if (!page) return null;
  return <SLink to={`/systems/${seg(service.system.id)}/${page}`}>{specPage(page).label} specification</SLink>;
}

/** The system's pages, at the foot of its header: its overview, one link per specification
 * page with the number of documents it has (a page without documents is muted, still reachable)
 * and its decision records (ADR 0016). */
export function SpecTabs({ system, active }: { system: string; active: SpecPage | "overview" | "decisions" }) {
  const list = useSpecList(system);
  const decisions = useDecisions({ system });
  const count = (p: (typeof SPEC_PAGES)[number]) => list.data?.items.filter((d) => p.kinds.includes(d.kind)).length;
  return (
    <nav className="spectabs" aria-label="System pages">
      <span className="spectabs__label">Documentation</span>
      <SLink to={`/systems/${seg(system)}`} aria-current={active === "overview" ? "page" : undefined}>
        Overview
      </SLink>
      {SPEC_PAGES.map((p) => {
        const n = count(p);
        return (
          <SLink key={p.id} to={`/systems/${seg(system)}/${p.id}`} aria-current={active === p.id ? "page" : undefined} className={n === 0 ? "spectabs__none" : undefined}>
            {p.label}
            {n !== undefined && <span className="spectabs__n">{n}</span>}
          </SLink>
        );
      })}
      <SLink to={`/systems/${seg(system)}/decisions`} aria-current={active === "decisions" ? "page" : undefined} className={decisions.data?.items.length === 0 ? "spectabs__none" : undefined}>
        Decisions
        {decisions.data && <span className="spectabs__n">{decisions.data.items.length}</span>}
      </SLink>
    </nav>
  );
}
