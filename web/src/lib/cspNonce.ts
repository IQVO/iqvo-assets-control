// The per-response CSP nonce of the page (ADR 0008). nginx answers index.html with a fresh random
// value ($request_id) in both the Content-Security-Policy header (style-src 'self' 'nonce-...')
// and this meta tag; styled-components (Redoc's styles) reads the same tag. The dev server and
// unit tests leave the placeholder, which means "no nonce".
const PLACEHOLDER = "__CSP_NONCE__";

export function cspNonce(doc: Document = document): string | undefined {
  const v = doc.querySelector('meta[name="sc-nonce"]')?.getAttribute("content") ?? "";
  return v && v !== PLACEHOLDER ? v : undefined;
}
