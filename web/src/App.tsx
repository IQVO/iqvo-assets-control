import { lazy, Suspense, useState, type ReactNode } from "react";
import { createBrowserRouter, RouterProvider, type RouteObject } from "react-router-dom";
import { Shell } from "./components/Shell";
import { Loading, PageHeader, SLink } from "./components/ui";
import ApplicationDetail from "./pages/ApplicationDetail";
import Applications from "./pages/Applications";
import DomainPage, { DomainsIndex } from "./pages/Domains";
import EventDetail from "./pages/EventDetail";
import Events from "./pages/Events";
import Findings from "./pages/Findings";
import ImpactPage from "./pages/Impact";
import Overview from "./pages/Overview";
import Snapshots from "./pages/Snapshots";
import { routerBasename } from "./config";

// The graph route carries Cytoscape + layouts: code-split so the rest of the
// app never downloads it.
const GraphPage = lazy(() => import("./pages/GraphPage"));

function NotFound() {
  return (
    <div className="notfound">
      <PageHeader eyebrow="404" title="Nothing here" sub="This page does not exist in the landscape." />
      <SLink className="btn btn--solid" to="/">
        Back to the overview
      </SLink>
    </div>
  );
}

const page = (el: ReactNode) => el;

export const routes: RouteObject[] = [
  {
    path: "/",
    element: <Shell />,
    children: [
      { index: true, element: page(<Overview />) },
      {
        path: "graph",
        element: (
          <Suspense fallback={<div className="content"><Loading label="Loading the graph" /></div>}>
            <GraphPage />
          </Suspense>
        ),
      },
      { path: "applications", element: <Applications /> },
      { path: "applications/:id", element: <ApplicationDetail /> },
      { path: "events", element: <Events /> },
      { path: "events/:type", element: <EventDetail /> },
      { path: "domains", element: <DomainsIndex /> },
      { path: "domains/:id", element: <DomainPage /> },
      { path: "impact", element: <ImpactPage /> },
      { path: "findings", element: <Findings /> },
      { path: "snapshots", element: <Snapshots /> },
      { path: "*", element: <NotFound /> },
    ],
  },
];

export default function App() {
  const [router] = useState(() => createBrowserRouter(routes, { basename: routerBasename() }));
  return <RouterProvider router={router} />;
}
