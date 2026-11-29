// Brand tokens (IQVO landing page, src/assets/css/main.css) for the places CSS
// cannot reach: Cytoscape styles are JS objects drawn on a canvas.
export const C = {
  ink: "#0b1d2d",
  ink2: "#102a40",
  ink3: "#163650",
  navy: "#14446c",
  blue: "#1c6494",
  blueHi: "#4a9bd8",
  mint: "#44ccac",
  teal: "#3cb4ac",
  deep: "#146c6c",
  amber: "#f2b84b",
  amberDeep: "#8a5a00",
  paper: "#f3f7f8",
  white: "#ffffff",
  line: "#d3dee4",
  muted: "#4a6172",
  onDark: "#e8f0f5",
  mutedDark: "#a3b8c7",
} as const;

export const TECH_COLOR = { rest: C.blueHi, event: C.mint, mcp: C.amber, a2a: C.teal } as const;

// Domain tints: calm, in-palette hues; boxes use them at low alpha so edges
// (blue-hi / mint / amber / teal) stay the loudest thing on the canvas.
const TINTS: Record<string, string> = {
  wms: "#4a9bd8",
  wes: "#3cb4ac",
  "retail-network": "#8fb3d9",
  storefront: "#7fd8c0",
  "operator-experience": "#c7d6e0",
  platform: "#7f9cb5",
};
const FALLBACK = ["#6fa9d6", "#5cc2b4", "#9fb7cc", "#88cbb9"];

export function domainTint(id?: string): string {
  if (!id) return C.mutedDark;
  if (TINTS[id]) return TINTS[id];
  let h = 0;
  for (const ch of id) h = (h * 31 + ch.charCodeAt(0)) >>> 0;
  return FALLBACK[h % FALLBACK.length];
}

/** CSS class carrying a domain's tint as --tint (no inline styles under CSP). */
export function tintClass(id?: string): string {
  const known = id && TINTS[id] ? id : "other";
  return `tint tint--${known}`;
}

export function hexA(hex: string, alpha: number): string {
  const n = Number.parseInt(hex.slice(1), 16);
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`;
}
