// Domain hulls (EventCatalog's soft, translucent domain shapes): the convex
// hull of a domain's member disks, each disk inflated by a padding, so one
// member draws a circle, two a capsule and more a rounded polygon.

export type Pt = { x: number; y: number };

const cross = (o: Pt, a: Pt, b: Pt) => (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x);

/** Andrew's monotone chain: the convex hull, counter-clockwise, without collinear points. */
export function convexHull(points: Pt[]): Pt[] {
  const p = [...points].sort((a, b) => a.x - b.x || a.y - b.y);
  if (p.length <= 2) return p;
  const lower: Pt[] = [];
  for (const q of p) {
    while (lower.length >= 2 && cross(lower[lower.length - 2], lower[lower.length - 1], q) <= 0) lower.pop();
    lower.push(q);
  }
  const upper: Pt[] = [];
  for (let i = p.length - 1; i >= 0; i--) {
    const q = p[i];
    while (upper.length >= 2 && cross(upper[upper.length - 2], upper[upper.length - 1], q) <= 0) upper.pop();
    upper.push(q);
  }
  lower.pop();
  upper.pop();
  return lower.concat(upper);
}

/**
 * The padded hull of circles (centre + radius): the hull of the centres,
 * inflated by the largest radius + pad (each hull vertex sampled on `steps`
 * points), so the cost is O(n log n) whatever the member count. CCW polygon.
 */
export function paddedHull(circles: (Pt & { r?: number })[], pad: number, steps = 14): Pt[] {
  if (!circles.length) return [];
  // the Minkowski sum of the centres' hull and a disk: only the hull vertices need sampling
  const r = Math.max(...circles.map((c) => c.r ?? 0)) + pad;
  const core = convexHull(circles.map((c) => ({ x: c.x, y: c.y })));
  const pts: Pt[] = [];
  for (const c of core) {
    for (let i = 0; i < steps; i++) {
      const a = (i / steps) * Math.PI * 2;
      pts.push({ x: c.x + r * Math.cos(a), y: c.y + r * Math.sin(a) });
    }
  }
  return convexHull(pts);
}

/** Polygon area (positive for CCW) and centroid. */
export function polygonCentroid(poly: Pt[]): Pt & { area: number } {
  let a = 0;
  let cx = 0;
  let cy = 0;
  for (let i = 0; i < poly.length; i++) {
    const p = poly[i];
    const q = poly[(i + 1) % poly.length];
    const f = p.x * q.y - q.x * p.y;
    a += f;
    cx += (p.x + q.x) * f;
    cy += (p.y + q.y) * f;
  }
  a /= 2;
  if (Math.abs(a) < 1e-9) {
    const n = Math.max(1, poly.length);
    return { x: poly.reduce((s, p) => s + p.x, 0) / n, y: poly.reduce((s, p) => s + p.y, 0) / n, area: 0 };
  }
  return { x: cx / (6 * a), y: cy / (6 * a), area: a };
}

/** Whether a point is inside a convex CCW polygon. */
export function insideConvex(poly: Pt[], p: Pt): boolean {
  if (poly.length < 3) return false;
  for (let i = 0; i < poly.length; i++) if (cross(poly[i], poly[(i + 1) % poly.length], p) < 0) return false;
  return true;
}

/**
 * Traces a closed, rounded path through the polygon (quadratic curves through
 * the edge midpoints), into any 2D path sink (CanvasRenderingContext2D, Path2D).
 */
export function traceRounded(ctx: Pick<CanvasRenderingContext2D, "moveTo" | "quadraticCurveTo" | "closePath">, poly: Pt[]) {
  const n = poly.length;
  if (n < 3) return;
  const mid = (a: Pt, b: Pt) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
  const m0 = mid(poly[n - 1], poly[0]);
  ctx.moveTo(m0.x, m0.y);
  for (let i = 0; i < n; i++) {
    const p = poly[i];
    const m = mid(p, poly[(i + 1) % n]);
    ctx.quadraticCurveTo(p.x, p.y, m.x, m.y);
  }
  ctx.closePath();
}
