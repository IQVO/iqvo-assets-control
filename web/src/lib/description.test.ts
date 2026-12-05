import { describe, expect, it } from "vitest";
import { codeRuns, sentences, splitDescription } from "./description";

const SUPERSEDED = `Raised when a plan is published while another PUBLISHED plan exists for
the same \`(site_id, location, path_id, window_start, window_end)\` (ADR
0024 decision 3). \`subject\`, the Kafka key and \`data.plan_id\` are the
OLDER plan, the one superseded; \`superseded_by\` is the newer plan.
Queued in the same transaction as, and BEFORE, the newer plan's
\`CapacityPlanPublished\` (then \`CapacityShortageDetected\` and
\`BottleneckDetected\` when it is short). SUPERSEDED is terminal: a plan
is superseded at most once and never published again. It carries the
older plan's identity and no quantities. Plans migration 0017 marked
SUPERSEDED when it backfilled a database holding several PUBLISHED
plans of one key raised NO event.
\`type\` = \`com.warehouse.wes.warehouse-planning.capacityplan.CapacityPlanSuperseded\`.`;

describe("splitDescription", () => {
  it("keeps the trigger and meaning as business, moves transport and storage detail aside", () => {
    const d = splitDescription(SUPERSEDED);
    expect(d.business[0]).toMatch(/^Raised when a plan is published/);
    expect(d.business[0]).not.toMatch(/ADR/);
    expect(d.business.join(" ")).toContain("SUPERSEDED is terminal");
    expect(d.business.join(" ")).toContain("no quantities");
    expect(d.technical.some((t) => t.includes("Kafka key"))).toBe(true);
    expect(d.technical.some((t) => t.includes("migration 0017"))).toBe(true);
    expect(d.technical.some((t) => t.startsWith("`type` ="))).toBe(true);
    expect(d.decisions).toEqual(["ADR 0024 decision 3"]);
  });
  it("loses no sentence", () => {
    const d = splitDescription(SUPERSEDED);
    expect(d.business.length + d.technical.length).toBe(sentences(SUPERSEDED).length);
  });
  it("leaves a plain description whole", () => {
    const d = splitDescription("A pallet was received. It is ready to put away.");
    expect(d.technical).toEqual([]);
    expect(d.business).toHaveLength(2);
  });
  it("handles empty text", () => {
    expect(splitDescription(undefined)).toEqual({ business: [], technical: [], decisions: [] });
  });
  it("does not split inside code or parentheses", () => {
    expect(sentences("Raised for `a. B` (see x. Y) now. Next one.")).toEqual(["Raised for `a. B` (see x. Y) now.", "Next one."]);
  });
  it("renders code runs", () => {
    expect(codeRuns("a `b` c")).toEqual([{ code: false, text: "a " }, { code: true, text: "b" }, { code: false, text: " c" }]);
  });
});
