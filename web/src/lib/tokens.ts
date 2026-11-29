// The landing-page design tokens (app.css :root) as concrete values, for third-party viewers whose
// theme takes colours, not CSS variables (Redoc computes shades from them with polished).
export type Tokens = Record<
  "ink" | "ink2" | "navy" | "blue" | "blueHi" | "mint" | "deep" | "paper" | "white" | "line" | "lineStrong" | "muted" | "onDark" | "mutedDark" | "fDisplay" | "fMono",
  string
>;

const NAMES: Record<keyof Tokens, string> = {
  ink: "--ink",
  ink2: "--ink-2",
  navy: "--navy",
  blue: "--blue",
  blueHi: "--blue-hi",
  mint: "--mint",
  deep: "--deep",
  paper: "--paper",
  white: "--white",
  line: "--line",
  lineStrong: "--line-strong",
  muted: "--muted",
  onDark: "--on-dark",
  mutedDark: "--muted-dark",
  fDisplay: "--f-display",
  fMono: "--f-mono",
};

/** app.css's values, for a document without the stylesheet (unit tests). */
export const TOKEN_FALLBACK: Tokens = {
  ink: "#0b1d2d",
  ink2: "#102a40",
  navy: "#14446c",
  blue: "#1c6494",
  blueHi: "#4a9bd8",
  mint: "#44ccac",
  deep: "#146c6c",
  paper: "#f3f7f8",
  white: "#ffffff",
  line: "#d3dee4",
  lineStrong: "#b4c6d0",
  muted: "#4a6172",
  onDark: "#e8f0f5",
  mutedDark: "#a3b8c7",
  fDisplay: 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif',
  fMono: 'ui-monospace, "SF Mono", Menlo, Consolas, monospace',
};

export function readTokens(el: Element = document.documentElement): Tokens {
  const cs = getComputedStyle(el);
  const out = { ...TOKEN_FALLBACK };
  for (const k of Object.keys(NAMES) as (keyof Tokens)[]) {
    const v = cs.getPropertyValue(NAMES[k]).trim();
    if (v) out[k] = v;
  }
  return out;
}
