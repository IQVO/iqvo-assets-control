import { describe, expect, it } from "vitest";
import fixtures from "./fixtures.json";
import { withDependencyMessages } from "./dependencyMessages";
import type { Fixtures } from "./landscape";

const fx = withDependencyMessages(fixtures as unknown as Fixtures);
const sys = (id: string) => fx.systems.find((s) => s.id === id)!;

describe("dependency messages derived for recorded fixtures", () => {
  it("lists the events warehouse-planning consumes, under the system that publishes them", () => {
    const wp = sys("warehouse-planning");
    for (const r of wp.dependsOn.filter((x) => x.technologies.includes("event"))) {
      const events = r.messages.filter((m) => m.technology === "event");
      expect(events.length, r.system.id).toBeGreaterThan(0);
      for (const m of events) expect(m.type).toBe("event");
    }
    const dock = wp.dependsOn.find((r) => r.system.id === "dock-scheduling")!;
    expect(dock.messages.map((m) => m.name)).toContain("DockAppointmentBooked");
  });

  it("answers both sides of one dependency with the same messages", () => {
    for (const s of fx.systems)
      for (const r of s.dependsOn) {
        const other = sys(r.system.id)?.dependedOnBy.find((x) => x.system.id === s.id);
        if (other) expect(other.messages).toEqual(r.messages);
      }
  });

  it("only lists a message over a technology the dependency has, and copies on write", () => {
    for (const s of fx.systems) for (const r of s.dependsOn) for (const m of r.messages) expect(r.technologies).toContain(m.technology);
    expect(fx).not.toBe(fixtures);
    expect(withDependencyMessages(fx)).toBe(fx);
  });
});
