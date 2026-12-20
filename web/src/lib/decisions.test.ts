import { describe, expect, it } from "vitest";
import type { Decision } from "../api/types";
import { adrNumber, byNumber, collectionLabel, incoming } from "./decisions";

const dec = (id: string, relations: Decision["relations"] = []): Decision =>
  ({ id, collection: "c", scope: "system", number: id.split(":")[1], title: id, status: "accepted", relations, path: "", repository: "", sha256: "", size: 0 }) as Decision;

describe("decision helpers", () => {
  it("reads the ADR number a reference names", () => {
    expect(adrNumber("ADR 0024 decision 3")).toBe("0024");
    expect(adrNumber("see adr-0007")).toBe("0007");
    expect(adrNumber("a migration")).toBeUndefined();
  });

  it("indexes a collection by number and mirrors stated relations onto their target", () => {
    const a = dec("c:0002");
    const b = dec("c:0003", [{ kind: "supersedes", number: "0002", decision: "c:0002" }]);
    expect(byNumber([a, b]).get("0003")).toBe(b);
    expect(incoming([a, b], "c:0002")).toEqual([{ kind: "superseded-by", decision: b }]);
    expect(incoming([a, b], "c:0003")).toEqual([]);
  });

  it("labels a system's record by its system and a fleet record by its folder", () => {
    expect(collectionLabel({ collection: "x", scope: "system", system: { type: "system", id: "x", name: "X System" } })).toBe("X System");
    expect(collectionLabel({ collection: "warehouse-docs.network", scope: "fleet" })).toBe("warehouse-docs.network");
  });
});
