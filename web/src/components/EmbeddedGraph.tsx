// EventCatalog's <ArchitectureGraph/> embed: the architecture graph focused
// on the page's resource (depth 1), with a link to the full view.
import { useMemo } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import type { ContainerList } from "../api/containers";
import { useApi } from "../api/hooks";
import type { Graph } from "../api/types";
import { withContainers } from "../lib/graphContainers";
import { containersGraphPath, graphPath, refPath } from "../lib/paths";
import { Boundary } from "./Boundary";
import { GraphCanvas } from "./GraphCanvas";
import { ErrorState, SLink, withSnapshot } from "./ui";

export default function EmbeddedGraph({ focus, lens, name, detail = "2" }: { focus: string; lens: string; name: string; detail?: string }) {
  const g = useApi<Graph>("/v1/graph", { lens, focus, depth: 1, detail: lens === "message-flow" ? undefined : detail });
  // a service's embed shows the containers it runs (ADR 0009)
  const sid = lens === "services" && focus.startsWith("service:") ? focus.slice(8) : undefined;
  const cs = useApi<ContainerList>(sid ? "/v1/containers" : null, { service: sid });
  const graph = useMemo(() => (g.data && sid ? withContainers(g.data, cs.data?.items, [sid]) : g.data), [g.data, cs.data, sid]);
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  return (
    <div className="mini">
      {g.error ? (
        <div className="goverlay">
          <ErrorState error={g.error} />
        </div>
      ) : graph ? (
        <Boundary fallback={(e) => <p className="mini__fail">The graph could not be drawn ({e.message}).</p>}>
          <GraphCanvas
            compact
            graph={graph}
            lens={lens}
            focus={focus}
            max={160}
            ariaLabel={`${name} and its neighbours. Double-click a node to open its page.`}
            onOpen={(n) => {
              const to = refPath(n.ref);
              if (to) navigate(withSnapshot(to, sp.get("snapshot")));
            }}
          />
        </Boundary>
      ) : (
        <div className="goverlay" role="status">
          <span className="gspin" aria-hidden="true" />
          <span className="sr">Loading the graph…</span>
        </div>
      )}
      <div className="mini__foot">
        <span>{graph ? `${graph.nodes.length} resources around ${name}` : ""}</span>
        <SLink to={sid && graph !== g.data ? containersGraphPath(sid) : graphPath(focus, lens)}>Open in the architecture graph →</SLink>
      </div>
    </div>
  );
}
