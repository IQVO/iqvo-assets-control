// The architecture graph canvas: Cytoscape.js (no wrapper library) drawing a
// ViewModel (lib/graphModel.ts) with positions computed in a Web Worker
// (lib/layout.ts). Cytoscape draws on a canvas and takes its styles as JS
// objects, so the strict CSP (style-src 'self') is unaffected.
import cytoscape, { type Core, type ElementDefinition, type EventObject, type StylesheetJson } from "cytoscape";
import dagre from "cytoscape-dagre";
import fcose from "cytoscape-fcose";
import { forwardRef, useEffect, useImperativeHandle, useMemo, useRef, useState } from "react";
import type { Graph, GraphNode } from "../api/types";
import { lineOf, viewModel, type ViewEdge, type ViewModel } from "../lib/graphModel";
import { layoutAsync, packLayout, type LayoutName } from "../lib/layout";
import { C, domainTint, hexA, TECH_COLOR, TYPE_COLOR } from "../lib/theme";

let registered = false;
function register() {
  if (registered) return;
  // Cytoscape injects <style id="__________cytoscape_stylesheet"> unless an
  // element with that id exists; the strict CSP would block it and log a
  // violation. The rule is not needed (.canvas is position:absolute).
  if (typeof document !== "undefined" && !document.getElementById("__________cytoscape_stylesheet")) {
    const marker = document.createElement("meta");
    marker.id = "__________cytoscape_stylesheet";
    marker.setAttribute("name", "cytoscape-csp-placeholder");
    document.head.appendChild(marker);
  }
  cytoscape.use(fcose);
  cytoscape.use(dagre);
  registered = true;
}

export type GraphMode = "map" | "topology";
export type GraphCanvasHandle = { fit: () => void; zoomIn: () => void; zoomOut: () => void };
export type GraphCanvasProps = {
  graph: Graph;
  lens: string;
  mode?: GraphMode;
  layout?: LayoutName;
  focus?: string;
  max: number;
  compact?: boolean;
  ariaLabel: string;
  onTap?: (n: GraphNode) => void;
  onOpen?: (n: GraphNode) => void;
  onModel?: (vm: ViewModel) => void;
  /** Canvas pixels at the top covered by overlay cards: the fit keeps the graph below them. */
  topInset?: number;
};

const FONT = '"Bricolage", ui-sans-serif, system-ui, sans-serif';
const MONO = '"JetBrains Mono", ui-monospace, Menlo, monospace';
const SHAPE: Record<string, string> = {
  domain: "round-rectangle",
  subdomain: "round-rectangle",
  system: "round-rectangle",
  service: "ellipse",
  event: "diamond",
  command: "round-rectangle",
  query: "ellipse",
  channel: "barrel",
  user: "round-hexagon",
  team: "round-hexagon",
};
const BASE_SIZE: Record<string, number> = { domain: 46, subdomain: 40, system: 24, service: 18, event: 11, command: 11, query: 11, channel: 15, user: 30, team: 30 };

function edgeColor(e: ViewEdge, typeOf: (id: string) => string): string {
  const t = e.types[0];
  if (t === "dependsOn") return TECH_COLOR[e.technologies[0] ?? "rest"] ?? C.blueHi;
  if (t === "owns") return C.mutedDark;
  if (t === "triggers") return C.onDark;
  if (t === "transports") return "#2f9e88";
  const m = [typeOf(e.from), typeOf(e.to)].find((x) => x === "event" || x === "command" || x === "query");
  if (m === "event") return C.mint;
  if (m === "query") return C.teal;
  if (m === "command") return C.blueHi;
  return e.technologies.includes("event") ? C.mint : C.blueHi;
}

