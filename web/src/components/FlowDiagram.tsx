// A flow's step diagram (EventCatalog's flow visualiser): the steps top to
// bottom (dagre), grouped in boxes by domain / system / team, the walked steps
// numbered and the current one ringed.
//
// Readability over "everything on screen" (lib/flow.ts diagram sizing): laid
// out top to bottom, or left to right when top to bottom is too wide to read at
// the canvas width (many entry points side by side then stack downwards);
// zoomed to fit the width but never below MIN_ZOOM; the canvas grows with the
// diagram (up to a cap). What still does not fit is reached by dragging (pan)
// or the zoom buttons; the mouse wheel scrolls the page, not the diagram.
//
// Line styles (owner rule): an event delivered to the step that handles it is
// a DASHED mint line labelled "consumes event"; a step that calls a command or
// a query is a SOLID blue line labelled "calls via REST"; the order of steps
// inside one system is a thin solid line. Hovering or focusing a step lights
// its lines: dashes flow on event lines, solid lines glow (no motion under
// prefers-reduced-motion).
import cytoscape, { type Core, type ElementDefinition } from "cytoscape";
import dagre from "cytoscape-dagre";
import { useEffect, useMemo, useRef } from "react";
import type { Flow, FlowStep } from "../api/types";
import { canvasHeight, DIAGRAM_PAD, fitZoom, MIN_ZOOM, NODE_W, pickDirection, STEP_LINK_LABEL, stepHeight, stepLink, type Group } from "../lib/flow";
import { C, hexA, TECH_COLOR, TYPE_COLOR } from "../lib/theme";
import { IconFit, IconMinus, IconPlus } from "./Icons";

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
type Box = { x1: number; y1: number; w: number; h: number };

