// Thin React wrapper around Cytoscape.js (no wrapper library). Cytoscape draws
// on a canvas and takes its styles as JS objects, so the strict CSP
// (style-src 'self') is unaffected.
import cytoscape, { type Core, type ElementDefinition, type EventObject, type LayoutOptions, type StylesheetJson } from "cytoscape";
import dagre from "cytoscape-dagre";
import fcose from "cytoscape-fcose";
import { forwardRef, useEffect, useImperativeHandle, useMemo, useRef } from "react";
import type { Graph, GraphNode } from "../api/types";
import { matches, type Expr, type Subject } from "../lib/expr";
import { C, domainTint, TECH_COLOR } from "../lib/theme";

let registered = false;
function register() {
  if (registered) return;
  // Cytoscape injects <style id="__________cytoscape_stylesheet"> (one rule:
  // position:relative on its container) unless an element with that id exists.
  // Our strict CSP (style-src 'self') would block it and log a violation; the
  // rule is not needed (.canvas is position:absolute), so pre-empt it with an
  // inert placeholder.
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

export type LayoutName = "fcose" | "dagre" | "concentric";
export type CytoHandle = { fit: () => void; zoomIn: () => void; zoomOut: () => void; center: (id: string) => void };
export type CytoProps = {
  graph: Graph;
  layout: LayoutName;
  boxes: boolean;
  edgeLabels: boolean;
  rankBadges: boolean;
  attention: Set<string>;
  find?: Expr;
  hide?: Expr;
  selected?: string;
  focus?: string;
  compact?: boolean;
  ariaLabel: string;
  onSelect?: (id: string | undefined, group?: "nodes" | "edges") => void;
  onFocus?: (node: GraphNode) => void;
  onActivate?: (node: GraphNode) => void;
  onStats?: (s: { visibleNodes: number; visibleEdges: number; found: number }) => void;
};

const reducedMotion = () => typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
const FONT = '"Bricolage", ui-sans-serif, system-ui, sans-serif';
const MONO = '"JetBrains Mono", ui-monospace, Menlo, monospace';

const SHAPE: Record<string, string> = {
  "bounded-context": "ellipse",
  experience: "round-rectangle",
  agent: "round-hexagon",
  platform: "round-diamond",
  "test-double": "ellipse",
};

export function nodeSubject(n: GraphNode): Subject {
  return {
    id: n.id,
    label: n.label,
    type: n.type,
    domain: n.domainId ?? n.parent,
    kind: n.kind,
    classification: n.classification,
    inbound: n.metrics.inbound,
    outbound: n.metrics.outbound,
    rank: n.metrics.rank,
    findings: n.findings,
    node: true,
    orphan: n.metrics.inbound + n.metrics.outbound === 0,
  };
}

function toElements(g: Graph, boxes: boolean, rankBadges: boolean, attention: Set<string>, focus?: string): ElementDefinition[] {
  const leaf = g.nodes.filter((n) => !(n.type === "domain" && g.nodes.some((m) => m.parent === n.id)));
  const maxIn = Math.max(1, ...leaf.map((n) => n.metrics.inbound));
  const parents = new Set(g.nodes.filter((n) => n.parent).map((n) => n.parent));
  const els: ElementDefinition[] = [];
  for (const n of g.nodes) {
    const isBox = n.type === "domain" && parents.has(n.id);
    if (isBox && !boxes) continue;
    const tint = domainTint(n.domainId ?? n.parent ?? n.id);
    const scale = Math.sqrt(n.metrics.inbound / maxIn);
    const size = n.type === "event" ? 10 : n.type === "domain" ? 70 + 40 * scale : 20 + 28 * scale;
    const label = rankBadges && n.metrics.rank && n.type !== "event" && !isBox ? `#${n.metrics.rank} ${n.label}` : n.label;
    els.push({
      group: "nodes",
      data: {
        id: n.id,
        parent: boxes && n.parent ? n.parent : undefined,
        label: isBox ? n.label.toUpperCase() : label,
        type: isBox ? "box" : n.type,
        kind: n.kind ?? "",
        shape: n.type === "event" ? "diamond" : n.type === "domain" ? "round-rectangle" : (SHAPE[n.kind ?? ""] ?? "ellipse"),
        tint,
        size,
        core: n.classification === "Core" ? 1 : 0,
        dashed: n.kind === "test-double" ? 1 : 0,
        attn: attention.has(n.id) ? 1 : 0,
        isFocus: focus === n.id ? 1 : 0,
        node: n,
      },
    });
  }
  const ids = new Set(els.map((e) => e.data.id));
  for (const e of g.edges) {
    if (!ids.has(e.from) || !ids.has(e.to)) continue;
    const style = e.provenance.includes("declared") ? "solid" : e.provenance.includes("derived") ? "dashed" : "dotted";
    els.push({
      group: "edges",
      data: {
        id: `e:${e.id}`,
        source: e.from,
        target: e.to,
        color: TECH_COLOR[e.technology],
        lineStyle: style,
        width: 1.1 + Math.min(3.2, Math.log2(e.weight + 1) * 0.8),
        label: e.label ?? (e.weight > 1 ? String(e.weight) : ""),
        edge: e,
      },
    });
  }
  return els;
}

function stylesheet(compact: boolean, edgeLabels: boolean): StylesheetJson {
  return [
    {
      selector: "node",
      style: {
        shape: "data(shape)" as never,
        width: "data(size)",
        height: "data(size)",
        "background-color": C.ink3,
        "border-width": 2,
        "border-color": "data(tint)",
        label: "data(label)",
        color: C.onDark,
        "font-family": FONT,
        "font-size": compact ? 10 : 10.5,
        "font-weight": 500,
        "text-valign": "bottom",
        "text-halign": "center",
        "text-margin-y": 4,
        "text-outline-color": C.ink2,
        "text-outline-width": 2.5,
        "text-outline-opacity": 0.95,
        "text-max-width": "120px",
        "text-wrap": "ellipsis",
        "min-zoomed-font-size": compact ? 0 : 5,
        "transition-property": "opacity",
        "transition-duration": reducedMotion() ? 0 : 150,
      },
    },
    { selector: "node[core = 1]", style: { "border-width": 3.2, "background-color": "#1a3f5e" } },
    { selector: "node[dashed = 1]", style: { "border-style": "dashed" } },
    { selector: 'node[type = "event"]', style: { "background-color": C.mint, "border-width": 0, "font-size": 8.5, "min-zoomed-font-size": 10, color: C.mutedDark, "text-max-width": "100px" } },
    {
      selector: 'node[type = "domain"]',
      style: { "background-color": "data(tint)", "background-opacity": 0.16, "border-width": 1.5, "text-valign": "center", "text-margin-y": 0, "font-weight": 650, "font-size": 11.5, "text-max-width": "64px", "text-wrap": "wrap" },
    },
    {
      selector: 'node[type = "box"]',
      style: {
        shape: "round-rectangle",
        "background-color": "data(tint)",
        "background-opacity": 0.055,
        "border-width": 1,
        "border-color": "data(tint)",
        "border-opacity": 0.55,
        padding: "16px",
        label: "data(label)",
        "font-family": MONO,
        "font-size": 13,
        "font-weight": 600,
        color: "data(tint)",
        "text-valign": "top",
        "text-halign": "center",
        "text-margin-y": -5,
        "text-outline-width": 0,
        "min-zoomed-font-size": 5,
      },
    },
    { selector: "node[attn = 1]", style: { "underlay-color": C.amber, "underlay-padding": 5, "underlay-opacity": 0.6, "underlay-shape": "ellipse" } as never },
    { selector: "node[isFocus = 1]", style: { "border-color": C.mint, "border-width": 4 } },
    {
      selector: "edge",
      style: {
        width: "data(width)",
        "line-color": "data(color)",
        "line-style": "data(lineStyle)" as never,
        "line-dash-pattern": [6, 4],
        "target-arrow-shape": "triangle",
        "target-arrow-color": "data(color)",
        "arrow-scale": 0.75,
        "curve-style": "bezier",
        "control-point-step-size": 22,
        opacity: 0.72,
        label: edgeLabels ? "data(label)" : "",
        "font-family": MONO,
        "font-size": 8,
        color: C.mutedDark,
        "text-background-color": C.ink2,
        "text-background-opacity": 0.85,
        "text-background-padding": "2px",
        "text-rotation": "autorotate",
        "min-zoomed-font-size": 6,
      },
    },
    { selector: 'edge[lineStyle = "dotted"]', style: { "line-dash-pattern": [1.5, 3.5], "line-cap": "round" } as never },
    { selector: ".hidden", style: { display: "none" } },
    { selector: ".faded", style: { opacity: 0.12 } },
    { selector: 'node.faded[type = "box"]', style: { opacity: 0.35 } },
    { selector: ".found", style: { "underlay-color": C.mint, "underlay-padding": 6, "underlay-opacity": 0.45, "underlay-shape": "ellipse" } as never },
    { selector: "edge.found", style: { opacity: 1, width: 4 } },
    { selector: "node:selected", style: { "border-color": C.white, "border-width": 3.5, "underlay-color": C.mint, "underlay-padding": 7, "underlay-opacity": 0.4, "underlay-shape": "ellipse" } as never },
    { selector: 'node[type = "box"]:selected', style: { "border-width": 2, "border-color": C.mint, "underlay-opacity": 0 } as never },
    { selector: "edge:selected", style: { opacity: 1, width: 4.5, "z-index": 10 } },
    { selector: "edge.near", style: { opacity: 1 } },
  ];
}

function layoutOptions(name: LayoutName, compact: boolean, n: number): LayoutOptions {
  const animate = !reducedMotion() && n < 400;
  switch (name) {
    case "dagre":
      return { name: "dagre", rankDir: "LR", nodeSep: 14, rankSep: compact ? 70 : 110, edgeSep: 6, fit: true, padding: 28, animate: false, nodeDimensionsIncludeLabels: true } as LayoutOptions;
    case "concentric":
      return {
        name: "concentric",
        concentric: (node: cytoscape.NodeSingular) => (node.data("node") as GraphNode | undefined)?.metrics.inbound ?? 0,
        levelWidth: () => 2,
        minNodeSpacing: 14,
        fit: true,
        padding: 28,
        animate,
        animationDuration: 400,
      } as LayoutOptions;
    default:
      return {
        name: "fcose",
        quality: n > 300 ? "default" : "proof",
        randomize: true,
        animate,
        animationDuration: 450,
        fit: true,
        padding: 28,
        nodeDimensionsIncludeLabels: true,
        packComponents: true,
        nodeRepulsion: () => (compact ? 5000 : 7000),
        idealEdgeLength: () => (compact ? 70 : 95),
        edgeElasticity: () => 0.4,
        nestingFactor: 0.12,
        gravity: 0.35,
        gravityCompound: 1.4,
        gravityRangeCompound: 1.6,
        numIter: 2600,
        tile: true,
        tilingPaddingVertical: 14,
        tilingPaddingHorizontal: 14,
      } as LayoutOptions;
  }
}

export const CytoGraph = forwardRef<CytoHandle, CytoProps>(function CytoGraph(props, ref) {
  const { graph, layout, boxes, edgeLabels, rankBadges, attention, find, hide, selected, focus, compact = false, ariaLabel } = props;
  const host = useRef<HTMLDivElement>(null);
  const cyRef = useRef<Core | null>(null);
  const cb = useRef(props);
  cb.current = props;

  useImperativeHandle(ref, () => ({
    fit: () => cyRef.current?.animate({ fit: { eles: cyRef.current.elements(":visible"), padding: 28 } }, { duration: reducedMotion() ? 0 : 250 }),
    zoomIn: () => cyRef.current && cyRef.current.zoom({ level: cyRef.current.zoom() * 1.25, renderedPosition: { x: cyRef.current.width() / 2, y: cyRef.current.height() / 2 } }),
    zoomOut: () => cyRef.current && cyRef.current.zoom({ level: cyRef.current.zoom() / 1.25, renderedPosition: { x: cyRef.current.width() / 2, y: cyRef.current.height() / 2 } }),
    center: (id: string) => {
      const el = cyRef.current?.getElementById(id);
      if (el && el.nonempty()) cyRef.current!.animate({ center: { eles: el }, zoom: Math.max(cyRef.current!.zoom(), 1.1) }, { duration: reducedMotion() ? 0 : 250 });
    },
  }));

  // create once
  useEffect(() => {
    register();
    const cy = cytoscape({
      container: host.current!,
      style: stylesheet(compact, edgeLabels),
      minZoom: 0.08,
      maxZoom: 4,
      wheelSensitivity: 0.25,
      boxSelectionEnabled: false,
      selectionType: "single",
    });
    cyRef.current = cy;
    const nodeOf = (e: EventObject) => e.target.data("node") as GraphNode | undefined;
    cy.on("tap", (e) => {
      if (e.target === cy) cb.current.onSelect?.(undefined);
      else cb.current.onSelect?.(e.target.id(), e.target.isNode() ? "nodes" : "edges");
    });
    cy.on("dbltap", "node", (e) => {
      const n = nodeOf(e);
      if (n) cb.current.onFocus?.(n);
    });
    cy.on("tap", "node", (e) => {
      const n = nodeOf(e);
      if (n && cb.current.onActivate) cb.current.onActivate(n);
    });
    document.fonts?.ready.then(() => !cy.destroyed() && cy.style().update());
    const ro = new ResizeObserver(() => cy.resize());
    ro.observe(host.current!);
    return () => {
      ro.disconnect();
      cy.destroy();
      cyRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- created once
  }, []);

  useEffect(() => {
    cyRef.current?.style(stylesheet(compact, edgeLabels));
  }, [compact, edgeLabels]);

  const elements = useMemo(() => toElements(graph, boxes, rankBadges, attention, focus), [graph, boxes, rankBadges, attention, focus]);

  // (re)build + layout when the data, grouping, hide expression or layout change
  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    cy.batch(() => {
      cy.elements().remove();
      cy.add(elements);
      if (hide) cy.nodes().forEach((n) => {
        const gn = n.data("node") as GraphNode | undefined;
        if (gn && n.data("type") !== "box" && matches(hide, nodeSubject(gn))) n.addClass("hidden");
      });
      if (hide) cy.edges().forEach((e) => {
        const ge = e.data("edge");
        if (matches(hide, { id: ge.id, label: ge.label, technology: ge.technology, provenance: ge.provenance, weight: ge.weight, from: ge.from, to: ge.to, edge: true })) e.addClass("hidden");
      });
      // a box whose children are all hidden goes too
      cy.nodes('[type = "box"]').forEach((b) => {
        const kids = b.children();
        if (kids.nonempty() && kids.filter(".hidden").length === kids.length) b.addClass("hidden");
      });
    });
    const visible = cy.elements().not(".hidden");
    if (!visible.length) return;
    const run = visible.layout(layoutOptions(layout, compact, visible.nodes().length));
    // small graphs (domain view, a focus of 3 nodes) would otherwise be fitted
    // at a huge zoom; cap it so labels keep their design size
    run.one("layoutstop", () => {
      if (cy.zoom() > 1.25) {
        cy.zoom(1.25);
        cy.center(visible);
      }
    });
    run.run();
  }, [elements, layout, hide, compact]);

  // find + selection highlighting (no relayout)
  useEffect(() => {
    const cy = cyRef.current;
    if (!cy) return;
    cy.batch(() => {
      cy.elements().removeClass("found faded near");
      cy.$(":selected").unselect();
      let found = 0;
      if (find) {
        cy.nodes().forEach((n) => {
          const gn = n.data("node") as GraphNode | undefined;
          if (gn && n.data("type") !== "box" && matches(find, nodeSubject(gn))) {
            n.addClass("found");
            found++;
          }
        });
        cy.edges().forEach((e) => {
          const ge = e.data("edge");
          if (matches(find, { id: ge.id, label: ge.label, technology: ge.technology, provenance: ge.provenance, weight: ge.weight, from: ge.from, to: ge.to, edge: true })) {
            e.addClass("found");
            found++;
          }
        });
      }
      const sel = selected ? cy.getElementById(selected) : undefined;
      if (sel && sel.nonempty()) {
        sel.select();
        const el = sel as unknown as cytoscape.CollectionReturnValue;
        let keep: cytoscape.CollectionReturnValue;
        if (el.nodes().nonempty()) keep = el.data("type") === "box" ? el.union(el.descendants()).union(el.descendants().connectedEdges()) : el.closedNeighborhood();
        else keep = el.union(el.connectedNodes());
        const withParents = keep.union(keep.nodes().ancestors());
        cy.elements().not(withParents).addClass("faded");
        keep.edges().addClass("near");
      } else if (find && found) {
        const keep = cy.elements(".found");
        const keepNodes = keep.nodes().union(keep.edges().connectedNodes());
        cy.elements().not(keep.union(keepNodes).union(keepNodes.ancestors()).union(keep.nodes().edgesWith(keep.nodes()))).addClass("faded");
      }
      cb.current.onStats?.({ visibleNodes: cy.nodes().not(".hidden").filter((n) => n.data("type") !== "box").length, visibleEdges: cy.edges(":visible").length, found });
    });
  }, [find, selected, elements, hide]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    const cy = cyRef.current;
    if (!cy) return;
    const pan = 60;
    const k = e.key;
    if (k === "+" || k === "=") cy.zoom({ level: cy.zoom() * 1.2, renderedPosition: { x: cy.width() / 2, y: cy.height() / 2 } });
    else if (k === "-") cy.zoom({ level: cy.zoom() / 1.2, renderedPosition: { x: cy.width() / 2, y: cy.height() / 2 } });
    else if (k === "0") cy.fit(cy.elements(":visible"), 28);
    else if (k === "ArrowLeft") cy.panBy({ x: pan, y: 0 });
    else if (k === "ArrowRight") cy.panBy({ x: -pan, y: 0 });
    else if (k === "ArrowUp") cy.panBy({ x: 0, y: pan });
    else if (k === "ArrowDown") cy.panBy({ x: 0, y: -pan });
    else if (k === "Escape") cb.current.onSelect?.(undefined);
    else if (k === "Enter" && selected) {
      const n = cy.getElementById(selected);
      const gn = n.nonempty() ? (n.data("node") as GraphNode | undefined) : undefined;
      if (gn) cb.current.onFocus?.(gn);
    } else return;
    e.preventDefault();
  };

  // oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions, jsx-a11y/no-noninteractive-tabindex -- role=application canvas with its own keyboard model
  return <div ref={host} className="canvas" tabIndex={0} role="application" aria-roledescription="graph" aria-label={ariaLabel} onKeyDown={onKeyDown} />;
});
