// Agents: the A2A agent card in the read-only AgentCardView of @open-resource-discovery/a2a-editor
// (ADR 0008), lazy-loaded with this page only. Design time: readOnly and no connection card, so the
// viewer never calls the agent; never the playground, the Monaco editor or the chat. zod (its
// validation) runs jitless (zodJitless.ts): its eval probe would be a CSP violation.
import "./zodJitless";
import { useEffect } from "react";
import { AgentCardView, useTheme } from "@open-resource-discovery/a2a-editor/card-view";
import "@open-resource-discovery/a2a-editor/styles";

export default function A2AViewer({ card }: { card: unknown }) {
  const { theme, setTheme } = useTheme();
  // the registry is light only (color-scheme: light); the viewer would follow the OS otherwise
  useEffect(() => {
    if (theme !== "light") setTheme("light");
  }, [theme, setTheme]);
  return (
    <div className="viewer viewer--a2a">
      <AgentCardView initialAgentCard={JSON.stringify(card, null, 2)} readOnly showConnection={false} showValidation defaultTab="overview" />
    </div>
  );
}
