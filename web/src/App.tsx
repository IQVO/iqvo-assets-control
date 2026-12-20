import { lazy, Suspense, useState, type ReactNode } from "react";
import { createBrowserRouter, RouterProvider, type RouteObject } from "react-router-dom";
import { RouteError } from "./components/RouteError";
import { Shell } from "./components/Shell";
import { Loading, PageHeader, SLink } from "./components/ui";
import { routerBasename } from "./config";
import ContainerPage, { ContainersIndex } from "./pages/Containers";
import { ChannelPage, ChannelsIndex, EntitiesIndex, EntityPage, OwnerPage, OwnersIndex } from "./pages/Catalog";
import { DecisionPage, DecisionsIndex, SystemDecisions } from "./pages/Decisions";
import DomainPage, { DomainsIndex } from "./pages/Domains";
import Findings from "./pages/Findings";
import { FlowPage, FlowsIndex } from "./pages/Flows";
import ImpactPage from "./pages/Impact";
import { JourneyPage, JourneysIndex } from "./pages/Journeys";
import MessagePage, { MessagesIndex } from "./pages/Messages";
import Overview from "./pages/Overview";
import ServicePage, { ServicesIndex } from "./pages/Services";
import Snapshots from "./pages/Snapshots";
import SystemPage, { SystemsIndex } from "./pages/Systems";

// The architecture graph carries Cytoscape + layouts: code-split so the rest
// of the app downloads it only when a graph is drawn.
const GraphPage = lazy(() => import("./pages/GraphPage"));
// The specification viewers (Redoc, AsyncAPI, A2A) are code-split the same way (ADR 0008).
const SystemSpecs = lazy(() => import("./pages/SystemSpecs"));
// Event storming (Analysis) builds its wall from every message of the snapshot: code-split as well.
const EventStormingIndex = lazy(() => import("./pages/EventStorming").then((m) => ({ default: m.EventStormingIndex })));
const EventStormingStory = lazy(() => import("./pages/EventStorming").then((m) => ({ default: m.EventStormingStory })));
// The Agent console (ADR 0014) carries the A2A SDK: its own lazy chunk.
const AgentsIndex = lazy(() => import("./pages/Agents").then((m) => ({ default: m.AgentsIndex })));
const AgentConsole = lazy(() => import("./pages/Agents").then((m) => ({ default: m.AgentConsole })));
const EventStormingSystem = lazy(() => import("./pages/EventStorming").then((m) => ({ default: m.EventStormingSystem })));

function NotFound() {
  return (
    <div className="notfound">
      <PageHeader eyebrow="404" title="Nothing here" sub="This page does not exist in the catalog." />
      <SLink className="btn btn--solid" to="/">
        Back to the overview
      </SLink>
    </div>
  );
}

const lazyPage = (el: ReactNode) => <Suspense fallback={<div className="content"><Loading label="Loading the graph" /></div>}>{el}</Suspense>;

export const routes: RouteObject[] = [
  {
    path: "/",
    element: <Shell />,
    errorElement: <RouteError standalone />,
    children: [
      {
        // Page errors render inside the shell, so the navigation stays usable (a stale lazy chunk after a
        // release reloads once; see lib/staleChunk.ts).
        errorElement: <RouteError />,
        children: [
          { index: true, element: <Overview /> },
          { path: "graph", element: lazyPage(<GraphPage />) },
          { path: "domains", element: <DomainsIndex /> },
          { path: "domains/:id", element: <DomainPage /> },
          { path: "systems", element: <SystemsIndex /> },
          { path: "systems/:id", element: <SystemPage /> },
          { path: "systems/:id/decisions", element: <SystemDecisions /> },
          { path: "systems/:id/:spec", element: <Suspense fallback={<Loading label="Loading the specifications" />}><SystemSpecs /></Suspense> },
          { path: "services", element: <ServicesIndex /> },
          { path: "services/:id", element: <ServicePage /> },
          { path: "containers", element: <ContainersIndex /> },
          { path: "containers/:id", element: <ContainerPage /> },
          { path: "events", element: <MessagesIndex key="event" kind="event" /> },
          { path: "events/:id", element: <MessagePage /> },
          { path: "commands", element: <MessagesIndex key="command" kind="command" /> },
          { path: "commands/:id", element: <MessagePage /> },
          { path: "queries", element: <MessagesIndex key="query" kind="query" /> },
          { path: "queries/:id", element: <MessagePage /> },
          { path: "channels", element: <ChannelsIndex /> },
          { path: "channels/:id", element: <ChannelPage /> },
          { path: "flows", element: <FlowsIndex /> },
          { path: "flows/:id", element: <FlowPage /> },
          { path: "entities", element: <EntitiesIndex /> },
          { path: "entities/:id", element: <EntityPage /> },
          { path: "owners", element: <OwnersIndex /> },
          { path: "owners/:id", element: <OwnerPage /> },
          { path: "decisions", element: <DecisionsIndex /> },
          { path: "decisions/:id", element: <DecisionPage /> },
          { path: "journeys", element: <JourneysIndex /> },
          { path: "journeys/:journeyId", element: <JourneyPage /> },
          { path: "impact", element: <ImpactPage /> },
          { path: "event-storming", element: <Suspense fallback={<Loading label="Loading the wall" kind="map" />}><EventStormingIndex /></Suspense> },
          { path: "event-storming/stories/:id", element: <Suspense fallback={<Loading label="Loading the story" kind="page" />}><EventStormingStory /></Suspense> },
          { path: "event-storming/systems/:id", element: <Suspense fallback={<Loading label="Loading the board" kind="page" />}><EventStormingSystem /></Suspense> },
          { path: "agents", element: <Suspense fallback={<Loading label="Loading the agents" kind="cards" />}><AgentsIndex /></Suspense> },
          { path: "agents/:id", element: <Suspense fallback={<Loading label="Loading the agent" kind="page" />}><AgentConsole /></Suspense> },
          { path: "findings", element: <Findings /> },
          { path: "snapshots", element: <Snapshots /> },
          { path: "*", element: <NotFound /> },
        ],
      },
    ],
  },
];

export default function App() {
  const [router] = useState(() => createBrowserRouter(routes, { basename: routerBasename() }));
  return <RouterProvider router={router} />;
}
