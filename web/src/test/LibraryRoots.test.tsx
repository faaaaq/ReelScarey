import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import {
  LibrariesSettings,
  type LibrariesConfig,
} from "../components/LibrariesSettings";
import { ExistingLibrary } from "../pages/ExistingLibrary";
import { setCSRFToken } from "../api";

const roots = {
  revision: 5,
  media_root: "/media",
  libraries: [
    {
      key: "movies",
      name: "Movies",
      kind: "movie",
      configured: true,
      roots: [
        { path: "Movies", available: true, default: false },
        { path: "Movies 4K", available: true, default: false },
      ],
    },
    {
      key: "tv",
      name: "TV Shows",
      kind: "series",
      configured: false,
      roots: [{ path: "TV Shows", available: true, default: true }],
    },
    {
      key: "anime",
      name: "Anime",
      kind: "series",
      configured: false,
      roots: [{ path: "Anime", available: false, default: true }],
    },
    {
      key: "music",
      name: "Music",
      kind: "music",
      configured: false,
      roots: [{ path: "music", available: true, default: true }],
    },
  ],
};

const libraries: LibrariesConfig = {
  revision: 7,
  main_root: "/media",
  libraries: [
    {
      key: "movies",
      name: "Movies",
      folder: "Movies",
      content: "movie",
      preset: "legacy",
      movie_template: "",
      series_template: "",
      episode_template: "",
      path: "/media/Movies",
      builtin: true,
      titles: 42,
      scan_roots: [
        { path: "Movies", available: true, default: true },
        { path: "Movies 4K", available: true, default: false },
      ],
      scan_roots_configured: true,
    },
    {
      key: "tv",
      name: "TV Shows",
      folder: "TV Shows",
      content: "series",
      preset: "legacy",
      movie_template: "",
      series_template: "",
      episode_template: "",
      path: "/media/TV Shows",
      builtin: true,
      titles: 3,
      scan_roots: [{ path: "TV Shows", available: true, default: true }],
      scan_roots_configured: false,
    },
    {
      key: "anime",
      name: "Anime",
      folder: "Anime",
      content: "mixed",
      preset: "legacy",
      movie_template: "",
      series_template: "",
      episode_template: "",
      path: "/media/Anime",
      builtin: true,
      titles: 0,
      scan_roots: [{ path: "Anime", available: false, default: true }],
      scan_roots_configured: false,
    },
  ],
};

