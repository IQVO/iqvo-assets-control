// ADR 0009 (one service per bounded context): a service carries its INTERFACES (REST, events,
// MCP, A2A; their ids are the per-interface service ids of v1 before it) and its CONTAINERS (C4:
// what runs, deployments and data stores). The shapes are the generated ones (apis/openapi.yaml,
// src/api/types.ts); this module only names them for the screens and adds shared helpers.
import type { Container, ContainerKind, ContainerPort, Interface, InterfaceKind, MessagePointer, Provenance, Service } from "./types";

export type { Container, ContainerKind, ContainerList, ContainerPort, Interface, InterfaceKind, InterfaceList } from "./types";
/** An interface of a service (the API's `Interface`). */
export type ServiceInterface = Interface;
/** A service with its interfaces and containers (the API's `Service`). */
export type ServiceWithParts = Service;
/** A message pointer; `via` names the interface of the service it passes. */
export type ViaPointer = MessagePointer;

export const INTERFACE_KINDS: InterfaceKind[] = ["rest", "events", "mcp", "a2a", "web", "worker"];
export const CONTAINER_KINDS: ContainerKind[] = ["application", "worker", "frontend", "agent", "database", "cache"];

export const provs = (p?: Provenance[]): Provenance[] => p ?? [];
export const portOf = (p: ContainerPort): string => String(p.port);

/** The suffix a per-interface service id of v1 carries; `facility-layout-api` -> `facility-layout`. */
const LEGACY = /-(api|mcp|a2a|web|worker)$/;
export const legacyContextId = (id: string): string | undefined => (LEGACY.test(id) ? id.replace(LEGACY, "") : undefined);

/** The spec page of a system that renders an interface's specification (ADR 0008 pages). */
export function specPageOfInterface(kind: string): "openapi" | "asyncapi" | "mcp" | "agents" | undefined {
  return ({ rest: "openapi", events: "asyncapi", mcp: "mcp", a2a: "agents" } as const)[kind as "rest"];
}

/** An interface's kind from its id when only the id is at hand (the v1 service-id suffixes). */
export function guessInterfaceKind(id: string, serviceId?: string): InterfaceKind | undefined {
  if (/-api$/.test(id)) return "rest";
  if (/-mcp$/.test(id)) return "mcp";
  if (/-a2a$/.test(id)) return "a2a";
  if (/-web$/.test(id)) return "web";
  if (/-worker$/.test(id)) return "worker";
  if (id === serviceId) return "events";
  return undefined;
}

/** The containers of a service that serve an interface (`servedBy`, else the containers' `serves`). */
export const servedBy = (i: Interface, containers: Container[]): string[] => (i.servedBy.length ? i.servedBy : containers.filter((c) => c.serves.includes(i.id)).map((c) => c.id));
