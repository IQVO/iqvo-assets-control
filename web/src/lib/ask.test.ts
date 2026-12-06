import { describe, expect, it } from "vitest";
import agents from "../mocks/agents.json";
import { briefQuestion, byDistance, fillPick, parseTarget, problemSentence, questionKey, questionsFor, searchQuestion, skillDataOf, withSnapshotArg } from "./ask";

const answers = (agents as unknown as { answers: Record<string, { data?: unknown }[]> }).answers;

describe("Ask panel model", () => {
  it("reads ?ask= targets, ids with colons included, and refuses what the agent cannot brief", () => {
    expect(parseTarget("system:product-master")).toEqual({ type: "system", id: "product-master" });
    expect(parseTarget("agent-surface:product-master:a2a-skill:product_profile")).toEqual({ type: "agent-surface", id: "product-master:a2a-skill:product_profile" });
    expect(parseTarget("actor:human:picker")).toBeUndefined();
    expect(parseTarget("system:")).toBeUndefined();
    expect(parseTarget("nonsense")).toBeUndefined();
    expect(parseTarget(null)).toBeUndefined();
  });

  it("keys a question by skill and arguments whatever their order", () => {
    expect(questionKey("trace_connection", { to: "system:b", from: "system:a" })).toBe(questionKey("trace_connection", { from: "system:a", to: "system:b" }));
    expect(questionKey("x", { a: undefined, b: 1 })).toBe('x {"b":1}');
  });

  it("offers per-type questions: impact, integration and tracing for a system, none of them for a flow", () => {
    const sys = questionsFor({ type: "system", id: "checkout" }, "Checkout");
    expect(sys.map((q) => q.skill)).toEqual(["assess_change_impact", "plan_integration", "plan_integration", "trace_connection", "search_catalog", "find_capability"]);
    expect(sys.filter((q) => q.pick).map((q) => q.pick?.argument)).toEqual(["consumer", "to"]);
    const flow = questionsFor({ type: "flow", id: "f" }, "F");
    expect(flow.map((q) => q.skill)).toEqual(["search_catalog", "find_capability"]);
    const event = questionsFor({ type: "event", id: "e" }, "E");
    expect(event[0]).toMatchObject({ label: "Who produces and consumes it?", skill: "explain_element", arguments: { target: "event:e" } });
  });

  it("adds the briefing's suggestions it does not already offer (traces looking up to 6 hops)", () => {
    const qs = questionsFor({ type: "system", id: "a" }, "A", {
      suggestions: [
        { skill: "assess_change_impact", label: "What breaks if A changes?", arguments: { target: "system:a", depth: 3 } },
        { skill: "trace_connection", label: "How is A connected to B?", arguments: { from: "system:a", to: "system:b" } },
        { skill: "search_catalog", label: "Find elements like A", arguments: { q: "A" } },
      ],
    });
    expect(qs.filter((q) => q.skill === "assess_change_impact")).toHaveLength(1);
    expect(qs.filter((q) => q.skill === "search_catalog")).toHaveLength(1);
    expect(qs.at(-1)).toMatchObject({ label: "How is A connected to B?", arguments: { from: "system:a", to: "system:b", maxHops: 6 } });
  });

  it("fills a picked element into its argument", () => {
    const [consumer, trace] = questionsFor({ type: "system", id: "inbound-receiving" }, "Inbound Receiving").filter((q) => q.pick);
    expect(fillPick(consumer, { type: "system", id: "yard-management" }, "Yard Management")).toMatchObject({ skill: "plan_integration", arguments: { provider: "inbound-receiving", consumer: "yard-management" }, label: "How would Yard Management integrate with it?" });
    expect(fillPick(trace, { type: "event", id: "e1" }, "E1")).toMatchObject({ skill: "trace_connection", arguments: { from: "system:inbound-receiving", to: "event:e1", maxHops: 6 } });
  });

  it("runs free text as a catalog search and names the snapshot only when one is selected", () => {
    expect(searchQuestion("  dock ")).toMatchObject({ skill: "search_catalog", arguments: { q: "dock", limit: 20 } });
    expect(withSnapshotArg({ q: "x" }, null)).toEqual({ q: "x" });
    expect(withSnapshotArg({ q: "x" }, "s1")).toEqual({ q: "x", snapshot: "s1" });
  });

  it("finds the typed payload of every recorded answer", () => {
    const kinds = new Set<string>();
    for (const parts of Object.values(answers)) {
      const d = skillDataOf(parts[0]?.data);
      expect(d).toBeDefined();
      kinds.add(d!.kind);
    }
    expect([...kinds].sort()).toEqual(["briefing", "capability", "impact", "integration", "paths", "search"]);
    expect(answers[questionKey(briefQuestion({ type: "system", id: "product-master" }).skill, briefQuestion({ type: "system", id: "product-master" }).arguments)]).toBeDefined();
    expect(skillDataOf({ skill: "x", problem: { title: "t" } })).toBeUndefined();
  });

  it("words problems in plain language", () => {
    expect(problemSentence({ title: "Snapshot not found", status: 404, type: "https://e/snapshot-not-found" })).toMatch(/Pick the latest snapshot/);
    expect(problemSentence({ title: "Resource not found", status: 404, detail: 'system "x" not found' })).toBe('The registry has no such element in this snapshot: system "x" not found.');
    expect(problemSentence({ title: "Invalid", status: 400, detail: "target must be <type>:<id>." })).toBe("The agent could not take that question: target must be <type>:<id>.");
  });

  it("groups an impact by distance", () => {
    expect(byDistance([{ distance: 2 }, { distance: 1 }, { distance: 2 }]).map(([d, rows]) => [d, rows.length])).toEqual([
      [1, 1],
      [2, 2],
    ]);
  });
});
