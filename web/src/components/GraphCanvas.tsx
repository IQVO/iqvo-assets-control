// The architecture graph canvas, in WebGL: sigma.js v3 over a graphology
// graph (the fleet's 1,600 nodes and 4,500 relationships in one frame).
// Domains are translucent hulls drawn on a canvas layer under the edges;
// nodes are disks coloured per type with a pictogram; edges say how the
// systems talk (dashed = asynchronous events, solid = REST / MCP / A2A,
// arrowhead in the direction of the call or flow, see lib/edgeProgram.ts).
//
// Every view change (lens, detail, focus, depth, filters) keeps the nodes
// already drawn and tweens them to their new places (~500 ms, eased) while
// the camera glides to the new frame; a focus re-lays out radially (focus
// centred, one ring per BFS depth); hover lights the neighbours and fades the
// rest; the focused / hovered edges flow. prefers-reduced-motion = instant.
//
// CSP: no inline <style> or eval; sigma sets element.style only; pictograms
// are data: URLs; the layout worker is a same-origin module.
import { MultiDirectedGraph } from "graphology";
import { forwardRef, useEffect, useImperativeHandle, useMemo, useRef, useState } from "react";
import Sigma from "sigma";
import type { Graph, GraphNode } from "../api/types";
import { edgeClock } from "../lib/edgeProgram";
import { viewModel, type EdgeKind, type ViewModel, type ViewNode } from "../lib/graphModel";
import { BG, bboxOf, easeInOut, EdgeProgram, edgeAttrs, fitState, HOVER_MS, makeDrawLabel, drawHover, mix, MONO, NodeProgram, nodeAttrs, reducedMotion, TWEEN_MS, withAlpha, WORLD, FONT, type BBox, type EdgeAttrs, type GraphMode, type NodeAttrs } from "../lib/graphRender";
import { EDGE_STYLE, hullColor, iconPath, NODE_SIZE } from "../lib/graphTheme";
import { paddedHull, traceRounded, type Pt } from "../lib/hull";
import { cellSize, isRoomy, layoutAsync, radialLayout, rankRings, seedPositions, type LayoutName, type LayoutNode, type Positions } from "../lib/layout";
import { C, hexA } from "../lib/theme";
import "../styles/graph.css";

export type { GraphMode } from "../lib/graphRender";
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
  /** Resource types and edge kinds hidden by the legend. */
  hiddenTypes?: string[];
  hiddenKinds?: EdgeKind[];
  /** The unfocused lens graph: drawn faded around a focused neighbourhood ("rest: faded"). */
  context?: Graph;
  onTap?: (n: GraphNode) => void;
  onOpen?: (n: GraphNode) => void;
  onModel?: (vm: ViewModel) => void;
  /** Canvas pixels at the top covered by overlay cards: the fit keeps the graph below them. */
  topInset?: number;
  /** Canvas pixels at the right covered by the legend: the fit keeps the graph left of it. */
  rightInset?: number;
};

// ---------------------------------------------------------------- component

