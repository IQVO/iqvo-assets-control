// EventCatalog's <ArchitectureGraph/> embed: the architecture graph focused
// on the page's resource (depth 1), with a link to the full view.
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Graph } from "../api/types";
import { graphPath, refPath } from "../lib/paths";
import { Boundary } from "./Boundary";
import { GraphCanvas } from "./GraphCanvas";
import { ErrorState, SLink, withSnapshot } from "./ui";

export default function EmbeddedGraph({ focus, lens, name, detail = "2" }: { focus: string; lens: string; name: string; detail?: string }) {
  const g = useApi<Graph>("/v1/graph", { lens, focus, depth: 1, detail: lens === "message-flow" ? undefined : detail });
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  return (
    <div className="mini">
      {g.error ? (
        <div className="goverlay">
          <ErrorState error={g.error} />
        </div>
      ) : g.data ? (
        <Boundary fallback={(e) => <p className="mini__fail">The graph could not be drawn ({e.message}).</p>}>
          <GraphCanvas
            compact
            graph={g.data}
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
        <span>{g.data ? `${g.data.nodes.length} resources around ${name}` : ""}</span>
        <SLink to={graphPath(focus, lens)}>Open in the architecture graph →</SLink>
      </div>
    </div>
  );
}
