// Inline stroke icons (currentColor). No icon font, no third-party requests.
import type { ReactNode } from "react";

const Svg = ({ children, label }: { children: ReactNode; label?: string }) => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden={label ? undefined : true} role={label ? "img" : undefined} aria-label={label}>
    {children}
  </svg>
);

export const IconOverview = () => (
  <Svg>
    <rect x="3" y="3" width="7" height="9" rx="1.5" />
    <rect x="14" y="3" width="7" height="5" rx="1.5" />
    <rect x="14" y="12" width="7" height="9" rx="1.5" />
    <rect x="3" y="16" width="7" height="5" rx="1.5" />
  </Svg>
);
export const IconGraph = () => (
  <Svg>
    <circle cx="6" cy="6" r="2.5" />
    <circle cx="18" cy="7" r="2.5" />
    <circle cx="12" cy="18" r="2.5" />
    <path d="M8.3 7.1 15.6 7M7.3 8.2l3.6 7.6M16.9 9.2l-3.6 6.7" />
  </Svg>
);
export const IconEvents = () => (
  <Svg>
    <path d="M13 2 4.5 13.5H12L11 22l8.5-11.5H12z" />
  </Svg>
);
export const IconDomains = () => (
  <Svg>
    <rect x="2.5" y="4" width="19" height="16" rx="2" strokeDasharray="3 2.5" />
    <circle cx="8.5" cy="10" r="2" />
    <circle cx="15.5" cy="14" r="2" />
  </Svg>
);
export const IconEventStorming = () => (
  <Svg>
    <path d="M4 4h12l4 4v12H4z" />
    <path d="M16 4v4h4" />
    <path d="M12.5 8.5 9 13.5h3.5l-1 4 3.5-5H11.5z" />
  </Svg>
);
export const IconImpact = () => (
  <Svg>
    <circle cx="12" cy="12" r="2.2" />
    <circle cx="12" cy="12" r="6" />
    <circle cx="12" cy="12" r="9.5" strokeDasharray="2.5 2.5" />
  </Svg>
);
export const IconFindings = () => (
  <Svg>
    <path d="M12 3.2 21.5 20H2.5z" />
    <path d="M12 10v4.2M12 17.2v.1" />
  </Svg>
);
export const IconSnapshots = () => (
  <Svg>
    <path d="M3.5 12a8.5 8.5 0 1 0 2.6-6.1" />
    <path d="M3 4v4.5h4.5M12 7.5V12l3 2" />
  </Svg>
);
export const IconSearch = () => (
  <Svg>
    <circle cx="11" cy="11" r="6.5" />
    <path d="m20 20-4.2-4.2" />
  </Svg>
);
export const IconMenu = () => (
  <Svg label="Menu">
    <path d="M4 7h16M4 12h16M4 17h16" />
  </Svg>
);
export const IconClose = ({ label = "Close" }: { label?: string }) => (
  <Svg label={label}>
    <path d="M6 6l12 12M18 6 6 18" />
  </Svg>
);
export const IconExternal = () => (
  <Svg>
    <path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5" />
  </Svg>
);
export const IconPlus = ({ label }: { label?: string }) => (
  <Svg label={label}>
    <path d="M12 5v14M5 12h14" />
  </Svg>
);
export const IconMinus = ({ label }: { label?: string }) => (
  <Svg label={label}>
    <path d="M5 12h14" />
  </Svg>
);
export const IconFit = ({ label }: { label?: string }) => (
  <Svg label={label}>
    <path d="M4 9V4h5M15 4h5v5M20 15v5h-5M9 20H4v-5" />
  </Svg>
);
export const IconSystems = () => (
  <Svg>
    <rect x="3" y="3" width="18" height="18" rx="3" />
    <rect x="7" y="7" width="4" height="4" rx="1" />
    <rect x="13" y="13" width="4" height="4" rx="1" />
  </Svg>
);
export const IconServices = () => (
  <Svg>
    <rect x="3.5" y="4" width="17" height="6" rx="1.5" />
    <rect x="3.5" y="14" width="17" height="6" rx="1.5" />
    <path d="M7 7h.01M7 17h.01" />
  </Svg>
);
export const IconContainers = () => (
  <Svg>
    <path d="M12 3 20 7.5v9L12 21l-8-4.5v-9L12 3Z" />
    <path d="M4 7.5l8 4.5 8-4.5M12 12v9" />
  </Svg>
);
export const IconCommands = () => (
  <Svg>
    <path d="m5 7 5 5-5 5M12 17h7" />
  </Svg>
);
export const IconQueries = () => (
  <Svg>
    <circle cx="11" cy="11" r="6.5" />
    <path d="M9.2 9.2a2 2 0 1 1 2.6 2.6c-.6.3-.8.7-.8 1.2M11 15.2v.1" />
  </Svg>
);
export const IconChannels = () => (
  <Svg>
    <path d="M4 8h13l-3-3M20 16H7l3 3" />
  </Svg>
);
export const IconFlows = () => (
  <Svg>
    <circle cx="5.5" cy="6" r="2.5" />
    <circle cx="18.5" cy="12" r="2.5" />
    <circle cx="5.5" cy="18" r="2.5" />
    <path d="M8 6h4a4 4 0 0 1 4 4v0M8 18h4a4 4 0 0 0 4-4v0" />
  </Svg>
);
export const IconEntities = () => (
  <Svg>
    <path d="M12 3 20 7.5v9L12 21l-8-4.5v-9z" />
    <path d="M4 7.5 12 12l8-4.5M12 12v9" />
  </Svg>
);
export const IconOwners = () => (
  <Svg>
    <circle cx="9" cy="8" r="3.2" />
    <path d="M3.5 19.5a5.5 5.5 0 0 1 11 0M16 5.2a3 3 0 0 1 0 5.6M17.5 14.2a5 5 0 0 1 3 4.8" />
  </Svg>
);
export const IconDecisions = () => (
  <Svg>
    <path d="M6 3.5h9l3 3V20.5H6z" />
    <path d="M14.5 3.5V7H18M9 11.5h6M9 15h6M9 18h3.5" />
  </Svg>
);
export const IconAgents = () => (
  <Svg>
    <rect x="4" y="7" width="16" height="12" rx="3" />
    <path d="M12 7V4M9 12.5h.01M15 12.5h.01M9.5 16h5" />
    <circle cx="12" cy="3.2" r="0.9" />
  </Svg>
);
export const IconJourneys = () => (
  <Svg>
    <circle cx="5" cy="17" r="2.2" />
    <circle cx="19" cy="7" r="2.2" />
    <path d="M7.2 17H14a3.5 3.5 0 0 0 0-7h-4a3.5 3.5 0 0 1 0-7h6.8" />
  </Svg>
);
export const IconPerson = () => (
  <Svg>
    <circle cx="12" cy="8" r="3.6" />
    <path d="M4.5 20.5a7.5 7.5 0 0 1 15 0" />
  </Svg>
);
export const IconAgent = () => (
  <Svg>
    <rect x="4.5" y="7.5" width="15" height="11" rx="3" />
    <path d="M12 4v3.5M9.2 12.5h.01M14.8 12.5h.01M9.5 15.6h5M2.5 12v3M21.5 12v3" />
  </Svg>
);
export const IconChevron = ({ label }: { label?: string }) => (
  <Svg label={label}>
    <path d="m15 6-6 6 6 6" />
  </Svg>
);
export const IconKeyboard = () => (
  <Svg>
    <rect x="2.5" y="6" width="19" height="12" rx="2" />
    <path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10" />
  </Svg>
);
/** The Ask (AI) entry point: a four-point sparkle with a small companion (ADR 0015). */
export const IconSparkle = () => (
  <Svg>
    <path d="M10 3.5c.5 3.6 2.4 5.5 6 6-3.6.5-5.5 2.4-6 6-.5-3.6-2.4-5.5-6-6 3.6-.5 5.5-2.4 6-6z" />
    <path d="M18 14.5c.25 1.7 1.05 2.5 2.75 2.75-1.7.25-2.5 1.05-2.75 2.75-.25-1.7-1.05-2.5-2.75-2.75 1.7-.25 2.5-1.05 2.75-2.75z" />
  </Svg>
);
