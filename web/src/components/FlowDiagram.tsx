// A flow's step diagram (EventCatalog's flow visualiser): steps left to right
// (dagre), grouped in boxes by domain / system / team, the walked steps
// numbered and the current one ringed.
import cytoscape, { type Core, type ElementDefinition } from "cytoscape";
import dagre from "cytoscape-dagre";
import { useEffect, useMemo, useRef } from "react";
import type { Flow, FlowStep } from "../api/types";
import type { Group } from "../lib/flow";
import { C, hexA, TYPE_COLOR } from "../lib/theme";

let registered = false;
function register() {
  if (registered) return;
  if (typeof document !== "undefined" && !document.getElementById("__________cytoscape_stylesheet")) {
    const marker = document.createElement("meta");
    marker.id = "__________cytoscape_stylesheet";
    marker.setAttribute("name", "cytoscape-csp-placeholder");
    document.head.appendChild(marker);
  }
  cytoscape.use(dagre);
  registered = true;
}

const FONT = '"Bricolage", ui-sans-serif, system-ui, sans-serif';
const MONO = '"JetBrains Mono", ui-monospace, Menlo, monospace';

export function FlowDiagram({ flow, groups, walked, current, onOpen }: { flow: Flow; groups: Map<string, Group | undefined>; walked: string[]; current?: string; onOpen?: (s: FlowStep) => void }) {
  const host = useRef<HTMLDivElement>(null);
  const cyRef = useRef<Core | null>(null);
  const cb = useRef(onOpen);
  useEffect(() => {
    cb.current = onOpen;
  });

  const elements = useMemo(() => {
    const els: ElementDefinition[] = [];
    const seen = new Set<string>();
    const addGroup = (g?: Group): string | undefined => {
      if (!g) return undefined;
      const parent = addGroup(g.parent);
      if (!seen.has(g.key)) {
        seen.add(g.key);
        els.push({ group: "nodes", data: { id: g.key, label: g.label.toUpperCase(), kind: "group", parent } });
      }
      return g.key;
    };
    for (const s of flow.steps) {
      const parent = addGroup(groups.get(s.id));
      const type = s.resource?.type ?? (s.actor ? "actor" : "step");
      const tc = TYPE_COLOR[type] ?? TYPE_COLOR.actor;
      const n = walked.indexOf(s.id);
      els.push({
        group: "nodes",
        data: {
          id: s.id,
          parent,
          label: `${n >= 0 ? `${n + 1} · ` : ""}${s.title}`,
          kind: "step",
          type,
          border: tc.border,
          shape: s.resource ? "round-rectangle" : "ellipse",
          current: s.id === current ? 1 : 0,
          walked: n >= 0 ? 1 : 0,
          step: s,
        },
      });
    }
    for (const s of flow.steps)
      for (const nx of s.next) els.push({ group: "edges", data: { id: `${s.id}>${nx.stepId}`, source: s.id, target: nx.stepId, label: nx.label && nx.label !== "triggers" ? nx.label : "" } });
    return els;
  }, [flow, groups, walked, current]);

  useEffect(() => {
    register();
    const cy = cytoscape({
      container: host.current!,
      minZoom: 0.15,
      maxZoom: 2.5,
      wheelSensitivity: 0.25,
      boxSelectionEnabled: false,
      style: [
        {
          selector: 'node[kind = "step"]',
          style: {
            shape: "data(shape)" as never,
            width: 176,
            height: 58,
            "background-color": C.ink3,
            "border-width": 2,
            "border-color": "data(border)",
            label: "data(label)",
            color: C.onDark,
            "font-family": FONT,
            "font-size": 11,
            "text-valign": "center",
            "text-halign": "center",
            "text-wrap": "wrap",
            "text-max-width": "160px",
          },
        },
        { selector: 'node[type = "command"]', style: { "border-color": C.amber } },
        { selector: "node[walked = 1]", style: { "background-color": "#1d4a6b" } },
        { selector: "node[current = 1]", style: { "border-color": C.mint, "border-width": 4, "underlay-color": C.mint, "underlay-padding": 7, "underlay-opacity": 0.35 } as never },
        {
          selector: 'node[kind = "group"]',
          style: {
            shape: "round-rectangle",
            "background-color": hexA(C.blueHi, 0.06),
            "border-color": hexA(C.blueHi, 0.6),
            "border-width": 1,
            padding: "18px",
            label: "data(label)",
            color: C.mutedDark,
            "font-family": MONO,
            "font-size": 11,
            "font-weight": 650,
            "text-valign": "top",
            "text-halign": "center",
            "text-margin-y": -4,
          } as never,
        },
        {
          selector: "edge",
          style: {
            width: 1.6,
            "line-color": C.mutedDark,
            "target-arrow-shape": "triangle",
            "target-arrow-color": C.mutedDark,
            "curve-style": "bezier",
            label: "data(label)",
            "font-family": MONO,
            "font-size": 9,
            color: C.mutedDark,
            "text-background-color": C.ink2,
            "text-background-opacity": 0.9,
            "text-background-padding": "2px",
            opacity: 0.8,
          },
        },
      ],
    });
    cyRef.current = cy;
    cy.on("dbltap", 'node[kind = "step"]', (e) => cb.current?.(e.target.data("step") as FlowStep));
    document.fonts?.ready.then(() => !cy.destroyed() && cy.style().update());
    const ro = new ResizeObserver(() => cy.resize());
    ro.observe(host.current!);
    return () => {
      ro.disconnect();
      cy.destroy();
      cyRef.current = null;
    };
  }, []);

  const structure = useMemo(() => `${flow.id}|${[...groups.values()].map((g) => g?.key ?? "").join(",")}`, [flow, groups]);
  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    cy.batch(() => {
      cy.elements().remove();
      cy.add(elements);
    });
    // many entry points side by side read better top-down; a chain reads left to right
    const targets = new Set(flow.steps.flatMap((x) => x.next.map((n) => n.stepId)));
    const entries = flow.steps.filter((x) => !targets.has(x.id)).length;
    cy.layout({ name: "dagre", rankDir: entries > 3 && cy.width() > cy.height() * 1.2 ? "TB" : "LR", nodeSep: 24, rankSep: 70, edgeSep: 10, fit: true, padding: 24, animate: false } as cytoscape.LayoutOptions).run();
    if (cy.zoom() > 1.2) {
      cy.zoom(1.2);
      cy.center();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- relayout only when the structure changes
  }, [structure]);

  // walk-through: update labels and rings in place, keep the current step in view
  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    for (const el of elements) {
      if (el.group !== "nodes") continue;
      const n = cy.getElementById(el.data.id!);
      if (n.nonempty()) n.data({ label: el.data.label, current: el.data.current, walked: el.data.walked });
    }
    if (current) {
      const n = cy.getElementById(current);
      const still = window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
      if (n.nonempty()) cy.animate({ center: { eles: n } }, { duration: still ? 0 : 200 });
    }
  }, [elements, current]);

  return <div ref={host} className="canvas" role="img" aria-label={`Diagram of the ${flow.name} flow, ${flow.steps.length} steps. The steps are listed below.`} />;
}
