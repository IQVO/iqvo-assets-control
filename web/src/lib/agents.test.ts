import { describe, expect, it } from "vitest";
import { TaskState, type Task } from "@a2a-js/sdk";
import type { AgentSurface } from "../api/types";
import { toAnswer, userMessage } from "../api/a2a";
import {
  agentUrl, authorityOfDraft, authorityOfTags, cardDrift, draftFor, groupAgents, highestAuthority, isTerminal, mergeSkills, needsConfirmation, parseDraft, problemOf,
  showPart, skillsOfCard, stateLabel, type SkillView,
} from "./agents";

const surface = (system: string, name: string, authority: AgentSurface["authority"], kind: AgentSurface["kind"] = "a2a-skill"): AgentSurface => ({
  id: `${system}:${kind}:${name}`,
  name,
  kind,
  authority,
  release: "1.0.0",
  endpoint: `http://${system}-a2a.warehouse-systems.svc.cluster.local:8093/`,
  tags: [],
  description: `${name} of ${system}`,
  system: { type: "system", id: system, name: system.toUpperCase() },
  service: { type: "service", id: system, name: system },
  domain: { type: "domain", id: "wes", name: "WES" },
  evidence: [],
});
const skill = (id: string, authority: SkillView["authority"], examples: string[] = []): SkillView => ({ id, name: id, description: "", authority, examples });

describe("authority", () => {
  it("reads the level an authority tag declares and never infers one", () => {
    expect(authorityOfTags(["read", "authority:L1"])).toBe("L1");
    expect(authorityOfTags(["authority:L3"])).toBe("L3");
    expect(authorityOfTags(["write"])).toBe("unknown");
    expect(authorityOfTags(["authority:L5"])).toBe("unknown");
    expect(authorityOfTags()).toBe("unknown");
  });
  it("asks for a confirmation for every level that may change state, undeclared included", () => {
    expect(needsConfirmation("L1")).toBe(false);
    expect(needsConfirmation("L2")).toBe(false);
    expect(needsConfirmation("L3")).toBe(true);
    expect(needsConfirmation("L4")).toBe(true);
    expect(needsConfirmation("unknown")).toBe(true);
  });
  it("ranks undeclared above L4: it may be a write", () => {
    expect(highestAuthority([skill("a", "L1"), skill("b", "L3")])).toBe("L3");
    expect(highestAuthority([skill("a", "L4"), skill("b", "unknown")])).toBe("unknown");
    expect(highestAuthority([])).toBe("unknown");
  });
  it("gates a draft by its named skill, else by the agent's most powerful skill", () => {
    const skills = [skill("read_it", "L1"), skill("write_it", "L3")];
    expect(authorityOfDraft(parseDraft('{"skill":"read_it","arguments":{}}'), skills)).toEqual({ level: "L1", skill: "read_it" });
    expect(authorityOfDraft(parseDraft('{"skill":"write_it"}'), skills)).toEqual({ level: "L3", skill: "write_it" });
    expect(authorityOfDraft(parseDraft("what can you do?"), skills)).toEqual({ level: "L3", skill: undefined });
    expect(authorityOfDraft(parseDraft('{"skill":"nope"}'), skills)).toEqual({ level: "L3", skill: "nope" });
  });
});