function toElements(vm: ViewModel, mode: GraphMode, focus: string | undefined, pack: boolean): ElementDefinition[] {
  const maxIn = Math.max(1, ...vm.nodes.map((n) => n.inbound));
  const typeById = new Map(vm.nodes.map((n) => [n.id, n.type]));
  const els: ElementDefinition[] = vm.nodes.map((n) => {
    const tc = TYPE_COLOR[n.type] ?? TYPE_COLOR.system;
    const scale = mode === "topology" ? 1 + 1.2 * Math.sqrt(n.inbound / maxIn) : 1;
    const size = Math.round((BASE_SIZE[n.type] ?? 14) * (n.hub && (n.type === "service" || n.type === "channel") ? 1.35 : 1) * scale * (focus === n.id ? 1.6 : 1));
    const tint = n.type === "domain" || n.type === "subdomain" ? domainTint(n.domainId ?? n.id.split(":")[1]) : tc.border;
    return {
      group: "nodes",
      data: {
        id: n.id,
        parent: n.parent,
        label: mode === "topology" && n.rank && !n.box ? `#${n.rank} ${n.label}` : n.label,
        type: n.type,
        hub: n.hub ? 1 : 0,
        box: n.box ? 1 : 0,
        shape: SHAPE[n.type] ?? "ellipse",
        fill: tc.fill,
        border: tint,
        boxFill: hexA(n.type === "system" ? C.blueHi : tint, n.type === "system" ? 0.07 : 0.1),
        size,
        attn: n.findings > 0 ? 1 : 0,
        isFocus: focus === n.id ? 1 : 0,
        pack: pack ? 1 : 0,
        node: n.node,
      },
    };
  });
  for (const e of vm.edges) {
    const line = lineOf(e.provenance);
    els.push({
      group: "edges",
      data: {
        id: e.id,
        source: e.from,
        target: e.to,
        color: edgeColor(e, (id) => typeById.get(id) ?? ""),
        line: line === "derived" ? "dashed" : line === "pinned" ? "dotted" : "solid",
        width: 1 + Math.min(3, Math.log2(e.weight + 1) * 0.6) + (line === "declared" ? 0.9 : 0),
        label: mode === "topology" ? (e.weight > 1 ? String(e.weight) : (e.label ?? "")) : "",
        edge: e,
      },
    });
  }
  return els;
}

const kindOf = (ele: cytoscape.NodeSingular) => (ele.data("box") === 1 ? "box" : ele.data("hub") === 1 ? "hub" : "leaf");

