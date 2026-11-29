import { useMemo, useRef } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { useApi } from "../api/hooks";
import type { Graph } from "../api/types";
import { appPath, eventPath, graphFocusPath, SLink, withSnapshot } from "./ui";
import { CytoGraph, type CytoHandle } from "./CytoGraph";

/** Focus graph around one application (depth 1); lazy-loaded with Cytoscape. */
export default function MiniGraph({ focus }: { focus: string }) {
  const g = useApi<Graph>("/v1/graph", { granularity: "application", focus, depth: 1, streams: "events" });
  const navigate = useNavigate();
  const [sp] = useSearchParams();
  const ref = useRef<CytoHandle>(null);
  const empty = useMemo(() => new Set<string>(), []);
  return (
    <div className="mini">
      {g.data && (
        <CytoGraph
          ref={ref}
          graph={g.data}
          layout="fcose"
          boxes={false}
          edgeLabels={false}
          rankBadges={false}
          attention={empty}
          focus={focus}
          compact
          ariaLabel={`Direct neighbours of ${focus}: ${g.data.nodes.filter((n) => n.type !== "domain").length - 1} applications. Activate a node to open it.`}
          onActivate={(n) => {
            if (n.id === focus) return;
            navigate(withSnapshot(n.type === "event" ? eventPath(n.id.slice(6)) : appPath(n.id), sp.get("snapshot")));
          }}
        />
      )}
      {g.error && <p className="mini__foot">Graph unavailable: {g.error.problem.title}</p>}
      <div className="mini__foot">
        <span>{g.data ? `${g.data.edges.length} edges · depth 1` : "Loading graph…"}</span>
        <SLink to={graphFocusPath(focus)}>Open in graph →</SLink>
      </div>
    </div>
  );
}
