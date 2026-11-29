import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Dialog, Theme } from "@radix-ui/themes";
import { MemoryRouter } from "react-router-dom";
import { describe, it, expect, vi } from "vitest";
import App from "../App";
import {
  MatchReview,
  type DiscoveredFile,
  type LibraryScan,
} from "../pages/ExistingLibrary";

const movie = {
  id: 1,
  kind: "movie",
  tmdb_id: 11,
  title: "Owned fixture",
  year: 2026,
  status: "missing",
  monitored: false,
  overview: "Canonical fixture",
  poster_url: "",
  poster_path: "",
  release_date: "",
  runtime_minutes: 96,
};
const scan: LibraryScan = {
  id: "a".repeat(32),
  kind: "movie",
  media_root: "/media",
  folder: "Movies",
  state: "completed",
  message: "Discovery finished. Review files before adding them.",
  created_at: 1,
  updated_at: 1,
  discovered: 1,
  registered: 0,
  queued: 0,
  needs_match: 1,
  needs_attention: 0,
  examined: 1,
  skipped: 0,
};
const file: DiscoveredFile = {
  id: "b".repeat(32),
  scan_id: scan.id,
  path: "Movies/Owned.Fixture.2026.mp4",
  full_path: "/media/Movies/Owned.Fixture.2026.mp4",
  hint: "Owned fixture",
  size_bytes: 1000000,
  mtime: 1,
  state: "review",
  media_id: null,
  media_file_id: null,
  message: "",
};
function mount() {
  render(
    <Theme>
      <MemoryRouter initialEntries={["/import"]}>
        <App />
      </MemoryRouter>
    </Theme>,
  );
}
function setup(
  extra?: (url: string, options?: RequestInit) => Response | undefined,
  kind: "movie" | "series" = "movie",
) {
  let state = "review";
  const fetch = vi.fn(async (url: string, options?: RequestInit) => {
    const custom = extra?.(url, options);
    if (custom) return custom;
    if (url.endsWith("/auth/session"))
      return Response.json({
        authenticated: true,
        setup_required: false,
        session: {
          username: "fixture",
          csrf_token: "fixture-csrf",
          expires_at: 9999999999,
        },
      });
    if (url.endsWith("/library/imports"))
      return Response.json({
        items: [{ ...scan, kind }],
        media_root: "/media",
        movie_root: "/media/Movies",
        series_root: "/media/TV",
      });
    if (url.includes(`/library/imports/${scan.id}?`))
      return Response.json({
        scan: { ...scan, kind },
        items: [{ ...file, state }],
        page: 1,
        total: 1,
        limit: 50,
      });
    if (url.includes("/library/imports/catalog?"))
      return Response.json({ items: [{ ...movie, kind }] });
    if (url.endsWith(`/library/imports/${scan.id}/duplicates`))
      return Response.json({ items: [], truncated: false });
    if (url.endsWith("/providers/tmdb"))
      return Response.json({ configured: true });
    if (url.endsWith("/register") && options?.method === "POST") {
      state = "queued";
      return Response.json({ queued: true }, { status: 202 });
    }
    return Response.json(
      { error: { message: "Unexpected fixture request" } },
      { status: 404 },
    );
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
describe("existing library discovery and review", () => {
  it("reads status without starting a scan and submits only the configured media type", async () => {
    let started = false;
    const fetch = setup((url, options) => {
      if (url.endsWith("/library/imports") && options?.method === "POST") {
        started = true;
        return Response.json(scan, { status: 202 });
      }
      if (url.endsWith("/library/imports"))
        return Response.json({
          items: started ? [scan] : [],
          media_root: "/media",
          movie_root: "/media/Movies",
          series_root: "/media/TV",
        });
    });
    mount();
    await screen.findByText("No discovery scans yet.");
    expect(
      screen.getByRole("link", { name: /Open Music Import/ }),
    ).toHaveAttribute("href", "/music/import");
    expect(
      screen.getByRole("link", { name: "Open Music Library Import" }),
    ).toHaveAttribute("href", "/music/import");
    expect(
      fetch.mock.calls.some(([, options]) => options?.method === "POST"),
    ).toBe(false);
    await userEvent.click(
      screen.getByRole("button", { name: "Scan and match library" }),
    );
    await screen.findByRole("button", { name: "Review match" });
    const call = fetch.mock.calls.find(
      ([, options]) => options?.method === "POST",
    );
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({
      kind: "movie",
      automatic_matching: true,
    });
    expect(call?.[1]?.headers).toMatchObject({
      "X-CSRF-Token": "fixture-csrf",
    });
  });
  it("defaults the target to TV when arriving from the series collection link", async () => {
    let body: Record<string, unknown> | undefined;
    const fetch = setup((url, options) => {
      if (url.endsWith("/library/imports") && options?.method === "POST") {
        body = JSON.parse(String(options?.body));
        return Response.json({ ...scan, kind: "series" }, { status: 202 });
      }
      if (url.endsWith("/library/imports"))
        return Response.json({
          items: body ? [{ ...scan, kind: "series" }] : [],
          media_root: "/media",
          movie_root: "/media/Movies",
          series_root: "/media/TV",
        });
    });
    render(
      <Theme>
        <MemoryRouter initialEntries={["/import?collection=series"]}>
          <App />
        </MemoryRouter>
      </Theme>,
    );
    await screen.findByLabelText("Scan media type");
    expect(screen.getByLabelText("Scan media type")).toHaveValue("series");
    await userEvent.click(
      screen.getByRole("button", { name: "Scan and match library" }),
    );
    await waitFor(() => expect(body).toBeDefined());
    expect(body?.kind).toBe("series");
    expect(fetch.mock.calls.some(([url]) => url.includes("collection="))).toBe(
      false,
    );
  });
  it("requires explicit movie review and never submits a client-supplied file path", async () => {
    const fetch = setup();
    mount();
    await userEvent.click(
      await screen.findByRole("button", { name: "Review match" }),
    );
    const dialog = screen.getByRole("dialog");
    const submit = within(dialog).getByRole("button", {
      name: "Verify & add in place",
    });
    expect(submit).toBeDisabled();
    await userEvent.click(
      await within(dialog).findByRole("button", { name: "Choose title" }),
    );
    expect(submit).toBeDisabled();
    await userEvent.click(
      within(dialog).getByRole("checkbox", {
        name: "I checked that this file belongs to this movie.",
      }),
    );
    await userEvent.click(submit);
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    const call = fetch.mock.calls.find(([url]) => url.endsWith("/register"));
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({
      media_id: 1,
      episode_ids: [],
      reviewed: true,
    });
    expect(call?.[1]?.headers).toMatchObject({
      "X-CSRF-Token": "fixture-csrf",
    });
  });
  it("requires individual TV episode choices and sends the reviewed group", async () => {
    const fetch = setup((url) => {
      if (url.endsWith("/library/series/1"))
        return Response.json({
          ...movie,
          kind: "series",
          revision: 1,
          seasons: [
            { id: 2, number: 1, title: "Season 1", loaded_at: "saved" },
          ],
        });
      if (url.endsWith("/seasons/1"))
        return Response.json({
          season: { id: 2, number: 1, loaded_at: "saved" },
          revision: 1,
          episodes: [
            { id: 9, number: 1, title: "Pilot", available: false },
            { id: 10, number: 2, title: "Return", available: false },
          ],
        });
    }, "series");
    mount();
    await userEvent.click(
      await screen.findByRole("button", { name: "Review match" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Choose title" }),
    );
    const pilot = await screen.findByRole("checkbox", { name: "E01 · Pilot" });
    expect(pilot).not.toBeChecked();
    await userEvent.click(pilot);
    await userEvent.click(
      screen.getByRole("checkbox", { name: "E02 · Return" }),
    );
    await userEvent.click(
      screen.getByRole("checkbox", {
        name: "I checked that this file belongs to this show and selected episodes.",
      }),
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Verify & add in place" }),
    );
    await waitFor(() =>
      expect(fetch.mock.calls.some(([url]) => url.endsWith("/register"))).toBe(
        true,
      ),
    );
    const call = fetch.mock.calls.find(([url]) => url.endsWith("/register"));
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({
      media_id: 1,
      episode_ids: [9, 10],
      reviewed: true,
    });
  });
  it("adds a canonical TMDb title with monitoring paused and still waits for registration review", async () => {
    const fetch = setup((url, options) => {
      if (url.includes("/library/imports/catalog?"))
        return Response.json({ items: [] });
      if (url.includes("/metadata/movies?"))
        return Response.json({
          items: [{ ...movie, id: undefined, in_library: false }],
          page: 1,
          total_pages: 1,
          total_results: 1,
        });
      if (url.endsWith("/library/movies") && options?.method === "POST")
        return Response.json({ item: movie, created: true }, { status: 201 });
    });
    mount();
    await userEvent.click(
      await screen.findByRole("button", { name: "Review match" }),
    );
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Search TMDb" })).toBeEnabled(),
    );
    await userEvent.click(screen.getByRole("button", { name: "Search TMDb" }));
    await userEvent.click(
      await screen.findByRole("button", { name: "Add & choose" }),
    );
    await screen.findByRole("heading", {
      name: "Selected: Owned fixture (2026)",
    });
    const call = fetch.mock.calls.find(
      ([url, options]) =>
        url.endsWith("/library/movies") && options?.method === "POST",
    );
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({
      tmdb_id: 11,
      monitored: false,
    });
    expect(fetch.mock.calls.some(([url]) => url.endsWith("/register"))).toBe(
      false,
    );
  });
  it("keeps the reviewed match visible when the server refuses a changed or conflicting file", async () => {
    setup((url, options) =>
      url.endsWith("/register") && options?.method === "POST"
        ? Response.json(
            {
              error: {
                message: "The file changed since discovery. Start a new scan.",
              },
            },
            { status: 409 },
          )
        : undefined,
    );
    mount();
    await userEvent.click(
      await screen.findByRole("button", { name: "Review match" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Choose title" }),
    );
    await userEvent.click(
      screen.getByRole("checkbox", {
        name: "I checked that this file belongs to this movie.",
      }),
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Verify & add in place" }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Start a new scan.",
    );
    expect(screen.getByRole("dialog")).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Verify & add in place" }),
    ).toBeEnabled();
  });
});

describe("automatic existing-library matching", () => {
  it("separates matched files from unmatched files and offers their own filter", async () => {
    const fetch = setup((url) => {
      if (url.includes(`/library/imports/${scan.id}?`))
        return Response.json({
          scan: {
            ...scan,
            discovered: 1605,
            registered: 16,
            matched: 1347,
            queued: 1,
            needs_match: 241,
            automatic_matching: {
              state: "running",
              phase: "queue",
              message: "Attaching matched files",
              resolved: 1605,
              queued: 17,
              review: 241,
            },
          },
          items: url.includes("state=matched")
            ? [{ ...file, state: "matched" }]
            : [],
          page: 1,
          total: url.includes("state=matched") ? 1 : 0,
          limit: 50,
        });
    });
    mount();
    const unmatched = await screen.findByText("Unmatched");
    expect(unmatched.parentElement).toHaveTextContent("241");
    expect(
      screen.getByText(
        "1347 matched, waiting to attach · 1 queued or inspecting · 241 need review",
      ),
    ).toBeInTheDocument();
    const option = screen.getByRole("option", {
      name: "Matched, waiting to attach",
    });
    await userEvent.selectOptions(option.parentElement!, "matched");
    expect(
      await screen.findByText("Matched", { selector: "span" }),
    ).toBeInTheDocument();
    expect(
      fetch.mock.calls.some(([url]) => url.includes("state=matched")),
    ).toBe(true);
    expect(
      screen.queryByRole("button", { name: "Review match" }),
    ).not.toBeInTheDocument();
  });

  it("allows opting out before starting discovery", async () => {
    const fetch = setup((url, options) => {
      if (url.endsWith("/library/imports") && options?.method === "POST")
        return Response.json(scan, { status: 202 });
    });
    mount();
    const checkbox = await screen.findByRole("checkbox", {
      name: "Automatically match and register clear results",
    });
    expect(checkbox).toBeChecked();
    await userEvent.click(checkbox);
    await userEvent.click(
      screen.getByRole("button", { name: "Scan configured folder" }),
    );
    await waitFor(() =>
      expect(fetch.mock.calls.some(([, o]) => o?.method === "POST")).toBe(true),
    );
    const request = fetch.mock.calls.find(
      ([url, o]) => url.endsWith("/library/imports") && o?.method === "POST",
    );
    expect(JSON.parse(String(request?.[1]?.body))).toEqual({
      kind: "movie",
      automatic_matching: false,
    });
  });
  it("starts matching an existing scan, displays progress and stops it", async () => {
    let state = "";
    const fetch = setup((url, options) => {
      if (url.endsWith("/matches/automatic")) {
        state =
          JSON.parse(String(options?.body)).action === "start"
            ? "running"
            : "cancelled";
        return Response.json({}, { status: 202 });
      }
      if (url.includes(`/library/imports/${scan.id}?`))
        return Response.json({
          scan: {
            ...scan,
            automatic_matching: state
              ? {
                  state,
                  phase: "resolve",
                  message: "Matching fixture titles",
                  resolved: 1,
                  queued: 0,
                  review: 0,
                }
              : undefined,
          },
          items: [file],
          page: 1,
          total: 1,
          limit: 50,
        });
    });
    mount();
    await userEvent.click(
      await screen.findByRole("button", {
        name: "Match clear files automatically",
      }),
    );
    expect(
      await screen.findByText("Automatic matching: running"),
    ).toBeInTheDocument();
    await userEvent.click(
      screen.getByRole("button", { name: "Stop automatic matching" }),
    );
    expect(
      await screen.findByText("Automatic matching: cancelled"),
    ).toBeInTheDocument();
    const calls = fetch.mock.calls.filter(([url]) =>
      url.endsWith("/matches/automatic"),
    );
    expect(calls.map(([, o]) => JSON.parse(String(o?.body)))).toEqual([
      { action: "start" },
      { action: "stop" },
    ]);
    expect(calls[0][1]?.headers).toMatchObject({
      "X-CSRF-Token": "fixture-csrf",
    });
  });
});

describe("existing-library duplicate variants and review reset", () => {
  const duplicateFile = (
    id: string,
    extension: string,
    size: number,
  ): DiscoveredFile => ({
    ...file,
    id,
    path: `Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.${extension}`,
    full_path: `/media/Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.${extension}`,
    hint: "Hunter x Hunter",
    size_bytes: size,
    message:
      "Multiple files map to the same episode. Choose one file to register for this episode and skip the duplicate variants.",
  });

  it("keeps only the selected file and confirms permanent deletion of the other", async () => {
    const keep = duplicateFile("c".repeat(32), "mkv", 3000000000);
    const other = duplicateFile("d".repeat(32), "mp4", 1000000000);
    const group = {
      key: "episode:501",
      media_id: 1,
      series_title: "Hunter x Hunter",
      series_year: 2011,
      episode: {
        episode_id: 501,
        tmdb_id: 4629801,
        season: 2,
        number: 1,
        title: "A x Hard x Master",
      },
      files: [keep, other],
    };
    const fetch = setup((url, options) => {
      if (url.endsWith(`/library/imports/${scan.id}/duplicates`))
        return Response.json({ items: [group], truncated: false });
      if (url.endsWith("/duplicates/resolve") && options?.method === "POST")
        return Response.json({ queued: true, skipped: 1 }, { status: 202 });
    }, "series");
    mount();
    const panel = await screen.findByRole("region", {
      name: "Duplicate episode files",
    });
    expect(within(panel).getByText(/2 files claim this episode/)).toBeVisible();
    await userEvent.click(
      within(panel).getByRole("radio", { name: /A x Hard x Master\.mkv/ }),
    );
    expect(
      screen.queryByRole("button", { name: "Replace a registered file" }),
    ).not.toBeInTheDocument();
    await userEvent.click(
      within(panel).getByRole("button", {
        name: "Keep selected & delete others",
      }),
    );
    const confirmation = screen.getByRole("alertdialog");
    expect(confirmation).toHaveTextContent(other.full_path);
    expect(confirmation).toHaveTextContent("This cannot be undone.");
    await userEvent.click(
      within(confirmation).getByRole("button", {
        name: "Delete unselected files",
      }),
    );
    await waitFor(() => {
      const call = fetch.mock.calls.find(([url]) =>
        url.endsWith("/duplicates/resolve"),
      );
      expect(call).toBeTruthy();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({
        key: "episode:501",
        keep_file_id: keep.id,
        action: "delete_others",
        reviewed: true,
      });
      expect(call?.[1]?.headers).toMatchObject({
        "X-CSRF-Token": "fixture-csrf",
      });
    });
  });

  it("keeps every duplicate as an episode version without opening deletion review", async () => {
    const keep = duplicateFile("c".repeat(32), "mkv", 3000000000);
    const other = duplicateFile("d".repeat(32), "mp4", 1000000000);
    const group = {
      key: "episode:501",
      media_id: 1,
      series_title: "Hunter x Hunter",
      series_year: 2011,
      episode: {
        episode_id: 501,
        tmdb_id: 4629801,
        season: 2,
        number: 1,
        title: "A x Hard x Master",
      },
      files: [keep, other],
    };
    const fetch = setup((url, options) => {
      if (url.endsWith(`/library/imports/${scan.id}/duplicates`))
        return Response.json({ items: [group], truncated: false });
      if (url.endsWith("/duplicates/resolve") && options?.method === "POST")
        return Response.json({ queued: true, kept: 2 }, { status: 202 });
    }, "series");
    mount();
    const panel = await screen.findByRole("region", {
      name: "Duplicate episode files",
    });
    await userEvent.click(
      within(panel).getByRole("button", { name: "Keep all as versions" }),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await waitFor(() => {
      const call = fetch.mock.calls.find(([url]) =>
        url.endsWith("/duplicates/resolve"),
      );
      expect(call).toBeTruthy();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({
        key: "episode:501",
        keep_file_id: keep.id,
        action: "keep_versions",
        reviewed: true,
      });
    });
  });

  it("corrects only season and episode mapping without generic title search", async () => {
    const keep = duplicateFile("c".repeat(32), "mkv", 3000000000);
    const other = duplicateFile("d".repeat(32), "mp4", 1000000000);
    const current = {
      episode_id: 501,
      tmdb_id: 4629801,
      season: 2,
      number: 1,
      title: "A x Hard x Master",
    };
    const alternate = {
      episode_id: 502,
      tmdb_id: 4629802,
      season: 2,
      number: 2,
      title: "Strengthen x And x Threaten",
    };
    const mappedKeep = { ...keep, duplicate: true, episodes: [current] };
    const mappedOther = { ...other, duplicate: true, episodes: [current] };
    const group = {
      key: "episode:501",
      media_id: 1,
      series_title: "Hunter x Hunter",
      series_year: 2011,
      episode: current,
      files: [mappedKeep, mappedOther],
    };
    let corrected = false;
    const fetch = setup((url, options) => {
      if (url.includes(`/library/imports/${scan.id}?`))
        return Response.json({
          scan: { ...scan, kind: "series" },
          items: corrected ? [] : [mappedKeep],
          page: 1,
          total: corrected ? 0 : 1,
          limit: 50,
        });
      if (url.endsWith(`/library/imports/${scan.id}/duplicates`))
        return Response.json({
          items: [corrected ? { ...group, files: [mappedOther] } : group],
          truncated: false,
        });
      if (url.endsWith("/library/series/1"))
        return Response.json({
          ...movie,
          id: 1,
          kind: "series",
          title: "Hunter x Hunter",
          year: 2011,
          revision: 1,
          seasons: [
            { id: 2, number: 2, title: "Season 2", loaded_at: "saved" },
          ],
        });
      if (url.endsWith("/seasons/2"))
        return Response.json({
          season: { id: 2, number: 2, loaded_at: "saved" },
          revision: 1,
          episodes: [
            { id: 501, number: 1, title: current.title, available: false },
            { id: 502, number: 2, title: alternate.title, available: false },
          ],
        });
      if (url.endsWith("/register") && options?.method === "POST") {
        corrected = true;
        return Response.json({ queued: true }, { status: 202 });
      }
    }, "series");
    mount();
    const panel = await screen.findByRole("region", {
      name: "Duplicate episode files",
    });
    expect(
      screen.queryByRole("button", { name: "Review match" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Resolve duplicate above" }),
    ).toBeInTheDocument();
    await userEvent.click(
      within(panel).getByRole("radio", { name: /A x Hard x Master\.mkv/ }),
    );
    await userEvent.click(
      within(panel).getByRole("button", {
        name: "Correct season / episode",
      }),
    );
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).queryByRole("textbox", { name: "Match title search" }),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByRole("button", { name: "Search TV providers" }),
    ).not.toBeInTheDocument();
    const first = await within(dialog).findByRole("checkbox", {
      name: "E01 · A x Hard x Master",
    });
    expect(first).toBeChecked();
    await userEvent.click(
      within(dialog).getByRole("checkbox", {
        name: "E02 · Strengthen x And x Threaten",
      }),
    );
    await userEvent.click(first);
    await userEvent.click(
      within(dialog).getByRole("checkbox", {
        name: "I checked this file’s season and episode mapping.",
      }),
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Save episode mapping" }),
    );
    await waitFor(() => expect(corrected).toBe(true));
    const call = fetch.mock.calls.find(([url]) => url.endsWith("/register"));
    expect(JSON.parse(String(call?.[1]?.body))).toEqual({
      media_id: 1,
      episode_ids: [502],
      reviewed: true,
    });
    expect(
      fetch.mock.calls.some(([url]) =>
        String(url).includes("/library/imports/catalog"),
      ),
    ).toBe(false);
    expect(
      fetch.mock.calls.some(([url]) => String(url).includes("/providers/tmdb")),
    ).toBe(false);
    expect(
      await within(panel).findByText(
        "One file remains from this duplicate review",
      ),
    ).toBeInTheDocument();
    expect(
      within(panel).getByRole("button", { name: "Register remaining file" }),
    ).toBeInTheDocument();
  });

  it("resets a previous title query when another file opens in the same review", async () => {
    const fireForce: DiscoveredFile = {
      ...file,
      id: "e".repeat(32),
      path: "TV/Fire Force/Season 3/Fire Force - S03E01 - A new threat.mkv",
      full_path:
        "/media/TV/Fire Force/Season 3/Fire Force - S03E01 - A new threat.mkv",
      hint: "Fire Force",
    };
    const hunter: DiscoveredFile = {
      ...file,
      id: "f".repeat(32),
      path: "Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mkv",
      full_path:
        "/media/Anime/Hunter x Hunter (2011) [tmdb-46298]/Season 2/Hunter x Hunter - S02E63 - A x Hard x Master.mkv",
      hint: "Hunter x Hunter",
    };
    const fetch = vi.fn(async (url: string) => {
      if (url.includes("/library/imports/catalog?"))
        return Response.json({ items: [] });
      if (url.endsWith("/providers/tmdb"))
        return Response.json({ configured: true });
      return Response.json(
        { error: { message: "Unexpected fixture request" } },
        { status: 404 },
      );
    });
    vi.stubGlobal("fetch", fetch);
    const view = (reviewed: DiscoveredFile) => (
      <Theme>
        <Dialog.Root open>
          <Dialog.Content>
            <MatchReview
              file={reviewed}
              kind="series"
              busy={false}
              setBusy={() => undefined}
              done={() => undefined}
            />
          </Dialog.Content>
        </Dialog.Root>
      </Theme>
    );
    const { rerender } = render(view(fireForce));
    const input = await screen.findByRole("textbox", {
      name: "Match title search",
    });
    expect(input).toHaveValue("Fire Force");
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(([url]) =>
          String(url).includes("query=Fire%20Force"),
        ),
      ).toBe(true),
    );
    rerender(view(hunter));
    expect(input).toHaveValue("Hunter x Hunter");
    await waitFor(() => {
      const catalog = fetch.mock.calls.filter(([url]) =>
        String(url).includes("/library/imports/catalog?"),
      );
      expect(String(catalog.at(-1)?.[0])).toContain(
        "query=Hunter%20x%20Hunter",
      );
    });
    expect(
      fetch.mock.calls.some(([url]) =>
        String(url).includes("query=Fire%20Force"),
      ),
    ).toBe(true);
  });
});
