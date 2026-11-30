import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { FolderField, FolderPicker } from "../components/FolderPicker";

function mockFetch(handler: (url: string) => Response) {
  const fetch = vi.fn(async (url: string) => handler(url));
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

function listing(dir: string, entries: { name: string; path: string }[]) {
  return Response.json({
    key: "music",
    root: "downloads",
    dir,
    parent: dir === "complete" ? "" : "",
    entries,
    truncated: false,
  });
}

describe("folder picker", () => {
  it("browses the downloads root and reports the chosen folder", async () => {
    const fetch = mockFetch((url) => {
      const dir = new URL(url, "http://localhost").searchParams.get("dir");
      return dir === "complete"
        ? listing("complete", [{ name: "Album", path: "complete/Album" }])
        : listing("", [{ name: "complete", path: "complete" }]);
    });
    const picked: string[] = [];
    render(
      <Theme>
        <FolderPicker
          open
          onOpenChange={() => {}}
          libraryKey="music"
          root="downloads"
          initialDir=""
          onPick={(path) => picked.push(path)}
        />
      </Theme>,
    );
    expect(await screen.findByText("Downloads root")).toBeVisible();
    await userEvent.click(
      await screen.findByRole("option", { name: /complete/ }),
    );
    await userEvent.click(await screen.findByRole("option", { name: /Album/ }));
    await userEvent.click(
      screen.getByRole("button", { name: "Use this folder" }),
    );
    expect(picked).toEqual(["complete/Album"]);
    expect(
      fetch.mock.calls.every(([url]) => String(url).includes("root=downloads")),
    ).toBe(true);
  });

  it("refuses a folder that already exists when a new one is required", async () => {
    mockFetch(() =>
      Response.json({
        key: "movies",
        root: "media",
        dir: "Films",
        parent: "",
        entries: [{ name: "Films", path: "Films" }],
        truncated: false,
      }),
    );
    render(
      <Theme>
        <FolderPicker
          open
          onOpenChange={() => {}}
          libraryKey="movies"
          initialDir="Films"
          mustNotExist
          onPick={() => {}}
        />
      </Theme>,
    );
    expect(await screen.findByText(/That folder already exists/)).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Use this folder" }),
    ).toBeDisabled();
  });

  it("wires a folder field to the picker", async () => {
    mockFetch(() =>
      Response.json({
        key: "music",
        root: "media",
        dir: "",
        parent: "",
        entries: [{ name: "Music", path: "Music" }],
        truncated: false,
      }),
    );
    function Harness() {
      const [value, setValue] = useState("");
      return (
        <FolderField
          ariaLabel="Destination root"
          value={value}
          onChange={setValue}
          libraryKey="music"
        />
      );
    }
    render(
      <Theme>
        <Harness />
      </Theme>,
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Browse for destination root" }),
    );
    await userEvent.click(await screen.findByRole("option", { name: /Music/ }));
    await userEvent.click(
      screen.getByRole("button", { name: "Use this folder" }),
    );
    await waitFor(() =>
      expect(screen.getByLabelText("Destination root")).toHaveValue("Music"),
    );
  });
});
