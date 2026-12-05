import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import { loadConfig } from "./config";
import { installStaleChunkRecovery } from "./lib/staleChunk";
import "./styles/app.css";

async function boot() {
  installStaleChunkRecovery();
  const root = createRoot(document.getElementById("root")!);
  try {
    const cfg = await loadConfig();
    // Dev-only mock mode (npm run dev:mock). MODE is replaced at build time, so
    // a production build drops this branch and never ships the mocks.
    if (import.meta.env.MODE === "mock") {
      const { startMockWorker } = await import("./mocks/browser");
      await startMockWorker(cfg.apiBaseUrl, cfg.a2aBaseUrl);
    }
    root.render(
      <StrictMode>
        <App />
      </StrictMode>,
    );
  } catch (e) {
    root.render(
      <main className="content">
        <section className="state state--error" role="alert">
          <span className="state__code">startup</span>
          <h2>The app could not start</h2>
          <p>{(e as Error).message}</p>
        </section>
      </main>,
    );
  }
}

void boot();