describe("agents from the snapshot", () => {
  it("groups A2A skills per system, sorted, and ignores MCP tools", () => {
    const a = groupAgents([surface("b-ctx", "z_skill", "L1"), surface("b-ctx", "a_skill", "L3"), surface("a-ctx", "x", "unknown"), surface("a-ctx", "tool", "L1", "mcp-tool")]);
    expect(a.map((x) => x.id)).toEqual(["a-ctx", "b-ctx"]);
    expect(a[1].skills.map((s) => [s.id, s.authority])).toEqual([["a_skill", "L3"], ["z_skill", "L1"]]);
    expect(a[0].skills).toHaveLength(1);
    expect(a[0].advertised).toBe("http://a-ctx-a2a.warehouse-systems.svc.cluster.local:8093/");
  });
  it("prefers the live card's skills (with examples) and keeps the release's descriptions", () => {
    const released = [{ ...skill("s", "L1"), description: "from the release" }];
    expect(mergeSkills(released, [skill("s", "L1", ["{}"])])).toEqual([{ ...skill("s", "L1", ["{}"]), description: "from the release" }]);
    expect(mergeSkills(released, [])).toBe(released);
    expect(skillsOfCard({ skills: [{ id: "q", tags: ["authority:L2"], examples: ["e"] }] })).toEqual([{ id: "q", name: "q", description: "", authority: "L2", examples: ["e"] }]);
  });
  it("names the skills the live card adds or drops, and never compares versions (image tag vs release)", () => {
    expect(cardDrift(["a", "b"], { version: "9019d1d-arm64", skills: [{ id: "a" }, { id: "c" }] })).toEqual(["live card adds c", "live card no longer offers b"]);
    expect(cardDrift(["a"], { version: "anything", skills: [{ id: "a" }] })).toEqual([]);
  });
  it("reaches an agent at the edge, never at the card's address", () => {
    expect(agentUrl("http://localhost:8010/api/a2a/", "dock-scheduling")).toBe("http://localhost:8010/api/a2a/dock-scheduling");
    expect(agentUrl("/api/a2a", "a b")).toBe("/api/a2a/a%20b");
  });
});

describe("the composer", () => {
  it("starts from the skill's first JSON example, else the fleet envelope", () => {
    expect(draftFor(skill("get", "L1", ["prose first", '{"skill":"get","arguments":{"id":"1"}}']))).toBe('{\n  "skill": "get",\n  "arguments": {\n    "id": "1"\n  }\n}');
    expect(JSON.parse(draftFor(skill("get", "L1")))).toEqual({ skill: "get", arguments: {} });
  });
  it("sends JSON as a Data part and anything else as Text", () => {
    expect(parseDraft(' {"a":1} ')).toEqual({ kind: "data", value: { a: 1 } });
    expect(parseDraft("{not json")).toEqual({ kind: "text", value: "{not json" });
    expect(parseDraft("hello")).toEqual({ kind: "text", value: "hello" });
  });
  it("builds the A2A 1.0 user message the SDK serialises", () => {
    const m = userMessage({ kind: "data", value: { skill: "s" } }, "ctx-1");
    expect(m.contextId).toBe("ctx-1");
    expect(m.parts[0].content).toEqual({ $case: "data", value: { skill: "s" } });
    expect(m.parts[0].mediaType).toBe("application/json");
    expect(userMessage({ kind: "text", value: "hi" }, "c").parts[0].content).toEqual({ $case: "text", value: "hi" });
  });
});

describe("answers", () => {
  it("shows text, data, files and the fleet's in-band problem", () => {
    expect(showPart({ content: { $case: "text", value: "hi" } })).toEqual({ kind: "text", text: "hi" });
    const problem = { title: "Snapshot not found", status: 404, detail: "none yet" };
    expect(showPart({ content: { $case: "data", value: { skill: "s", problem } } })).toEqual({ kind: "data", value: { skill: "s", problem }, problem });
    expect(showPart({ content: { $case: "url", value: "https://x/y.pdf" }, filename: "y.pdf", mediaType: "application/pdf" })).toEqual({ kind: "file", name: "y.pdf", url: "https://x/y.pdf", mediaType: "application/pdf" });
    expect(showPart({})).toBeUndefined();
    expect(problemOf({ problem: { status: 1 } })).toBeUndefined();
  });
  it("reads a Task answer: its state, status message and artifacts", () => {
    const task = {
      id: "t1",
      contextId: "c1",
      status: { state: TaskState.TASK_STATE_WORKING, message: { parts: [{ content: { $case: "text", value: "on it" } }] } },
      artifacts: [{ artifactId: "a1", name: "", parts: [{ content: { $case: "data", value: { n: 1 } } }] }],
      history: [],
    } as unknown as Task;
    const a = toAnswer(task);
    expect(a).toEqual({ kind: "task", id: "t1", contextId: "c1", state: "TASK_STATE_WORKING", status: [{ kind: "text", text: "on it" }], artifacts: [{ name: "a1", parts: [{ kind: "data", value: { n: 1 }, problem: undefined }] }] });
    expect(isTerminal("TASK_STATE_WORKING")).toBe(false);
    expect(isTerminal("TASK_STATE_COMPLETED")).toBe(true);
    expect(stateLabel("TASK_STATE_INPUT_REQUIRED")).toBe("input required");
  });
});
