// The "one service per bounded context" contract (plan 2026-11-29 services-containers, ADR 0009):
// a service carries its INTERFACES (REST, events, MCP, A2A: the old per-interface service ids)
// and its CONTAINERS (C4: what runs, deployments and data stores). The backend adds these fields
// to apis/openapi.yaml; until src/api/types.ts is regenerated from it, the UI codes against this
// file, written so it reads both the old and the new answer (every new field optional, open
// enums, provenance as one value or a list).
import type { Evidence, MessagePointer, Provenance, Ref, Service, SnapshotRef, Specification } from "./types";

export type InterfaceKind = "rest" | "events" | "mcp" | "a2a";
export const INTERFACE_KINDS: InterfaceKind[] = ["rest", "events", "mcp", "a2a"];

export type ServiceInterface = {
  /** The old per-interface service id (`facility-layout-api`, `facility-layout-mcp`, ...). */
  id: string;
  kind: InterfaceKind | (string & {});
  name?: string;
  version?: string;
  /** How it is reached: kong (REST), kafka (events), agent-router (MCP, A2A), web-gateway, internal. */
  exposure?: string;
  specifications?: Specification[];
  catalogUrl?: string;
  /** The ids of the containers that serve it. */
  servedBy?: string[];
  provenance?: Provenance[] | Provenance;
};

export type ContainerKind = "application" | "worker" | "frontend" | "agent" | "database" | "cache";
export const CONTAINER_KINDS: ContainerKind[] = ["application", "worker", "frontend", "agent", "database", "cache"];
export type ContainerPort = number | { name?: string; port?: number; containerPort?: number; protocol?: string };

/** A C4 container: a deployable or runnable unit of a service, or a data store. */
export type Container = {
  self?: string;
  id: string;
  name: string;
  kind: ContainerKind | (string & {});
  /** deployment | statefulset | daemonset | cronjob | job | managed */
  runtime?: string;
  /** The image repository, without a tag. */
  image?: string;
  technology?: string;
  ports?: ContainerPort[];
  /** The ids of the interfaces it serves. */
  serves?: string[];
  provenance?: Provenance[] | Provenance;
  evidence?: Evidence[];
  service?: Ref;
  system?: Ref;
  domain?: Ref;
  summary?: string;
};

export type ContainerList = { snapshot: SnapshotRef; items: Container[]; nextCursor?: string };
export type InterfaceList = { snapshot: SnapshotRef; service?: Ref; items: ServiceInterface[]; nextCursor?: string };

/** A message pointer of a merged service names the interface that carries it. */
export type ViaPointer = MessagePointer & { via?: string };
export type ServiceWithParts = Omit<Service, "sends" | "receives"> & {
  sends: ViaPointer[];
  receives: ViaPointer[];
  interfaces?: ServiceInterface[];
  containers?: Container[];
};

export const provs = (p?: Provenance[] | Provenance): Provenance[] => (Array.isArray(p) ? p : p ? [p] : []);
export const portOf = (p: ContainerPort): string => (typeof p === "number" ? String(p) : String(p.port ?? p.containerPort ?? p.name ?? ""));

/** The suffix an old per-interface service id carries; `facility-layout-api` -> `facility-layout`. */
const LEGACY = /-(api|mcp|a2a|events)$/;
export const legacyContextId = (id: string): string | undefined => (LEGACY.test(id) ? id.replace(LEGACY, "") : undefined);

/** The spec page of a system that renders an interface's specification (ADR 0008 pages). */
export function specPageOfInterface(kind: string): "openapi" | "asyncapi" | "mcp" | "agents" | undefined {
  return ({ rest: "openapi", api: "openapi", events: "asyncapi", event: "asyncapi", mcp: "mcp", a2a: "agents" } as const)[kind as "rest"];
}

/** An interface's kind from its id when only the id is at hand (the old service-id suffixes). */
export function guessInterfaceKind(id: string, serviceId?: string): string {
  if (/-api$/.test(id)) return "rest";
  if (/-mcp$/.test(id)) return "mcp";
  if (/-a2a$/.test(id)) return "a2a";
  if (/-events$/.test(id) || id === serviceId) return "events";
  return "";
}

/** The technology an interface carries (what a relationship's line style follows). */
export const techOfInterface = (kind: string): string => (kind === "events" ? "event" : kind);
