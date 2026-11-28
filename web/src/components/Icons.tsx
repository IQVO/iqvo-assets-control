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
export const IconApps = () => (
  <Svg>
    <path d="M12 2.8 20 7.4v9.2l-8 4.6-8-4.6V7.4z" />
    <path d="M12 12v9M12 12l8-4.6M12 12 4 7.4" />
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
export const IconFocus = () => (
  <Svg>
    <circle cx="12" cy="12" r="3" />
    <path d="M3 8V4h4M17 4h4v4M21 16v4h-4M7 20H3v-4" />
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
export const IconPanel = ({ label, flip }: { label: string; flip?: boolean }) => (
  <Svg label={label}>
    <rect x="3" y="4" width="18" height="16" rx="2" />
    <path d="M15 4v16" />
    <path d={flip ? "m8 9 3 3-3 3" : "m11 9-3 3 3 3"} />
  </Svg>
);
export const IconCopy = () => (
  <Svg>
    <rect x="8" y="8" width="12" height="12" rx="2" />
    <path d="M16 8V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h3" />
  </Svg>
);
export const IconRefresh = () => (
  <Svg>
    <path d="M20 11a8 8 0 0 0-14.7-4.3L4 8.5M4 4v4.5h4.5M4 13a8 8 0 0 0 14.7 4.3l1.3-1.8M20 20v-4.5h-4.5" />
  </Svg>
);