function stylesheet(fontFor: (kind: "box" | "hub" | "leaf") => number, big: boolean, compact: boolean): StylesheetJson {
  return [
    {
      selector: "node",
      style: {
        shape: "data(shape)" as never,
        width: "data(size)",
        height: "data(size)",
        "background-color": "data(fill)",
        "border-width": 1.5,
        "border-color": "data(border)",
        label: "data(label)",
        color: C.onDark,
        "font-family": FONT,
        "font-size": ((ele: cytoscape.NodeSingular) => fontFor(kindOf(ele))) as never,
        "font-weight": 500,
        "text-valign": "bottom",
        "text-halign": "center",
        "text-margin-y": 4,
        "text-outline-color": C.ink2,
        "text-outline-width": 2.5,
        "text-outline-opacity": 0.95,
        "text-max-width": ((ele: cytoscape.NodeSingular) => `${Math.round(fontFor(kindOf(ele)) * 17)}px`) as never,
        "text-wrap": "ellipsis",
        "min-zoomed-font-size": 12,
      },
    },
    { selector: "node[hub = 1]", style: { "font-weight": 650, "min-zoomed-font-size": 9, "border-width": 2 } },
    // the packed map reserves room for each label (two lines of ~110 px), so labels keep a fixed size there
    { selector: "node[pack = 1][hub = 1][box = 0]", style: { "font-size": 12.5, "text-wrap": "wrap", "text-max-width": "112px", "min-zoomed-font-size": 6, "line-height": 1.1 } as never },
    { selector: 'node[type = "command"]', style: { "background-color": C.ink3, "border-color": C.amber, "border-width": 1.8 } },
    {
      selector: "node[box = 1]",
      style: {
        shape: "round-rectangle",
        "background-color": "data(boxFill)",
        "background-opacity": 1,
        "border-width": 1.2,
        "border-color": "data(border)",
        "border-opacity": 0.75,
        padding: compact ? "10px" : "16px",
        "text-valign": "top",
        "text-halign": "center",
        "text-margin-y": -4,
        "font-family": MONO,
        "font-weight": 650,
        "text-max-width": ((ele: cytoscape.NodeSingular) => `${Math.round(Math.max(ele.width(), fontFor("box") * 24))}px`) as never,
        color: "data(border)",
        "text-outline-width": 0,
        "min-zoomed-font-size": 0,
      } as never,
    },
    { selector: 'node[box = 1][type = "system"]', style: { color: C.onDark, "font-family": FONT } },
    // the packed map sizes every box for its label at these sizes
    { selector: "node[pack = 1][box = 1]", style: { "font-size": 14, "text-max-width": "1000px", "min-zoomed-font-size": 5 } as never },
    { selector: 'node[pack = 1][box = 1][type = "system"]', style: { "font-size": 12.5 } },
    { selector: "node[attn = 1][box = 0]", style: { "underlay-color": C.amber, "underlay-padding": 4, "underlay-opacity": 0.45, "underlay-shape": "ellipse" } as never },
    { selector: "node[isFocus = 1]", style: { "border-color": C.mint, "border-width": 4, "underlay-color": C.mint, "underlay-padding": 8, "underlay-opacity": 0.35 } as never },
    {
      selector: "edge",
      style: {
        width: "data(width)",
        "line-color": "data(color)",
        "line-style": "data(line)" as never,
        "line-dash-pattern": [6, 4],
        "target-arrow-shape": big ? "none" : "triangle",
        "target-arrow-color": "data(color)",
        "arrow-scale": 0.7,
        "curve-style": big ? "straight" : "bezier",
        "control-point-step-size": 18,
        opacity: big ? 0.25 : 0.4,
        label: "data(label)",
        "font-family": MONO,
        "font-size": 8,
        color: C.mutedDark,
        "text-background-color": C.ink2,
        "text-background-opacity": 0.85,
        "text-background-padding": "2px",
        "min-zoomed-font-size": 6,
      },
    },
    { selector: 'edge[line = "dotted"]', style: { "line-dash-pattern": [1.5, 3.5], "line-cap": "round" } as never },
    { selector: ".faded", style: { opacity: 0.1 } },
    { selector: "node.faded[box = 1]", style: { opacity: 0.4 } },
    { selector: "edge.near", style: { opacity: 0.95, "z-index": 9 } },
    { selector: "edge.dim", style: { opacity: 0.1 } },
    { selector: "node.near", style: { "min-zoomed-font-size": 0 } },
  ];
}

/** Fits the graph into the part of the canvas below `top` px (overlay cards), never above zoom 1.3. */
function fitBelow(cy: Core, pad: number, top: number) {
  const bb = cy.elements().boundingBox();
  const w = cy.width() - 2 * pad;
  const h = cy.height() - 2 * pad - top;
  if (bb.w <= 0 || bb.h <= 0 || w <= 0 || h <= 0) {
    cy.fit(cy.elements(), pad);
    return;
  }
  const z = Math.min(1.3, w / bb.w, h / bb.h);
  cy.zoom(z);
  cy.pan({ x: pad + (w - bb.w * z) / 2 - bb.x1 * z, y: pad + top + (h - bb.h * z) / 2 - bb.y1 * z });
}

