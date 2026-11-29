// OpenAPI: Redoc by Redocly (ADR 0008), lazy-loaded with this page only. Themed with the
// landing-page tokens through Redoc's `theme` option. Its styles are styled-components <style>
// tags: they carry the page's CSP nonce (Redoc's `nonce` option for its own style tags, the
// sc-nonce meta for styled-components). Search is off: Redoc builds its index in a blob: worker,
// which the CSP does not allow (worker-src falls back to script-src 'self').
import { RedocStandalone } from "redoc";
import { cspNonce } from "../../../lib/cspNonce";
import { readTokens } from "../../../lib/tokens";

export function redocOptions() {
  const t = readTokens();
  return {
    nonce: cspNonce(),
    disableSearch: true,
    hideDownloadButton: true,
    hideLoading: true,
    expandResponses: "200,201",
    jsonSampleExpandLevel: 2,
    scrollYOffset: 56,
    theme: {
      breakpoints: { small: "50rem", medium: "75rem", large: "105rem" },
      colors: {
        primary: { main: t.deep },
        success: { main: t.deep },
        error: { main: "#9b3b52" },
        // Redoc's warning is amber: amber is reserved for findings in the registry
        warning: { main: t.navy },
        text: { primary: t.ink, secondary: t.muted },
        border: { dark: t.lineStrong, light: t.line },
        http: { get: t.deep, post: t.blue, put: t.navy, patch: t.navy, delete: "#9b3b52", options: t.muted, head: t.muted, link: t.blue, basic: t.muted },
        responses: {
          success: { color: t.deep, backgroundColor: "rgba(20, 108, 108, 0.08)", tabTextColor: t.mint },
          error: { color: "#9b3b52", backgroundColor: "rgba(155, 59, 82, 0.07)", tabTextColor: "#e7a3b3" },
          redirect: { color: t.navy, backgroundColor: "rgba(20, 68, 108, 0.07)", tabTextColor: t.blueHi },
          info: { color: t.blue, backgroundColor: "rgba(28, 100, 148, 0.07)", tabTextColor: t.blueHi },
        },
      },
      typography: {
        fontSize: "14px",
        lineHeight: "1.5em",
        fontFamily: t.fDisplay,
        smoothing: "antialiased",
        headings: { fontFamily: t.fDisplay, fontWeight: "700" },
        code: { fontFamily: t.fMono, fontSize: "13px", color: t.ink, backgroundColor: t.paper, wrap: true },
        links: { color: t.blue, visited: t.blue, hover: t.navy },
      },
      sidebar: { width: "250px", backgroundColor: t.paper, textColor: t.ink, activeTextColor: t.deep },
      rightPanel: { backgroundColor: t.ink, textColor: t.onDark, width: "40%" },
      codeBlock: { backgroundColor: t.ink2 },
      schema: { nestedBackground: t.paper, linesColor: t.lineStrong, typeNameColor: t.blue, typeTitleColor: t.muted, requireLabelColor: t.deep },
      fab: { backgroundColor: t.deep, color: t.white },
    },
  };
}

export default function RedocViewer({ spec }: { spec: unknown }) {
  return (
    <div className="viewer viewer--redoc">
      <RedocStandalone spec={spec as object} options={redocOptions()} />
    </div>
  );
}