export function FlowDiagram({
  flow,
  groups,
  walked,
  current,
  onOpen,
  onHeight,
}: {
  flow: Flow;
  groups: Map<string, Group | undefined>;
  walked: string[];
  current?: string;
  onOpen?: (s: FlowStep) => void;
  /** The height the canvas should take to show the diagram at its zoom. */
  onHeight?: (px: number) => void;
}) {
  const host = useRef<HTMLDivElement>(null);
  const cyRef = useRef<Core | null>(null);
  const view = useRef<{ bb: Box; zoom: number } | undefined>(undefined);
  const cb = useRef(onOpen);
  const hb = useRef(onHeight);
  useEffect(() => {
    cb.current = onOpen;
    hb.current = onHeight;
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
      const person = (s.actor && s.actor.kind !== "system") || (!s.resource && !s.system);
      els.push({
        group: "nodes",
        data: {
          id: s.id,
          parent,
          label: `${n >= 0 ? `${n + 1} · ` : ""}${s.title}`,
          h: stepHeight(s.title),
          kind: "step",
          type,
          border: tc.border,
          shape: person ? "ellipse" : "round-rectangle",
          current: s.id === current ? 1 : 0,
          walked: n >= 0 ? 1 : 0,
          step: s,
        },
      });
    }
    const byId = new Map(flow.steps.map((s) => [s.id, s]));
    for (const s of flow.steps)
      for (const nx of s.next) {
        const to = byId.get(nx.stepId);
        if (!to) continue;
        const link = stepLink(s, to);
        const label = nx.label && nx.label !== "triggers" ? nx.label : STEP_LINK_LABEL[link];
        els.push({ group: "edges", data: { id: `${s.id}>${nx.stepId}`, source: s.id, target: nx.stepId, label, link } });
      }
    return els;
  }, [flow, groups, walked, current]);

  useEffect(() => {
    register();
    const cy = cytoscape({
      container: host.current!,
      minZoom: 0.2,
      maxZoom: 2,
      userZoomingEnabled: false, // the wheel scrolls the page; the buttons zoom
      boxSelectionEnabled: false,
      autoungrabify: true,
      style: [
        {
          selector: 'node[kind = "step"]',
          style: {
            shape: "data(shape)" as never,
            width: NODE_W,
            height: "data(h)",
            "background-color": C.ink3,
            "border-width": 2,
            "border-color": "data(border)",
            label: "data(label)",
            color: C.onDark,
            "font-family": FONT,
            "font-size": 12,
            "line-height": 1.25,
            "text-valign": "center",
            "text-halign": "center",
            "text-wrap": "wrap",
            "text-max-width": `${NODE_W - 22}px`,
          } as never,
        },
        // commands: a light blue outline (amber is reserved for findings)
        { selector: 'node[type = "command"]', style: { "border-color": "#9fcbef" } },
        { selector: "node[walked = 1]", style: { "background-color": "#1d4a6b" } },
        { selector: "node[current = 1]", style: { "border-color": C.mint, "border-width": 4, "underlay-color": C.mint, "underlay-padding": 7, "underlay-opacity": 0.35 } as never },
        {
          selector: 'node[kind = "group"]',
          style: {
            shape: "round-rectangle",
            "background-color": hexA(C.blueHi, 0.07),
            "border-color": hexA(C.blueHi, 0.7),
            "border-width": 1.5,
            padding: "16px",
            label: "data(label)",
            color: C.onDark,
            "font-family": MONO,
            "font-size": 13,
            "font-weight": 700,
            "text-valign": "top",
            "text-halign": "center",
            "text-margin-y": -6,
            "text-background-color": C.ink2,
            "text-background-opacity": 0.95,
            "text-background-padding": "3px",
            "text-background-shape": "roundrectangle",
          } as never,
        },
        {
          selector: "edge",
          style: {
            width: 1.4,
            "line-color": C.mutedDark,
            "target-arrow-shape": "triangle",
            "target-arrow-color": C.mutedDark,
            "arrow-scale": 1.1,
            "curve-style": "bezier",
            label: "data(label)",
            "font-family": FONT,
            "font-size": 10,
            color: C.onDark,
            "text-background-color": C.ink,
            "text-background-opacity": 0.92,
            "text-background-padding": "3px",
            "text-background-shape": "roundrectangle",
            "text-border-width": 1,
            "text-border-opacity": 0.6,
            "text-border-color": C.mutedDark,
            opacity: 0.8,
          } as never,
        },
        // asynchronous: dashed; synchronous: solid (owner rule)
        { selector: 'edge[link = "event"]', style: { width: 1.8, "line-color": TECH_COLOR.event, "target-arrow-color": TECH_COLOR.event, "line-style": "dashed", "line-dash-pattern": [7, 5], "text-border-color": TECH_COLOR.event } as never },
        { selector: 'edge[link = "rest"]', style: { width: 2, "line-color": TECH_COLOR.rest, "target-arrow-color": TECH_COLOR.rest, "line-style": "solid", "text-border-color": TECH_COLOR.rest } as never },
        { selector: "edge.dim", style: { opacity: 0.18 } },
        { selector: "edge.lit", style: { opacity: 1, width: 2.6, "z-index": 9 } as never },
        { selector: 'edge.lit[link != "event"]', style: { "underlay-color": C.blueHi, "underlay-opacity": 0.28, "underlay-padding": 5 } as never },
        { selector: "node.dim", style: { opacity: 0.45 } },      ],
    });
    cyRef.current = cy;
    cy.on("dbltap", 'node[kind = "step"]', (e) => cb.current?.(e.target.data("step") as FlowStep));
    // hover a step: light its lines, flow the dashes of its event lines
    let raf = 0;
    const still = () => !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
    const stop = () => {
      cancelAnimationFrame(raf);
      raf = 0;
    };
    cy.on("mouseover", 'node[kind = "step"]', (e) => {
      const lit = e.target.connectedEdges();
      cy.batch(() => {
        cy.edges().not(lit).addClass("dim");
        cy.nodes('[kind = "step"]').not(lit.connectedNodes()).addClass("dim");
        lit.addClass("lit");
      });
      const dashes = lit.filter('[link = "event"]');
      if (still() || dashes.empty()) return;
      const t0 = performance.now();
      const tick = (t: number) => {
        dashes.style("line-dash-offset", -((t - t0) / 40) % 24);
        raf = requestAnimationFrame(tick);
      };
      raf = requestAnimationFrame(tick);
    });
    cy.on("mouseout", 'node[kind = "step"]', () => {
      stop();
      cy.batch(() => {
        cy.elements().removeClass("dim lit");
        cy.edges().removeStyle("line-dash-offset");
      });
    });
    document.fonts?.ready.then(() => !cy.destroyed() && cy.style().update());
    const ro = new ResizeObserver(() => cy.resize());
    ro.observe(host.current!);
    return () => {
      stop();
      ro.disconnect();
      cy.destroy();
      cyRef.current = null;
    };
  }, []);

  /** Zoom to fit the width (never below the readable minimum), the top of the diagram at the top. */
  const fitWidth = () => {
    const cy = cyRef.current;
    const v = view.current;
    if (!cy || !v) return;
    const w = cy.width();
    const gw = v.bb.w * v.zoom;
    cy.zoom(v.zoom);
    cy.pan({ x: gw <= w - 2 * DIAGRAM_PAD ? (w - gw) / 2 - v.bb.x1 * v.zoom : DIAGRAM_PAD - v.bb.x1 * v.zoom, y: DIAGRAM_PAD - v.bb.y1 * v.zoom });
  };

  const structure = useMemo(() => `${flow.id}|${[...groups.values()].map((g) => g?.key ?? "").join(",")}`, [flow, groups]);
  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    cy.batch(() => {
      cy.elements().remove();
      cy.add(elements);
    });
    // group boxes need room for their padding and the label above them
    const nodeSep = [...groups.values()].some(Boolean) ? 54 : 22;
    const lay = (rankDir: "TB" | "LR"): Box => {
      cy.layout({ name: "dagre", rankDir, nodeSep, rankSep: rankDir === "TB" ? 64 : 72, edgeSep: 10, fit: false, animate: false } as cytoscape.LayoutOptions).run();
      return cy.elements().boundingBox();
    };
    const width = cy.width() || host.current?.clientWidth || 800;
    let bb = lay("TB");
    if (fitZoom(width, bb.w) === MIN_ZOOM) {
      const lr = lay("LR");
      bb = pickDirection(width, bb, lr) === "LR" ? lr : lay("TB");
    }
    view.current = { bb, zoom: fitZoom(width, bb.w) };
    hb.current?.(canvasHeight(bb.h, view.current.zoom, width < 640));
    fitWidth();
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

  const zoomBy = (f: number) => {
    const cy = cyRef.current;
    if (cy) cy.zoom({ level: Math.max(0.2, Math.min(2, cy.zoom() * f)), renderedPosition: { x: cy.width() / 2, y: Math.min(cy.height() / 2, 240) } });
  };
  return (
    <>
      <div ref={host} className="fdiag__canvas" role="img" aria-label={`Diagram of the ${flow.name} flow, ${flow.steps.length} steps; drag to pan. The steps are listed below.`} />
      <p className="fdiag__foot" aria-hidden="true">
        <span>Drag to pan · hover a step to trace it · double-click to open it</span>
      </p>
      <div className="fdiag__zoom" role="group" aria-label="Zoom">
        <button type="button" className="iconbtn" onClick={() => zoomBy(1.25)}>
          <IconPlus label="Zoom in" />
        </button>
        <button type="button" className="iconbtn" onClick={() => zoomBy(0.8)}>
          <IconMinus label="Zoom out" />
        </button>
        <button type="button" className="iconbtn" onClick={fitWidth}>
          <IconFit label="Fit to width" />
        </button>
      </div>
    </>
  );
}