export const GraphCanvas = forwardRef<GraphCanvasHandle, GraphCanvasProps>(function GraphCanvas(props, ref) {
  const { graph, lens, mode = "map", layout = "fcose", focus, max, compact = false, ariaLabel, topInset = 0 } = props;
  const host = useRef<HTMLDivElement>(null);
  const cyRef = useRef<Core | null>(null);
  const cb = useRef(props);
  useEffect(() => {
    cb.current = props;
  });
  const zoomRef = useRef(1);
  // the view re-fits on resize until the user pans or zooms
  const autoFit = useRef(true);
  const modeRef = useRef(mode);
  modeRef.current = mode;
  const [busy, setBusy] = useState(true);

  // boxes (domain > system > service) on the lenses that group, and always in Topology mode (Kiali's namespace boxes)
  const compound = mode === "topology" || lens === "systems" || lens === "domains" || lens === "teams";
  const vm = useMemo(() => viewModel(graph, { max, lens, focus, compound }), [graph, max, lens, focus, compound]);
  useEffect(() => cb.current.onModel?.(vm), [vm]);
  const big = vm.nodes.length > 350 || vm.edges.length > 700;

  useImperativeHandle(ref, () => ({
    fit: () => cyRef.current && fitBelow(cyRef.current, 30, topInset),
    zoomIn: () => cyRef.current && cyRef.current.zoom({ level: cyRef.current.zoom() * 1.25, renderedPosition: { x: cyRef.current.width() / 2, y: cyRef.current.height() / 2 } }),
    zoomOut: () => cyRef.current && cyRef.current.zoom({ level: cyRef.current.zoom() / 1.25, renderedPosition: { x: cyRef.current.width() / 2, y: cyRef.current.height() / 2 } }),
  }));

  // Hub labels keep a legible on-screen size at every zoom (the model font
  // grows as the view zooms out); other labels appear once zoomed in.
  // box labels: always ~12 px on screen; hub labels: ~12 px down to zoom 0.55, then
  // they shrink and hide (min-zoomed-font-size) until the user zooms in; others: 10 px
  const fontFor = (kind: "box" | "hub" | "leaf") => {
    const z = zoomRef.current || 1;
    const base = compact ? 11 : 12.5;
    if (kind === "box") return Math.min(80, Math.max(10, base / z));
    if (kind === "hub") return Math.min(48, Math.max(10, base / Math.max(z, modeRef.current === "topology" ? 0.28 : 0.55)));
    return 10;
  };

  useEffect(() => {
    register();
    const cy = cytoscape({ container: host.current!, minZoom: 0.03, maxZoom: 4, wheelSensitivity: 0.25, boxSelectionEnabled: false, autoungrabify: false });
    cyRef.current = cy;
    const nodeOf = (e: EventObject) => e.target.data("node") as GraphNode | undefined;
    cy.on("tap", "node", (e) => {
      const n = nodeOf(e);
      if (n) cb.current.onTap?.(n);
    });
    cy.on("dbltap", "node", (e) => {
      const n = nodeOf(e);
      if (n) cb.current.onOpen?.(n);
    });
    cy.on("mouseover", "node", (e) => {
      if (cy.nodes().length > 900) return;
      const nb = e.target.closedNeighborhood();
      cy.batch(() => {
        cy.elements().not(nb.union(nb.ancestors())).addClass("faded");
        nb.addClass("near");
      });
    });
    cy.on("mouseout", "node", () => cy.batch(() => cy.elements().removeClass("faded").not(".dim").removeClass("near")));
    let raf = 0;
    cy.on("zoom", () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(() => {
        const z = cy.zoom();
        if (Math.abs(z - zoomRef.current) / zoomRef.current > 0.08) {
          zoomRef.current = z;
          cy.style().update();
        }
      });
    });
    document.fonts?.ready.then(() => !cy.destroyed() && cy.style().update());
    const stop = () => (autoFit.current = false);
    cy.on("tapstart", stop);
    host.current!.addEventListener("wheel", stop, { passive: true });
    const ro = new ResizeObserver(() => {
      cy.resize();
      if (autoFit.current && cy.elements().nonempty()) {
        fitBelow(cy, cb.current.compact ? 16 : 36, cb.current.topInset ?? 0);
        zoomRef.current = cy.zoom();
        cy.style().update();
      }
    });
    ro.observe(host.current!);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      cy.destroy();
      cyRef.current = null;
    };
  }, []);

  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    cy.style(stylesheet(fontFor, big, compact));
    // eslint-disable-next-line react-hooks/exhaustive-deps -- fontFor reads refs
  }, [big, compact]);

  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    let stale = false;
    setBusy(true);
    const pack = compound && mode === "map";
    const els = toElements(vm, mode, focus, pack);
    // a labelled node takes the room of its label (at ~12 px), so labels do not pile up
    const nodes = els
      .filter((e) => e.group === "nodes")
      .map((e) => {
        const size = e.data.size as number;
        const label = String(e.data.label ?? "");
        const lw = Math.min(label.length, 34) * 8.4 + 16;
        // packed map: a hub label wraps at 112 px (12.5 px font, ~7.2 px a character)
        const twoLines = pack && label.length > 15;
        const w = e.data.hub ? Math.max(size, pack ? (twoLines ? 124 : label.length * 7.2 + 14) : lw) : size + 6;
        const h = size + (e.data.hub ? (twoLines ? 38 : 22) : 6);
        return { id: e.data.id!, parent: e.data.parent as string | undefined, w, h, weight: (e.data.node as GraphNode).metrics.inbound, minW: e.data.box ? (pack ? label.length * (e.data.type === "system" ? 7.6 : 9) + 24 : lw) : undefined };
      });
    const edges = els.filter((e) => e.group === "edges").map((e) => ({ id: e.data.id!, source: e.data.source as string, target: e.data.target as string }));
    // grouping lenses in Map mode: the packed map (instant, no overlap); everything else: fcose in the worker
    const positions = pack ? Promise.resolve(packLayout(nodes, { aspect: Math.max(1, (cy.width() || 1200) / Math.max(1, (cy.height() || 700) - topInset)) })) : layoutAsync({ nodes, edges, name: layout, compact });
    positions.then((pos) => {
      if (stale || cy.destroyed()) return;
      cy.batch(() => {
        cy.elements().remove();
        cy.add(els.filter((e) => e.group === "nodes").map((e) => (pos[e.data.id!] ? { ...e, position: pos[e.data.id!] } : e)));
      });
      const addEdges = () => {
        if (stale || cy.destroyed()) return;
        cy.add(els.filter((e) => e.group === "edges"));
        // labels scale with the zoom, so fit, restyle, and fit again with the final label sizes
        autoFit.current = true;
        for (let i = 0; i < 2; i++) {
          fitBelow(cy, compact ? 16 : 36, topInset);
          zoomRef.current = cy.zoom();
          cy.style().update();
        }
        if (focus) {
          const f = cy.getElementById(focus);
          if (f.nonempty()) {
            cy.edges().not(f.connectedEdges()).addClass("dim");
            f.connectedEdges().addClass("near");
          }
        }
        setBusy(false);
      };
      // progressive: nodes first, edges on the next frame
      if (els.length > 500) requestAnimationFrame(addEdges);
      else addEdges();
    });
    return () => {
      stale = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- topInset is read once per layout
  }, [vm, mode, layout, focus, compact, compound]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    const cy = cyRef.current;
    if (!cy) return;
    const pan = 60;
    const k = e.key;
    const mid = { x: cy.width() / 2, y: cy.height() / 2 };
    if (k === "+" || k === "=") cy.zoom({ level: cy.zoom() * 1.2, renderedPosition: mid });
    else if (k === "-") cy.zoom({ level: cy.zoom() / 1.2, renderedPosition: mid });
    else if (k === "0") fitBelow(cy, 30, topInset);
    else if (k === "ArrowLeft") cy.panBy({ x: pan, y: 0 });
    else if (k === "ArrowRight") cy.panBy({ x: -pan, y: 0 });
    else if (k === "ArrowUp") cy.panBy({ x: 0, y: pan });
    else if (k === "ArrowDown") cy.panBy({ x: 0, y: -pan });
    else return;
    autoFit.current = k === "0";
    e.preventDefault();
  };

  return (
    <>
      {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions, jsx-a11y/no-noninteractive-tabindex -- role=application canvas with its own keyboard model */}
      <div ref={host} className="canvas" tabIndex={0} role="application" aria-roledescription="graph" aria-label={ariaLabel} aria-busy={busy} onKeyDown={onKeyDown} />
      {busy && (
        <div className="gbusy" role="status">
          <span className="gspin" aria-hidden="true" />
          <span>Laying out {vm.nodes.length.toLocaleString("en")} nodes…</span>
        </div>
      )}
    </>
  );
});
