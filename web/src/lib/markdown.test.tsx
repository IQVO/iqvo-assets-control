import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { Markdown, parseBlocks, stripFrontMatter } from "./markdown";

const view = (source: string, adr?: (n: string) => string | undefined) =>
  render(
    <MemoryRouter>
      <Markdown source={source} links={{ adr }} />
    </MemoryRouter>,
  );

describe("the decision record Markdown", () => {
  it("drops the front matter and the title heading, which the page header shows", () => {
    expect(stripFrontMatter("---\ntitle: x\n---\n# T\n")).toBe("# T\n");
    view("---\ntitle: x\n---\n\n# 8. The title\n\n## Status\n\nAccepted.\n");
    expect(screen.queryByText("8. The title")).toBeNull();
    expect(screen.getByRole("heading", { name: "Status" })).toBeInTheDocument();
  });

  it("renders lists, nested lists, tables and code as elements", () => {
    const { container } = view(`## Decision

1. one
2. two
   - nested

| a | b |
| --- | ---: |
| \`x\` | 2 |

\`\`\`go
fmt.Println("hi")
\`\`\`
`);
    expect(container.querySelectorAll("ol > li")).toHaveLength(2);
    expect(container.querySelector("ol > li:nth-child(2) ul li")?.textContent).toBe("nested");
    expect(container.querySelector("table td code")?.textContent).toBe("x");
    expect(container.querySelector("td:nth-child(2)")).toHaveStyle({ textAlign: "right" });
    expect(container.querySelector("pre code")?.textContent).toBe('fmt.Println("hi")');
  });

  it("never turns repository text into markup or a script link", () => {
    const { container } = view('<img src=x onerror="alert(1)"> [bad](javascript:alert(1)) [ok](https://example.com) **b**');
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("a[href^=javascript]")).toBeNull();
    const ok = screen.getByRole("link", { name: "ok" });
    expect(ok).toHaveAttribute("href", "https://example.com");
    expect(ok).toHaveAttribute("rel", "noopener noreferrer");
    expect(container.querySelector("strong")?.textContent).toBe("b");
  });

  it("links ADR mentions and sibling file links to the records the caller resolves", () => {
    view("See ADR 0002 and [the slotting record](./0003-slotting.md), not ADR 0099.", (n) => (n === "0099" ? undefined : `/decisions/x%3A${n}`));
    expect(screen.getByRole("link", { name: "ADR 0002" })).toHaveAttribute("href", "/decisions/x%3A0002");
    expect(screen.getByRole("link", { name: "the slotting record" })).toHaveAttribute("href", "/decisions/x%3A0003");
    expect(screen.queryByRole("link", { name: "ADR 0099" })).toBeNull();
  });

  it("keeps a paragraph's lines together and splits blocks at blank lines", () => {
    expect(parseBlocks(["one", "two", "", "three"]).map((b) => b.t)).toEqual(["para", "para"]);
  });
});
