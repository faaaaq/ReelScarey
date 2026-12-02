import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { ReleaseBlacklist } from "../pages/Blacklist";
import type { ReleaseExclusion } from "../api";

function mount(initial: ReleaseExclusion[] = []) {
  let rules = [...initial];
  const fetch = vi.fn(async (url: string, options?: RequestInit) => {
    const path = new URL(url, "http://local").pathname;
    if (path.endsWith("/organization"))
      return Response.json({
        libraries: [
          { key: "movies", name: "Movies", titles: 4 },
          { key: "tv", name: "TV Shows", titles: 2 },
        ],
      });
    if (path.endsWith("/releases/blacklist"))
      return Response.json({ items: [] });
    if (path.endsWith("/releases/exclusions") && !options?.method) {
      return Response.json({ items: rules });
    }
    if (path.endsWith("/releases/exclusions") && options?.method === "POST") {
      const body = JSON.parse(String(options.body));
      if (rules.some((rule) => rule.pattern === body.pattern))
        return Response.json(
          {
            error: {
              code: "invalid_exclusion",
              message: "That rule already exists.",
            },
          },
          { status: 400 },
        );
      const created = {
        id: rules.length + 1,
        library_key: body.library_key,
        pattern: body.pattern,
        created_at: 1700000000,
      };
      rules = [...rules, created];
      return Response.json(created, { status: 201 });
    }
    if (
      path.includes("/releases/exclusions/") &&
      options?.method === "DELETE"
    ) {
      const id = Number(path.split("/").at(-1));
      rules = rules.filter((rule) => rule.id !== id);
      return Response.json({ removed: true });
    }
    return Response.json({});
  });
  vi.stubGlobal("fetch", fetch);
  render(
    <MemoryRouter>
      <Theme>
        <ReleaseBlacklist />
      </Theme>
    </MemoryRouter>,
  );
  return { fetch, rules: () => rules };
}

describe("library release rules", () => {
  it("adds a rule to the selected library and lists it", async () => {
    const { fetch } = mount();
    await userEvent.selectOptions(
      await screen.findByLabelText("Library"),
      "tv",
    );
    await userEvent.type(screen.getByLabelText("Word or phrase"), "german dl");
    await userEvent.click(screen.getByRole("button", { name: "Add rule" }));
    await screen.findByText("Added “german dl” to TV Shows.");
    const table = await screen.findByRole("table", {
      name: "Library release rules",
    });
    expect(within(table).getByText("TV Shows")).toBeInTheDocument();
    expect(within(table).getByText("german dl")).toBeInTheDocument();
    const post = fetch.mock.calls.find(([, o]) => o?.method === "POST")!;
    expect(JSON.parse(String(post[1]?.body))).toEqual({
      library_key: "tv",
      pattern: "german dl",
    });
  });

  it("reports a duplicate rule and keeps the field for another try", async () => {
    mount([
      { id: 1, library_key: "movies", pattern: "cam", created_at: 1700000000 },
    ]);
    const input = await screen.findByLabelText("Word or phrase");
    await userEvent.type(input, "cam");
    await userEvent.click(screen.getByRole("button", { name: "Add rule" }));
    await screen.findByRole("alert");
    expect(screen.getByRole("alert")).toHaveTextContent("already exists");
    expect(input).toHaveValue("cam");
  });

  it("removes a rule after confirmation", async () => {
    const { fetch } = mount([
      {
        id: 3,
        library_key: "movies",
        pattern: "readnfo",
        created_at: 1700000000,
      },
    ]);
    const table = await screen.findByRole("table", {
      name: "Library release rules",
    });
    await userEvent.click(
      within(table).getByRole("button", { name: "Remove readnfo" }),
    );
    await userEvent.click(screen.getByRole("button", { name: "Remove rule" }));
    await waitFor(() =>
      expect(
        screen.queryByRole("table", { name: "Library release rules" }),
      ).not.toBeInTheDocument(),
    );
    const del = fetch.mock.calls.find(([, o]) => o?.method === "DELETE")!;
    expect(del[0]).toContain("/releases/exclusions/3");
  });
});