export const GraphCanvas = forwardRef<GraphCanvasHandle, GraphCanvasProps>(function GraphCanvas(props, ref) {
  const { graph, lens, mode = "map", layout = "fcose", focus, max, compact = false, ariaLabel, hiddenTypes, hiddenKinds, context } = props;
  const host = useRef<HTMLDivElement>(null);
  const sigmaRef = useRef<Sigma<NodeAttrs, EdgeAttrs> | null>(null);
  const graphRef = useRef(new MultiDirectedGraph<NodeAttrs, EdgeAttrs>());
  const cb = useRef(props);
  useEffect(() => {
    cb.current = props;
  });
  const [busy, setBusy] = useState(true);
  const [drawn, setDrawn] = useState("0/0");
  // interaction state read by the reducers and the hull layer
  const ui = useRef({ hovered: null as string | null, nbrs: new Set<string>(), hoverMix: 0, focus: undefined as string | undefined, focusDomain: undefined as string | undefined, autoFit: true, radii: [] as number[], hulls: true, roomy: false, fitBox: undefined as BBox | undefined, anim: 0, startFlow: () => {} });
  // positions of the last map (force) layouts, to seed and stabilise the next ones
  const mapCache = useRef<Positions>({});
  const layoutCache = useRef(new Map<string, { pos: Positions; radii: number[] }>());

  const hiddenT = (hiddenTypes ?? []).join(",");
  const hiddenK = (hiddenKinds ?? []).join(",");
  const vm = useMemo(
    () => viewModel(graph, { max, lens, focus, hiddenTypes: hiddenT ? hiddenT.split(",") : [], hiddenKinds: (hiddenK ? hiddenK.split(",") : []) as EdgeKind[], context }),
    [graph, max, lens, focus, hiddenT, hiddenK, context],
  );

  useImperativeHandle(ref, () => ({
    fit: () => fitView(true),
    zoomIn: () => void sigmaRef.current?.getCamera().animatedZoom({ duration: reducedMotion() ? 0 : 220 }),
    zoomOut: () => void sigmaRef.current?.getCamera().animatedUnzoom({ duration: reducedMotion() ? 0 : 220 }),
  }));

  function fitView(animate: boolean, box?: BBox) {
    const r = sigmaRef.current;
    if (!r) return;
    const g = graphRef.current;
    const pos: Positions = {};
    const ids: string[] = [];
    g.forEachNode((id, a) => {
      if (a.rest) return;
      pos[id] = { x: a.x, y: a.y };
      ids.push(id);
    });
    const b = box ?? bboxOf(pos, ids, 30);
    if (!b) return;
    const st = fitState(r as unknown as Sigma, b, cb.current.compact ? 14 : 40, cb.current.topInset ?? 0, cb.current.rightInset ?? 0);
    ui.current.autoFit = true;
    if (animate && !reducedMotion()) void r.getCamera().animate(st, { duration: TWEEN_MS, easing: "cubicInOut" });
    else r.getCamera().setState(st);
  }

  // ---- one sigma instance per mount
  useEffect(() => {
    const el = host.current!;
    // the graph is replaced on every view change (setGraph): always read the current one
    const G = () => graphRef.current;
    const state = ui.current;
    const labels = makeDrawLabel();
    const r = new Sigma<NodeAttrs, EdgeAttrs>(G(), el, {
      allowInvalidContainer: true,
      // sigma merges these with its defaults and compiles every class: replacing the default keys keeps
      // the shader count (and the first-frame compile time) down
      defaultNodeType: "circle",
      defaultEdgeType: "arrow",
      nodeProgramClasses: { circle: NodeProgram as never },
      edgeProgramClasses: { arrow: EdgeProgram as never, line: EdgeProgram as never },
      labelFont: FONT,
      labelSize: 12,
      labelWeight: "500",
      labelColor: { color: C.onDark },
      labelDensity: compact ? 0.9 : 0.55,
      labelGridCellSize: compact ? 90 : 130,
      labelRenderedSizeThreshold: compact ? 5 : 8.5,
      defaultDrawNodeLabel: labels.draw as never,
      defaultDrawNodeHover: drawHover as never,
      edgeLabelFont: MONO,
      edgeLabelSize: 10,
      edgeLabelColor: { color: C.mutedDark },
      renderEdgeLabels: false,
      zIndex: true,
      stagePadding: 0,
      minCameraRatio: 0.004,
      maxCameraRatio: 30,
      minEdgeThickness: 0.85,
      itemSizesReference: "screen",
      zoomToSizeRatioFunction: (x) => Math.sqrt(x),
      hideEdgesOnMove: false,
      enableEdgeEvents: false,
      nodeReducer: (id, d) => {
        const s = ui.current;
        const out: Record<string, unknown> = { ...d, hulls: s.hulls && (!s.focus || d.domain === s.focusDomain) };
        if (s.hovered && s.hoverMix > 0 && id !== s.hovered && !s.nbrs.has(id)) {
          const t = 0.8 * s.hoverMix;
          out.color = mix(d.color, BG, t);
          out.ringColor = mix(d.ringColor, BG, t);
          out.pictoColor = mix(d.pictoColor, BG, t);
          if (s.hoverMix > 0.5) {
            out.label = "";
            out.forceLabel = false;
          }
          out.zIndex = 0;
        } else if (s.hovered && (id === s.hovered || s.nbrs.has(id))) {
          out.forceLabel = true;
          out.zIndex = 4;
          if (id === s.hovered) out.highlighted = true;
        }
        return out;
      },
      edgeReducer: (_id, d) => {
        const s = ui.current;
        const e = d.view;
        const out: Record<string, unknown> = { ...d };
        const motion = !reducedMotion();
        if (s.hovered && s.hoverMix > 0) {
          if (e.from === s.hovered || e.to === s.hovered) {
            out.color = withAlpha(EDGE_STYLE[e.kind].color, 0.95);
            out.flow = motion ? 1 : 0;
            out.zIndex = 3;
            out.size = d.size + 0.5;
          } else {
            out.color = mix(d.color, "rgba(16,42,64,0)", 0.85 * s.hoverMix);
          }
        } else if (s.focus) {
          if (e.from === s.focus || e.to === s.focus) {
            out.color = withAlpha(EDGE_STYLE[e.kind].color, 0.95);
            out.flow = motion ? 1 : 0;
            out.zIndex = 2;
            out.size = d.size + 0.4;
          } else {
            // the links between neighbours stay readable but step back behind the focus's own
            out.color = withAlpha(d.color, 0.45);
            out.size = Math.max(0.6, d.size * 0.8);
          }
        }
        return out;
      },
    });
    r.setCustomBBox({ x: [-WORLD, WORLD], y: [-WORLD, WORLD] });
    sigmaRef.current = r;

    // ---- the hull layer, under the edges
    const hulls = r.createCanvas("hulls", { beforeLayer: "edges", style: { pointerEvents: "none" } as Partial<CSSStyleDeclaration> });
    const hctx = hulls.getContext("2d")!;
    const drawHulls = () => {
      const { width, height } = r.getDimensions();
      const dpr = window.devicePixelRatio || 1;
      if (hulls.width !== Math.round(width * dpr) || hulls.height !== Math.round(height * dpr)) {
        hulls.width = Math.round(width * dpr);
        hulls.height = Math.round(height * dpr);
      }
      hctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      hctx.clearRect(0, 0, width, height);
      const s = ui.current;
      // focus rings: one faint dotted circle per BFS depth
      if (s.focus && G().hasNode(s.focus) && s.radii.length > 1) {
        const fa = G().getNodeAttributes(s.focus);
        const c = r.graphToViewport(fa);
        hctx.save();
        hctx.setLineDash([2, 6]);
        hctx.strokeStyle = "rgba(255,255,255,0.13)";
        hctx.lineWidth = 1;
        hctx.font = `600 10px ${MONO}`;
        hctx.fillStyle = "rgba(163,184,199,0.75)";
        hctx.textAlign = "left";
        hctx.textBaseline = "alphabetic";
        s.radii.forEach((rad, d) => {
          if (!d || !rad) return;
          const e = r.graphToViewport({ x: fa.x + rad, y: fa.y });
          const pr = Math.hypot(e.x - c.x, e.y - c.y);
          hctx.beginPath();
          hctx.arc(c.x, c.y, pr, 0, Math.PI * 2);
          hctx.stroke();
          hctx.lineWidth = 3;
          hctx.strokeStyle = withAlpha(BG, 0.9);
          hctx.setLineDash([]);
          hctx.strokeText(`DEPTH ${d}`, c.x + pr * 0.71 + 6, c.y - pr * 0.71 - 4);
          hctx.fillText(`DEPTH ${d}`, c.x + pr * 0.71 + 6, c.y - pr * 0.71 - 4);
          hctx.setLineDash([2, 6]);
          hctx.strokeStyle = "rgba(255,255,255,0.13)";
          hctx.lineWidth = 1;
        });
        hctx.restore();
      }
      if (!s.hulls) return;
      const groups = new Map<string, (Pt & { r: number })[]>();
      const domainNode = new Set<string>();
      const domainName = new Map<string, string>();
      const k = 1 / Math.sqrt(r.getCamera().ratio);
      const focusDomain = s.focus && G().hasNode(s.focus) ? G().getNodeAttribute(s.focus, "domain") : undefined;
      G().forEachNode((_id, a) => {
        if (a.rest || !a.domain) return;
        // focus view (EventCatalog): only the focus's domain hull, behind the rings
        if (s.focus && a.domain !== focusDomain) return;
        if (a.rtype === "domain") {
          domainNode.add(a.domain);
          domainName.set(a.domain, a.label);
        }
        const p = r.graphToViewport(a);
        let l = groups.get(a.domain);
        if (!l) groups.set(a.domain, (l = []));
        l.push({ x: p.x, y: p.y, r: a.size * k });
      });
      const faded = s.hovered && s.hoverMix > 0 ? 1 - 0.6 * s.hoverMix : 1;
      const ppu = Math.min(width, height) / (r.getCamera().ratio * 2 * WORLD);
      for (const [dom, pts] of groups) {
        if (pts.length < 2 && !domainNode.has(dom)) continue;
        const poly = paddedHull(pts, compact ? 12 : Math.max(8, Math.min(20, 26 * ppu)));
        if (poly.length < 3) continue;
        const tint = hullColor(dom);
        hctx.beginPath();
        traceRounded(hctx, poly);
        hctx.fillStyle = hexA(tint, 0.075 * faded);
        hctx.fill();
        hctx.lineWidth = 1.2;
        hctx.strokeStyle = hexA(tint, 0.38 * faded);
        hctx.stroke();
        {
          // the domain's name, above its hull (EventCatalog names the hull)
          let top = poly[0];
          for (const p of poly) if (p.y < top.y) top = p;
          hctx.font = `700 11px ${MONO}`;
          hctx.textAlign = "center";
          hctx.textBaseline = "bottom";
          const name = (domainName.get(dom) ?? dom.replace(/-/g, " ")).toUpperCase();
          hctx.lineWidth = 3;
          hctx.strokeStyle = withAlpha(BG, 0.85);
          hctx.strokeText(name, top.x, top.y - 4);
          hctx.fillStyle = hexA(tint, 0.95 * faded);
          hctx.fillText(name, top.x, top.y - 4);
        }
      }
    };
    r.on("afterRender", drawHulls);
    // a new frame starts with no label drawn
    r.on("afterRender", labels.reset);

    // ---- pictograms (a 2D layer above the disks): only on disks big enough to read one, inside the viewport
    const icons = r.createCanvas("icons", { afterLayer: "nodes", style: { pointerEvents: "none" } as Partial<CSSStyleDeclaration> });
    const ictx = icons.getContext("2d")!;
    const drawIcons = () => {
      const { width, height } = r.getDimensions();
      const dpr = window.devicePixelRatio || 1;
      if (icons.width !== Math.round(width * dpr) || icons.height !== Math.round(height * dpr)) {
        icons.width = Math.round(width * dpr);
        icons.height = Math.round(height * dpr);
      }
      ictx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ictx.clearRect(0, 0, width, height);
      ictx.lineCap = "round";
      ictx.lineJoin = "round";
      G().forEachNode((id) => {
        const d = r.getNodeDisplayData(id);
        if (!d || d.hidden) return;
        const rad = r.scaleSize(d.size);
        const a = G().getNodeAttributes(id);
        if (rad < 7.5 && !(a.findings > 0 && rad >= 3.5)) return;
        const p = r.framedGraphToViewport(d);
        if (p.x < -rad || p.y < -rad || p.x > width + rad || p.y > height + rad) return;
        if (a.findings > 0 && !a.rest) {
          // findings: a small amber badge (amber is the findings signal only)
          ictx.setTransform(dpr, 0, 0, dpr, 0, 0);
          ictx.beginPath();
          ictx.arc(p.x + rad * 0.72, p.y - rad * 0.72, Math.max(2.5, rad * 0.26), 0, Math.PI * 2);
          ictx.fillStyle = C.amber;
          ictx.fill();
          ictx.lineWidth = 1.5;
          ictx.strokeStyle = C.ink2;
          ictx.stroke();
        }
        if (rad < 7.5) return;
        const s = ui.current;
        let col = a.pictoColor;
        if (s.hovered && s.hoverMix > 0 && id !== s.hovered && !s.nbrs.has(id)) col = mix(col, BG, 0.8 * s.hoverMix);
        const k = (rad * 1.15) / 24;
        ictx.setTransform(dpr * k, 0, 0, dpr * k, dpr * (p.x - 12 * k), dpr * (p.y - 12 * k));
        ictx.strokeStyle = col;
        ictx.lineWidth = 2.1;
        ictx.stroke(iconPath(a.rtype));
      });
    };
    r.on("afterRender", drawIcons);

    // ---- the flowing focused / hovered edges (one shared clock)
    let flowRaf = 0;
    let last = 0;
    const startFlow = () => {
      if (flowRaf || reducedMotion()) return;
      const tick = (now: number) => {
        const s = ui.current;
        if (!s.focus && !(s.hovered && s.hoverMix > 0)) {
          flowRaf = 0;
          return;
        }
        // big graphs animate at ~30 fps
        if (now - last > (G().size > 2500 ? 32 : 15)) {
          edgeClock.t = now / 1000;
          last = now;
          r.scheduleRender();
        }
        flowRaf = requestAnimationFrame(tick);
      };
      flowRaf = requestAnimationFrame(tick);
    };
    ui.current.startFlow = startFlow;

    // ---- hover: light the neighbourhood, fade the rest (tweened)
    let hoverRaf = 0;
    const tweenHover = (to: number) => {
      cancelAnimationFrame(hoverRaf);
      const from = ui.current.hoverMix;
      if (reducedMotion()) {
        ui.current.hoverMix = to;
        if (to === 0) ui.current.hovered = null;
        r.refresh({ skipIndexation: true });
        return;
      }
      const t0 = performance.now();
      const step = () => {
        const t = Math.min(1, (performance.now() - t0) / HOVER_MS);
        ui.current.hoverMix = from + (to - from) * t;
        if (t >= 1 && to === 0) ui.current.hovered = null;
        r.refresh({ skipIndexation: true });
        if (t < 1) hoverRaf = requestAnimationFrame(step);
      };
      hoverRaf = requestAnimationFrame(step);
    };
    r.on("enterNode", ({ node }) => {
      if (G().getNodeAttribute(node, "rest")) return;
      ui.current.hovered = node;
      ui.current.nbrs = new Set(G().neighbors(node));
      el.style.cursor = "pointer";
      tweenHover(1);
      startFlow();
    });
    r.on("leaveNode", () => {
      el.style.cursor = "";
      tweenHover(0);
    });
    r.on("clickNode", ({ node }) => {
      const n = G().getNodeAttribute(node, "node");
      if (n) cb.current.onTap?.(n);
    });
    r.on("doubleClickNode", (e) => {
      e.preventSigmaDefault();
      const n = G().getNodeAttribute(e.node, "node");
      if (n) cb.current.onOpen?.(n);
    });
    const stopAuto = () => (ui.current.autoFit = false);
    r.getMouseCaptor().on("mousedown", stopAuto);
    r.getMouseCaptor().on("wheel", stopAuto);
    r.getTouchCaptor().on("touchdown", stopAuto);

    const ro = new ResizeObserver(() => {
      r.resize();
      r.refresh({ skipIndexation: true });
      if (ui.current.autoFit) fitView(false, ui.current.fitBox);
    });
    ro.observe(el);
    void document.fonts?.ready.then(() => sigmaRef.current === r && r.refresh({ skipIndexation: true }));
    return () => {
      cancelAnimationFrame(hoverRaf);
      cancelAnimationFrame(flowRaf);
      cancelAnimationFrame(state.anim);
      ro.disconnect();
      r.kill();
      sigmaRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- one renderer per mount
  }, []);

  // ---- every view change: sync the graph, lay out, tween
  useEffect(() => {
    const r = sigmaRef.current;
    if (!r) return;
    const prev = graphRef.current;
    let stale = false;
    const s = ui.current;
    const liveCount = vm.nodes.filter((n) => !n.rest).length;
    const big = liveCount > 450 || vm.edges.length > 1200;
    const roomy = isRoomy(liveCount, vm.nodes.filter((n) => n.hub && !n.rest).length);
    const maxIn = Math.max(1, ...vm.nodes.map((n) => n.inbound));
    const fFocus = vm.focus && vm.nodes.some((n) => n.id === vm.focus && !n.rest) ? vm.focus : undefined;
    s.focus = fFocus;
    s.focusDomain = fFocus ? vm.nodes.find((n) => n.id === fFocus)?.domainId : undefined;
    s.hovered = null;
    s.hoverMix = 0;
    s.hulls = mode === "map" || !!fFocus;
    s.roomy = roomy;
    r.setSetting("renderEdgeLabels", mode === "topology" && vm.edges.length <= 400);
    r.setSetting("labelRenderedSizeThreshold", compact ? 5 : big ? 6 : 7.5);

    // current positions: the tween starts there
    const cur: Positions = {};
    prev.forEachNode((id, a) => (cur[id] = { x: a.x, y: a.y }));
    const keep = new Set(vm.nodes.map((n) => n.id));
    // a node new to the canvas starts at its previous map place, else next to its parent / domain, else at the focus
    const anchor = (n: ViewNode) =>
      cur[n.id] ?? mapCache.current[n.id] ?? (n.parent ? cur[n.parent] : undefined) ?? (n.domainId ? cur[`domain:${n.domainId}`] : undefined) ?? (fFocus ? cur[fFocus] : undefined);
    const layoutNodes: (LayoutNode & { depth?: number; rest?: boolean; label?: string })[] = vm.nodes.map((n) => ({
      id: n.id,
      type: n.type,
      domain: n.domainId,
      parent: n.parent && keep.has(n.parent) ? n.parent : undefined,
      // the drawn radius (Topology sizes by inbound edges), so the layout keeps disks apart
      size: (NODE_SIZE[n.type] ?? 6) * (n.hub ? 1.3 : 1) * (mode === "topology" ? 1 + 1.4 * Math.sqrt(n.inbound / maxIn) : 1),
      weight: n.inbound,
      rank: n.rank,
      depth: n.depth,
      rest: n.rest,
      label: n.label,
      labelLen: n.hub ? n.label.length : undefined,
    }));
    const fallback = seedPositions(layoutNodes, mapCache.current);

    // a fresh graph, built without listeners and handed to sigma in one go: dropping or adding
    // thousands of nodes one by one on a live graph costs a sigma index update each (seconds)
    const ng = new MultiDirectedGraph<NodeAttrs, EdgeAttrs>();
    for (const n of vm.nodes) {
      const a = nodeAttrs(n, { mode, focus: fFocus, maxIn, compact, big, labelAll: roomy });
      const p = cur[n.id] ?? anchor(n) ?? fallback[n.id];
      const j = cur[n.id] ? 0 : 1;
      ng.addNode(n.id, { ...a, x: p.x + j * (Math.random() - 0.5) * 16, y: p.y + j * (Math.random() - 0.5) * 16 });
    }
    const labels = mode === "topology";
    for (const e of vm.edges) if (ng.hasNode(e.from) && ng.hasNode(e.to)) ng.addDirectedEdgeWithKey(e.id, e.from, e.to, edgeAttrs(e, { big, mode, labels }));
    graphRef.current = ng;
    r.setGraph(ng);
    const g = ng;
    setDrawn(`${g.order}/${g.size}`);
    cb.current.onModel?.(vm);

    // the target positions
    const key = `${mode}|${layout}|${fFocus ?? ""}|${compact}|${vm.nodes.length}|${vm.edges.length}|${hashIds(vm.nodes)}`;
    const edgesL = vm.edges.map((e) => ({ source: e.from, target: e.to, weight: e.weight }));
    const cached = layoutCache.current.get(key);
    let target: Promise<{ pos: Positions; radii: number[] }>;
    if (cached) target = Promise.resolve(cached);
    else if (fFocus) target = Promise.resolve(radialLayout(layoutNodes, edgesL, fFocus, { ...(compact ? { firstSpacing: 70, spacing: 36, ringGap: 90 } : {}), restSeed: mapCache.current }));
    else if (mode === "topology" && layout === "concentric") target = Promise.resolve({ pos: rankRings(layoutNodes), radii: [] });
    else if (mode === "topology" && layout === "dagre") target = layoutAsync({ kind: "dagre", input: { nodes: layoutNodes, edges: edgesL } }).then((pos) => ({ pos, radii: [] }));
    else {
      const { width, height } = r.getDimensions();
      const aspect = Math.max(200, width - (cb.current.rightInset ?? 0)) / Math.max(200, height - (cb.current.topInset ?? 0));
      target = layoutAsync({ kind: "force", input: { nodes: layoutNodes, edges: edgesL, seed: mapCache.current, aspect } }).then((pos) => ({ pos, radii: [] }));
    }
    setBusy(true);

    void target.then((res) => {
      if (stale || sigmaRef.current !== r) return;
      const { pos } = res;
      layoutCache.current.set(key, res);
      if (layoutCache.current.size > 10) layoutCache.current.delete(layoutCache.current.keys().next().value!);
      if (!fFocus && !(mode === "topology" && layout !== "fcose")) Object.assign(mapCache.current, pos);
      s.radii = res.radii;
      // frame the focused neighbourhood (not the faded rest), or everything
      const ids = vm.nodes.filter((n) => !n.rest).map((n) => n.id);
      const box = bboxOf(pos, ids, fFocus ? 70 : 30 + cellSize(ids.length) * 0.3);
      s.fitBox = box;
      const st = box ? fitState(r as unknown as Sigma, box, compact ? 14 : 40, cb.current.topInset ?? 0, cb.current.rightInset ?? 0) : undefined;
      const from: Positions = {};
      g.forEachNode((id, a) => (from[id] = { x: a.x, y: a.y }));
      const finish = () => {
        setBusy(false);
        if (s.focus) s.startFlow();
      };
      cancelAnimationFrame(s.anim);
      s.autoFit = true;
      if (reducedMotion()) {
        g.updateEachNodeAttributes((id, a) => {
          const p = pos[id] ?? from[id];
          a.x = p.x;
          a.y = p.y;
          return a;
        });
        if (st) r.getCamera().setState(st);
        finish();
        return;
      }
      if (st) void r.getCamera().animate(st, { duration: TWEEN_MS, easing: "cubicInOut" });
      const t0 = performance.now();
      const step = () => {
        if (stale) return;
        const t = Math.min(1, (performance.now() - t0) / TWEEN_MS);
        const k = easeInOut(t);
        g.updateEachNodeAttributes((id, a) => {
          const p = pos[id];
          const f = from[id];
          if (p && f) {
            a.x = f.x + (p.x - f.x) * k;
            a.y = f.y + (p.y - f.y) * k;
          }
          return a;
        });
        if (t < 1) s.anim = requestAnimationFrame(step);
        else finish();
      };
      s.anim = requestAnimationFrame(step);
    });
    return () => {
      stale = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- topInset is read when framing
  }, [vm, mode, layout, compact]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    const r = sigmaRef.current;
    if (!r) return;
    const cam = r.getCamera();
    const k = e.key;
    const st = cam.getState();
    const step = 0.08 * st.ratio;
    const dur = reducedMotion() ? 0 : 180;
    if (k === "+" || k === "=") void cam.animatedZoom({ duration: dur });
    else if (k === "-") void cam.animatedUnzoom({ duration: dur });
    else if (k === "0") fitView(true);
    else if (k === "ArrowLeft") void cam.animate({ x: st.x - step }, { duration: dur });
    else if (k === "ArrowRight") void cam.animate({ x: st.x + step }, { duration: dur });
    else if (k === "ArrowUp") void cam.animate({ y: st.y + step }, { duration: dur });
    else if (k === "ArrowDown") void cam.animate({ y: st.y - step }, { duration: dur });
    else return;
    ui.current.autoFit = k === "0";
    e.preventDefault();
  };

  return (
    <>
      {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-element-interactions, jsx-a11y/no-noninteractive-tabindex -- role=application canvas with its own keyboard model */}
      <div ref={host} className="canvas gcv" tabIndex={0} role="application" aria-roledescription="graph" aria-label={ariaLabel} aria-busy={busy} data-drawn={drawn} onKeyDown={onKeyDown} />
      {busy && vm.nodes.length > 0 && (
        <div className="gbusy" role="status">
          <span className="gbusy__bar" aria-hidden="true" />
          <span>Laying out {vm.nodes.filter((n) => !n.rest).length.toLocaleString("en")} resources…</span>
        </div>
      )}
    </>
  );
});

function hashIds(nodes: { id: string }[]): number {
  let h = 0;
  for (const n of nodes) for (let i = 0; i < n.id.length; i++) h = (Math.imul(h, 31) + n.id.charCodeAt(i)) | 0;
  return h;
}
