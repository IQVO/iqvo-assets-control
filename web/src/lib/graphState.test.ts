import { describe, expect, it } from "vitest";
import { apiParams, readView, writeView } from "./graphState";

describe("graph URL state", () => {
  it("has sensible defaults", () => {
    const v = readView(new URLSearchParams(""));
    expect(v).toMatchObject({ granularity: "application", tech: ["rest", "event", "mcp", "a2a"], streams: ["events"], layout: "fcose", boxes: true, panel: true, depth: 1 });
    expect(writeView(v, new URLSearchParams("")).toString()).toBe("");
  });
  it("round-trips a full view and keeps ?snapshot", () => {
    const sp = new URLSearchParams("snapshot=snap-0005&g=event&tech=event,mcp&prov=pinned&streams=events,analytics&domains=wms,wes&focus=inventory-storage&depth=3&find=inbound%20%3E%203&hide=kind%20%3D%20platform&layout=dagre&boxes=0&labels=1&rank=1&panel=0&sel=inventory-storage");
    const v = readView(sp);
    const out = writeView(v, sp);
    expect(readView(out)).toEqual(v);
    expect(out.get("snapshot")).toBe("snap-0005");
  });
  it("maps the view onto the /v1/graph query", () => {
    const v = readView(new URLSearchParams("tech=rest&domains=wms&focus=x&depth=2"));
    expect(apiParams(v)).toMatchObject({ granularity: "application", technology: "rest", domain: "wms", focus: "x", depth: 2, streams: "events" });
    expect(apiParams(readView(new URLSearchParams("tech="))).technology).toBe("none");
  });
});