function mockFetch(handler: (url: string, options?: RequestInit) => Response) {
  const fetch = vi.fn(async (url: string, options?: RequestInit) =>
    handler(url, options),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

describe("libraries settings", () => {
  it("shows each library's resolved path and saves folders with scan roots", async () => {
    setCSRFToken("fixture-csrf");
    const fetch = mockFetch((url, options) => {
      if (url.endsWith("/organization") && options?.method === "PUT") {
        return Response.json(libraries);
      }
      return Response.json(libraries);
    });
    render(
      <Theme>
        <MemoryRouter>
          <LibrariesSettings config={libraries} saved={() => {}} />
        </MemoryRouter>
      </Theme>,
    );
    expect(await screen.findByText("Libraries")).toBeVisible();
    expect(screen.getByText("/media/Movies")).toBeVisible();
    expect(screen.getByText("/media/TV Shows")).toBeVisible();
    expect(screen.getByText(/42 titles/)).toBeVisible();
    const folder = screen.getAllByLabelText("Folder")[0];
    await userEvent.clear(folder);
    await userEvent.type(folder, "Films");
    await userEvent.click(
      screen.getByRole("button", { name: "Save libraries" }),
    );
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(
          ([url, options]) =>
            url.endsWith("/organization") && options?.method === "PUT",
        ),
      ).toBe(true),
    );
    const call = fetch.mock.calls.find(
      ([url, options]) =>
        url.endsWith("/organization") && options?.method === "PUT",
    );
    const body = JSON.parse(String(call?.[1]?.body));
    expect(body.revision).toBe(7);
    expect(body.libraries[0]).toMatchObject({
      key: "movies",
      folder: "Films",
      scan_roots: [{ path: "Movies" }, { path: "Movies 4K" }],
    });
    expect(call?.[1]?.headers).toMatchObject({
      "X-CSRF-Token": "fixture-csrf",
    });
  });

  it("reviews a relocation without moving files", async () => {
    const fetch = mockFetch((url, options) => {
      if (
        url.endsWith("/organization/libraries/movies/relocate") &&
        options?.method === "POST"
      ) {
        return Response.json(
          { id: "move-1", state: "review" },
          { status: 201 },
        );
      }
      return Response.json(libraries);
    });
    render(
      <Theme>
        <MemoryRouter>
          <LibrariesSettings config={libraries} saved={() => {}} />
        </MemoryRouter>
      </Theme>,
    );
    await userEvent.click(
      (await screen.findAllByRole("button", { name: "Relocate" }))[0],
    );
    const input = await screen.findByLabelText("New folder");
    await userEvent.clear(input);
    await userEvent.type(input, "Films");
    await userEvent.click(screen.getByRole("button", { name: "Review move" }));
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(([url]) =>
          url.endsWith("/organization/libraries/movies/relocate"),
        ),
      ).toBe(true),
    );
    const call = fetch.mock.calls.find(([url]) =>
      url.endsWith("/organization/libraries/movies/relocate"),
    );
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({ folder: "Films" });
    expect(
      await screen.findByRole("link", { name: "Review and apply the move" }),
    ).toHaveAttribute("href", "/organization?plan=move-1");
  });

  it("picks a scan folder by browsing instead of typing it", async () => {
    const fetch = mockFetch((url) => {
      if (url.includes("/library/roots/browse")) {
        const dir = new URL(url, "http://localhost").searchParams.get("dir");
        return Response.json({
          key: "movies",
          dir,
          parent: dir === "Movies/4K" ? "Movies" : "",
          entries:
            dir === "Movies"
              ? [{ name: "4K", path: "Movies/4K" }]
              : dir === "Movies/4K"
                ? []
                : [{ name: "Movies", path: "Movies" }],
          truncated: false,
        });
      }
      return Response.json(libraries);
    });
    render(
      <Theme>
        <MemoryRouter>
          <LibrariesSettings config={libraries} saved={() => {}} />
        </MemoryRouter>
      </Theme>,
    );
    await userEvent.click(
      (
        await screen.findAllByRole("button", {
          name: "Browse for scan folder 1",
        })
      )[0],
    );
    await userEvent.click(
      (await screen.findAllByRole("option", { name: /4K/ }))[0],
    );
    await screen.findByText(/Selected:/);
    await userEvent.click(
      screen.getAllByRole("button", { name: "Use this folder" })[0],
    );
    await waitFor(() =>
      expect(screen.getAllByLabelText("Scan folder 1")[0]).toHaveValue(
        "Movies/4K",
      ),
    );
    expect(
      fetch.mock.calls.some(([url]) => String(url).includes("dir=Movies%2F4K")),
    ).toBe(true);
  });
});

describe("existing library root selection", () => {
  it("scans all configured roots or one chosen root", async () => {
    const fetch = mockFetch((url, options) => {
      if (url.endsWith("/library/imports") && options?.method === "POST") {
        return Response.json(
          {
            id: "scan-root",
            kind: "movie",
            roots: ["Movies 4K"],
            state: "queued",
          },
          { status: 202 },
        );
      }
      return Response.json({
        items: [],
        media_root: "/media",
        movie_root: "/media/Movies",
        series_root: "/media/TV Shows",
        collections: [
          {
            key: "movies",
            name: "Movies",
            content: "movie",
            movie_root: "/media/Movies",
            series_root: "",
            roots: roots.libraries[0].roots,
          },
          {
            key: "tv",
            name: "TV Shows",
            content: "series",
            movie_root: "",
            series_root: "/media/TV Shows",
            roots: roots.libraries[1].roots,
          },
          {
            key: "anime",
            name: "Anime",
            content: "series",
            movie_root: "",
            series_root: "/media/Anime",
            roots: roots.libraries[2].roots,
          },
        ],
      });
    });
    render(
      <Theme>
        <MemoryRouter initialEntries={["/import"]}>
          <ExistingLibrary />
        </MemoryRouter>
      </Theme>,
    );
    const selector = await screen.findByRole("combobox", {
      name: "Scan folder",
    });
    expect(selector).toHaveValue("");
    expect(
      screen.getByRole("option", { name: "All configured roots (2)" }),
    ).toBeInTheDocument();
    await userEvent.selectOptions(selector, "Movies 4K");
    await userEvent.click(
      screen.getByRole("button", { name: "Scan and match library" }),
    );
    await waitFor(() => {
      const post = fetch.mock.calls.find(
        ([, options]) => options?.method === "POST",
      );
      expect(JSON.parse(String(post?.[1]?.body))).toEqual({
        kind: "movie",
        automatic_matching: true,
        root: "Movies 4K",
      });
    });
  });
});
