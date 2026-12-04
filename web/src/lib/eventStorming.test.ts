import { describe, expect, it } from "vitest";
import fixtures from "../mocks/fixtures.json";
import type { Domain, Message, Service, System } from "../api/types";
import { bigPicture, board, buildModel, causalRanks, humanize, layoutWall, storyWall, wrap } from "./eventStorming";

const model = buildModel({
  messages: fixtures.messages as unknown as Message[],
  systems: fixtures.systems as unknown as System[],
  domains: fixtures.domains as unknown as Domain[],
  services: fixtures.services as unknown as Service[],
});

describe("humanize and wrap", () => {
  it("reads names as plain words, keeping acronyms", () => {
    expect(humanize("CustomerOrderPlaced")).toBe("Customer order placed");
    expect(humanize("placeOrder")).toBe("Place order");
    expect(humanize("ASNReceived")).toBe("ASN received");
  });
  it("wraps on words and cuts with an ellipsis", () => {
    expect(wrap("one two three four", 9, 2)).toEqual(["one two", "three…"]);
  });
});

describe("causal ranks", () => {
  it("ranks by longest path and breaks cycles", () => {
    const g: Record<string, string[]> = { a: ["b", "c"], b: ["c"], c: ["a"] };
    const { rank, back } = causalRanks(Object.keys(g), (n) => g[n]);
    expect(rank.get("a")).toBe(0);
    expect(rank.get("b")).toBe(1);
    expect(rank.get("c")).toBe(2);
    expect(back.has("c>a")).toBe(true);
  });
});

describe("the model over the fixtures", () => {
  it("finds cross-context reactions, stories and hot spots", () => {
    expect(model.reactions.length).toBeGreaterThan(200);
    expect(model.reactions.every((r) => model.messages.get(r.from)!.system.id !== model.messages.get(r.to)!.system.id)).toBe(true);
    expect(model.stories.length).toBeGreaterThan(50);
    expect(model.hotspots.length).toBeGreaterThan(0);
  });
  it("tells a story breadth first, every beat after its cause", () => {
    for (const s of model.stories) {
      const at = new Map(s.beats.map((b, i) => [b.id, i]));
      expect(new Set(s.beats.map((b) => b.id)).size).toBe(s.beats.length);
      for (const b of s.beats) if (b.parent) expect(at.get(b.parent)!).toBeLessThan(at.get(b.id)!);
    }
  });
  it("puts every sticky of a reaction after its cause on the wall, unless it closes a loop", () => {
    const w = bigPicture(model, "events");
    const col = new Map(w.nodes.map((n) => [n.id, n.col]));
    for (const e of w.edges) if (!e.back) expect(col.get(e.to)!).toBeGreaterThan(col.get(e.from)!);
    const lay = layoutWall(w);
    expect(lay.nodes.size).toBe(w.nodes.length);
  });
  it("narrows the wall to a domain and its neighbours", () => {
    const all = bigPicture(model, "events");
    const one = bigPicture(model, "events", "storefront");
    expect(one.nodes.length).toBeGreaterThan(0);
    expect(one.nodes.length).toBeLessThan(all.nodes.length);
    expect(bigPicture(model, "contexts").nodes.every((n) => n.kind === "system")).toBe(true);
  });
  it("draws a story and a context board", () => {
    const s = model.stories[0];
    expect(storyWall(model, s).nodes).toHaveLength(s.beats.length);
    const b = board(model, s.system)!;
    expect(b.rows.flatMap((r) => r.events).some((e) => e.id === s.id)).toBe(true);
    expect(board(model, "nope")).toBeUndefined();
  });
});

describe("no-outcome hot spots", () => {
  it("skips a command that declares why it raises no event", () => {
    const cmd = (fixtures.messages as unknown as Message[]).find((m) => m.kind === "command" && !m.triggers.length && model.hotspots.some((h) => h.message === m.id))!;
    const messages = (fixtures.messages as unknown as Message[]).map((m) => (m.id === cmd.id ? { ...m, noEventReason: "local state only" } : m));
    const m2 = buildModel({ messages, systems: fixtures.systems as unknown as System[], domains: fixtures.domains as unknown as Domain[], services: fixtures.services as unknown as Service[] });
    expect(model.hotspots.some((h) => h.message === cmd.id && h.kind === "no-outcome")).toBe(true);
    expect(m2.hotspots.some((h) => h.message === cmd.id)).toBe(false);
  });
});
