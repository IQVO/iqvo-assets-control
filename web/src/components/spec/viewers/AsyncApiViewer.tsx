// AsyncAPI: the official @asyncapi/react-component (ADR 0008), its parser-less build, lazy-loaded
// with this page only and fed a document built by asyncapiDocument.ts (no Ajv, no eval: the CSP
// has no 'unsafe-eval'). The component's own stylesheet is bundled (no CDN) and restyled to the
// tokens in spec.css (.viewer--asyncapi).
import { useMemo } from "react";
import AsyncApiComponent from "@asyncapi/react-component/lib/esm/without-parser";
import "@asyncapi/react-component/styles/default.min.css";
import { toViewerDocument } from "./asyncapiDocument";

const CONFIG = {
  show: { sidebar: true, info: true, servers: true, operations: true, messages: true, messageExamples: true, schemas: true, errors: true },
  expand: { messageExamples: false },
  sidebar: { showServers: "byDefault" as const, showOperations: "byDefault" as const },
};

export default function AsyncApiViewer({ spec }: { spec: unknown }) {
  const built = useMemo(() => {
    try {
      return { doc: toViewerDocument(spec), error: "" };
    } catch (e) {
      return { doc: undefined, error: e instanceof Error ? e.message : String(e) };
    }
  }, [spec]);
  return (
    <div className="viewer viewer--asyncapi">
      {built.doc ? (
        <AsyncApiComponent schema={built.doc} config={CONFIG} />
      ) : (
        <p className="muted pad" role="alert">
          The document cannot be shown: {built.error}
        </p>
      )}
    </div>
  );
}
