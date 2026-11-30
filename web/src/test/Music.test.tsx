import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { MusicAlbumPage, MusicArtistPage } from "../pages/Music";
import { MusicLibrary } from "../pages/MusicLibrary";
import { MusicPlayerProvider } from "../musicPlayer";

function mockFetch(
  handler: (path: string, options?: RequestInit) => Response | undefined,
) {
  const fetch = vi.fn(async (url: string, options?: RequestInit) => {
    const path = new URL(url, "http://local").pathname;
    return (
      handler(path, options) ??
      Response.json({ items: [], page: 1, total: 0, limit: 48 })
    );
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

describe("music", () => {
  it("edits an artist in place and saves the chosen artwork", async () => {
    const user = userEvent.setup();
    let name = "Radiohead";
    let saved: Record<string, unknown> | undefined;
    mockFetch((path, options) => {
      if (path.endsWith("/music/artists")) {
        return Response.json({
          items: [
            { id: 1, name, type: "Group", status: "available", album_count: 1 },
          ],
          page: 1,
          total: 1,
          limit: 48,
        });
      }
      if (path.endsWith("/editor/artwork")) {
        return Response.json({
          items: [
            {
              title: "Radiohead alternate",
              url: "https://cdn-images.dzcdn.net/artist/alternate.jpg",
            },
          ],
        });
      }
      if (path.endsWith("/music/editor")) {
        if (options?.method === "PUT") {
          saved = JSON.parse(String(options.body));
          name = "Radiohead (UK)";
          return Response.json({});
        }
        return Response.json({
          items: [{ id: 1, fields: { name } }],
          revision: "artist-rev",
        });
      }
      return undefined;
    });
    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music"]}>
            <MusicLibrary />
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );
    await user.click(
      await screen.findByRole("button", { name: "Edit artist Radiohead" }),
    );
    const dialog = within(
      await screen.findByRole("dialog", { name: "Edit artist" }),
    );
    const input = await dialog.findByRole("textbox", { name: "Name" });
    await user.clear(input);
    await user.type(input, "Radiohead (UK)");
    await user.click(dialog.getByRole("button", { name: "Search artwork" }));
    await user.click(
      await dialog.findByRole("button", { name: "Radiohead alternate" }),
    );
    await user.click(dialog.getByRole("button", { name: "Save changes" }));
    expect(
      await screen.findByRole("link", { name: "Open Radiohead (UK)" }),
    ).toBeVisible();
    expect(saved).toMatchObject({
      kind: "artists",
      ids: [1],
      revision: "artist-rev",
      fields: { name: "Radiohead (UK)" },
      artwork: { url: "https://cdn-images.dzcdn.net/artist/alternate.jpg" },
    });
  });

  it("batch edits only checked fields and explicitly selected track IDs", async () => {
    const user = userEvent.setup();
    let saved: Record<string, unknown> | undefined;
    const tracks = ["First", "Second", "Third"].map((title, index) => ({
      id: index + 1,
      title,
      artist_name: "Artist",
      album_title: "Album",
      album_id: 90,
      disc: 1,
      number: index + 1,
      duration_ms: 1000,
    }));
    mockFetch((path, options) => {
      if (path.endsWith("/music/tracks")) {
        return Response.json({ items: tracks, page: 1, limit: 100, total: 3 });
      }
      if (path.endsWith("/music/editor")) {
        if (options?.method === "PUT") {
          saved = JSON.parse(String(options.body));
          return Response.json({});
        }
        return Response.json({
          items: tracks.slice(0, 2).map(({ id, title }) => ({
            id,
            fields: { title, genre: id === 1 ? "Rock" : "Pop" },
          })),
          revision: "track-rev",
        });
      }
      return undefined;
    });
    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music?view=tracks"]}>
            <MusicLibrary />
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );
    await screen.findByRole("button", { name: "Edit track First" });
    await user.click(screen.getByRole("button", { name: "Select" }));
    await user.click(screen.getByRole("checkbox", { name: "Select First" }));
    await user.click(screen.getByRole("checkbox", { name: "Select Second" }));
    await user.click(screen.getByRole("button", { name: "Edit selected" }));
    const dialog = within(
      await screen.findByRole("dialog", { name: "Edit 2 tracks" }),
    );
    const genre = await dialog.findByRole("textbox", { name: "Genre" });
    expect(genre).toBeDisabled();
    expect(genre).toHaveAttribute("placeholder", "Mixed values");
    await user.click(dialog.getByRole("checkbox", { name: "Change genre" }));
    await user.type(genre, "Jazz");
    await user.click(dialog.getByRole("button", { name: "Save changes" }));
    await waitFor(() =>
      expect(saved).toMatchObject({
        kind: "tracks",
        ids: [1, 2],
        revision: "track-rev",
        fields: { genre: "Jazz" },
      }),
    );
    expect(saved?.fields).toEqual({ genre: "Jazz" });
  });

  it("renders the unified music library views", async () => {
    mockFetch((path) => {
      if (path === "/api/v1/library/music/albums") {
        return Response.json({
          items: [
            {
              id: 2,
              artist_id: 1,
              artist_name: "Radiohead",
              title: "OK Computer",
              year: 1997,
              primary_type: "Album",
              secondary_types: [],
              track_count: 12,
              status: "available",
              cover_url: "",
            },
          ],
          page: 1,
          total: 1,
          limit: 48,
        });
      }
      if (path === "/api/v1/library/music/artists") {
        return Response.json({
          items: [
            {
              id: 1,
              name: "Radiohead",
              type: "Group",
              country: "GB",
              status: "available",
              monitored: true,
              album_count: 1,
            },
          ],
          page: 1,
          total: 1,
          limit: 48,
        });
      }
      if (path === "/api/v1/library/music/tracks") {
        return Response.json({
          items: [
            {
              id: 3,
              album_id: 2,
              artist_name: "Radiohead",
              disc: 1,
              number: 1,
              title: "Airbag",
              duration_ms: 284000,
              album_title: "OK Computer",
              album_year: 1997,
              cover_url: "",
              file_id: 9,
            },
          ],
          page: 1,
          total: 1,
          limit: 100,
        });
      }
      if (path === "/api/v1/library/music/acquisitions") {
        return Response.json({ items: [], page: 1, total: 0, limit: 20 });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music"]}>
            <MusicLibrary />
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    // The library opens on the artist list, like the movie library.
    expect(
      await screen.findByRole("link", { name: "Open Radiohead" }),
    ).toHaveAttribute("href", "/music/artists/1");
    async function checkSelection(target: HTMLElement, name: string) {
      await userEvent.click(screen.getByRole("button", { name: "Select" }));
      expect(
        screen.queryByRole("button", { name: /Delete selected/ }),
      ).not.toBeInTheDocument();
      await userEvent.click(target);
      expect(
        screen.getByRole("checkbox", { name: `Select ${name}` }),
      ).toBeChecked();
      expect(
        screen.getByRole("button", { name: "Delete selected (1)" }),
      ).toBeEnabled();
      const row = target.closest("li") ?? target.closest("tr");
      expect(row).not.toBeNull();
      await userEvent.click(row!);
      expect(
        screen.getByRole("checkbox", { name: `Select ${name}` }),
      ).not.toBeChecked();
      expect(
        screen.queryByRole("button", { name: /Delete selected/ }),
      ).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole("button", { name: "Select" }));
    }
    await checkSelection(
      screen.getByRole("link", { name: "Open Radiohead" }),
      "Radiohead",
    );
    await userEvent.click(screen.getByRole("button", { name: "Albums" }));
    expect(
      (await screen.findAllByRole("link", { name: "OK Computer" }))[0],
    ).toHaveAttribute("href", "/music/albums/2");
    await checkSelection(
      screen.getByRole("link", { name: "Open OK Computer" }),
      "OK Computer",
    );
    await userEvent.click(screen.getByRole("button", { name: "Tracks" }));
    expect(
      await screen.findByRole("table", { name: "Music tracks" }),
    ).toBeVisible();
    expect(screen.getByText("Airbag")).toBeVisible();
    await checkSelection(
      screen.getByRole("link", { name: "OK Computer" }),
      "Airbag",
    );
    await userEvent.click(screen.getByRole("button", { name: "Artists" }));
    expect(
      await screen.findByRole("link", { name: "Open Radiohead" }),
    ).toHaveAttribute("href", "/music/artists/1");
  });

  it("adds an artist from MusicBrainz search", async () => {
    const fetch = mockFetch((path, options) => {
      if (path === "/api/v1/library/music/artists" && !options?.method) {
        return Response.json({ items: [], page: 1, total: 0, limit: 48 });
      }
      if (path === "/api/v1/metadata/music/artists") {
        return Response.json({
          items: [
            {
              musicbrainz_id: "mbid",
              name: "Radiohead",
              type: "Group",
              country: "GB",
              in_library: false,
              album_count: 0,
              status: "missing",
            },
          ],
          page: 1,
          total_pages: 1,
          total_results: 1,
        });
      }
      if (
        path === "/api/v1/library/music/artists" &&
        options?.method === "POST"
      ) {
        return Response.json(
          { item: { id: 1, name: "Radiohead" }, created: true },
          { status: 201 },
        );
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music?view=artists"]}>
            <MusicLibrary />
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    expect(await screen.findByRole("heading", { name: "Music" })).toBeVisible();
    expect(screen.getByText("No artists yet")).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Library Import" }),
    ).toHaveAttribute("href", "/music/import");
    expect(
      screen.getByRole("link", { name: "Import existing music" }),
    ).toHaveAttribute("href", "/music/import");
    await userEvent.click(
      screen.getAllByRole("button", { name: "Add artist" })[0],
    );
    await userEvent.type(screen.getByLabelText("Artist name"), "radiohead");
    await userEvent.click(screen.getByRole("button", { name: /Search/ }));
    expect(await screen.findByText("Radiohead")).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "Add" }));
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(
          ([url, options]) =>
            new URL(url, "http://local").pathname ===
              "/api/v1/library/music/artists" && options?.method === "POST",
        ),
      ).toBe(true),
    );
  });

  it("renders saved artists as tiles", async () => {
    mockFetch((path) => {
      if (path === "/api/v1/library/music/artists") {
        return Response.json({
          items: [
            {
              id: 1,
              name: "Radiohead",
              type: "Group",
              country: "GB",
              status: "available",
              monitored: true,
              album_count: 3,
            },
            {
              id: 2,
              name: "(hed) p.e.",
              type: "Group",
              country: "US",
              status: "available",
              monitored: true,
              album_count: 1,
            },
          ],
          page: 1,
          total: 2,
          limit: 48,
        });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music?view=artists"]}>
            <MusicLibrary />
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    expect(
      await screen.findByRole("link", { name: "Open Radiohead" }),
    ).toHaveAttribute("href", "/music/artists/1");
    expect(screen.getByRole("list", { name: "Music artists" })).toBeVisible();
    expect(screen.getByText("3 albums")).toBeVisible();
    // Symbol-leading names sort first server-side, so the rail leads with "#".
    const jump = screen.getByRole("navigation", {
      name: "Jump to artist letter",
    });
    expect(
      within(jump)
        .getAllByRole("button")
        .map((button) => button.textContent),
    ).toEqual(["#", "R"]);
    expect(screen.getByRole("heading", { name: "#", level: 2 })).toBeVisible();
  });

  it("renders an artist's albums and top tracks", async () => {
    mockFetch((path) => {
      if (path === "/api/v1/library/music/artists/1") {
        return Response.json({
          artist: {
            id: 1,
            name: "Radiohead",
            type: "Group",
            country: "GB",
            status: "missing",
            album_count: 1,
          },
          albums: [
            {
              id: 2,
              title: "OK Computer",
              year: 1997,
              primary_type: "Album",
              secondary_types: [],
              track_count: 12,
              status: "available",
              cover_url: "",
            },
            {
              id: 6,
              title: "Street Spirit",
              primary_type: "Single",
              status: "available",
            },
            {
              id: 7,
              title: "In Rainbows",
              primary_type: "Album",
              status: "missing",
            },
          ],
        });
      }
      if (path === "/api/v1/library/music/artists/1/discography") {
        return Response.json({
          source: "Deezer",
          message: "",
          items: [
            {
              provider_id: "deezer-album-1",
              title: "OK Computer",
              artist: "Radiohead",
              year: 1997,
              cover_url: "",
              track_count: 12,
              in_library: false,
              album_id: 2,
              status: "Album",
            },
          ],
        });
      }
      if (path === "/api/v1/library/music/artists/1/top-tracks") {
        return Response.json({
          source: "Deezer",
          message: "",
          items: [
            {
              provider_id: "deezer-1",
              title: "Airbag",
              artist: "Radiohead",
              album: "OK Computer",
              cover_url: "",
              duration_ms: 284000,
              in_library: false,
              file_id: null,
              album_id: null,
              track_id: null,
            },
          ],
        });
      }
      if (path === "/api/v1/library/music/artists/1/tracks") {
        return Response.json({
          items: [
            {
              id: 3,
              album_id: 2,
              disc: 1,
              number: 1,
              title: "Airbag",
              duration_ms: 284000,
              album_title: "OK Computer",
              album_year: 1997,
              cover_url: "",
              file_id: 9,
            },
          ],
          page: 1,
          total: 20,
          limit: 15,
        });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music/artists/1"]}>
            <Routes>
              <Route path="/music/artists/:id" element={<MusicArtistPage />} />
            </Routes>
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    const albumLinks = await screen.findAllByRole("link", {
      name: "OK Computer",
    });
    expect(albumLinks[0]).toHaveAttribute("href", "/music/albums/2");
    expect(screen.queryByRole("link", { name: "In Rainbows" })).toBeNull();
    expect(screen.getByText("Singles (1)")).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "Show all albums" }),
    );
    expect(
      await screen.findByRole("link", { name: "In Rainbows" }),
    ).toBeVisible();
    expect(screen.getByRole("heading", { name: "Radiohead" })).toBeVisible();
    expect(
      await screen.findByRole("table", { name: "Top tracks" }),
    ).toBeVisible();
    expect(screen.getByText("Airbag")).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Search and download Airbag" }),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: /All library tracks/ }),
    );
    expect(
      await screen.findByRole("table", { name: "All tracks" }),
    ).toBeVisible();
  });

  it("renders album tracks with durations", async () => {
    mockFetch((path) => {
      if (path === "/api/v1/library/music/albums/2") {
        return Response.json({
          album: {
            id: 2,
            artist_id: 1,
            artist_name: "Radiohead",
            title: "OK Computer",
            year: 1997,
            primary_type: "Album",
            track_count: 1,
            status: "missing",
          },
          tracks: [
            {
              disc: 1,
              number: 1,
              title: "Airbag",
              duration_ms: 284000,
              file_id: 9,
              bitrate: 320000,
              size_bytes: 7340032,
              format: "flac",
              relative_path: "Music\\Radiohead\\OK Computer\\01 Airbag.flac",
            },
          ],
        });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music/albums/2"]}>
            <Routes>
              <Route path="/music/albums/:id" element={<MusicAlbumPage />} />
            </Routes>
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    expect(
      await screen.findByRole("table", { name: "Music tracks" }),
    ).toBeVisible();
    expect(screen.getByText("Airbag")).toBeVisible();
    expect(screen.getByText("4:44")).toBeVisible();
    expect(screen.getByRole("button", { name: "Play Airbag" })).toBeVisible();
    expect(screen.getByRole("columnheader", { name: "Bitrate" })).toBeVisible();
    expect(screen.getByText("320 kbps")).toBeVisible();
    expect(screen.getByText("7.0 MiB")).toBeVisible();
    expect(screen.getByText("FLAC")).toBeVisible();
    expect(screen.queryByText("01 Airbag.flac")).toBeNull();
    await userEvent.click(
      screen.getByRole("checkbox", { name: "Show filenames" }),
    );
    expect(
      screen.getByRole("columnheader", { name: "Filename" }),
    ).toBeVisible();
    expect(screen.getByText("01 Airbag.flac")).toBeVisible();
    await userEvent.click(
      screen.getByRole("checkbox", { name: "Show filenames" }),
    );
    expect(screen.queryByText("01 Airbag.flac")).toBeNull();
  });

  it("corrects a mistaken album year through the reviewed edit plan", async () => {
    const fetch = mockFetch((path, options) => {
      if (path === "/api/v1/library/music/albums/2") {
        return Response.json({
          album: {
            id: 2,
            artist_id: 1,
            artist_name: "XG",
            title: "DEPENDS",
            year: 6666,
            primary_type: "Album",
            track_count: 1,
            status: "available",
          },
          tracks: [
            {
              disc: 1,
              number: 1,
              title: "S.A.D.",
              duration_ms: 202000,
              file_id: 9,
            },
          ],
        });
      }
      if (
        path === "/api/v1/library/music/edits/preview" &&
        options?.method === "POST"
      ) {
        const body = JSON.parse(String(options.body));
        expect(body.album_id).toBe(2);
        expect(body.year).toBe(2022);
        return Response.json({
          files: [
            {
              music_file_id: 9,
              source_path: "Music/XG/DEPENDS/01 S.A.D..flac",
              destination_path: "Music/XG/DEPENDS/01 S.A.D..flac",
              action: "retag",
              tags: {},
            },
          ],
          plan_hash: "abc123",
        });
      }
      if (
        path === "/api/v1/library/music/edits/apply" &&
        options?.method === "POST"
      ) {
        const body = JSON.parse(String(options.body));
        expect(body.plan_hash).toBe("abc123");
        expect(body.reviewed).toBe(true);
        return Response.json({
          id: 7,
          state: "completed",
          file_count: 1,
          error: "",
          created_at: 0,
          updated_at: 0,
        });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music/albums/2"]}>
            <Routes>
              <Route path="/music/albums/:id" element={<MusicAlbumPage />} />
            </Routes>
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    await screen.findByRole("table", { name: "Music tracks" });
    await userEvent.click(screen.getByRole("button", { name: "Fix metadata" }));
    const year = await screen.findByRole("textbox", { name: "Album year" });
    await userEvent.clear(year);
    await userEvent.type(year, "2022");
    await userEvent.click(
      screen.getByRole("button", { name: "Preview changes" }),
    );

    await screen.findByRole("table", {
      name: "Planned metadata corrections",
    });
    await userEvent.click(
      screen.getByRole("button", { name: /Apply to 1 file/ }),
    );

    await screen.findByText("Updated 1 file.");
    const calls = fetch.mock.calls.map(([url]) => String(url));
    expect(calls.some((url) => url.includes("/edits/preview"))).toBe(true);
    expect(calls.some((url) => url.includes("/edits/apply"))).toBe(true);
  });

  it("searches releases and imports a completed folder", async () => {
    const fetch = mockFetch((path, options) => {
      if (path === "/api/v1/library/music/albums/2" && !options?.method) {
        return Response.json({
          album: {
            id: 2,
            artist_id: 1,
            artist_name: "Radiohead",
            title: "OK Computer",
            year: 1997,
            primary_type: "Album",
            track_count: 1,
            status: "missing",
          },
          tracks: [
            { disc: 1, number: 1, title: "Airbag", duration_ms: 284000 },
          ],
        });
      }
      if (
        path === "/api/v1/library/music/albums/2/releases" &&
        options?.method === "POST"
      ) {
        return Response.json({
          items: [
            {
              id: "release-1",
              protocol: "torrent",
              indexer_id: "fixture",
              indexer_name: "Fixture",
              freeleech: false,
              title: "Radiohead - OK Computer (1997) [FLAC]",
              size: 300000000,
              seeders: 12,
              peers: 2,
              published: "",
              info_url: "https://tracker.example/details/1",
              parsed_artist: "Radiohead",
              parsed_album: "OK Computer",
              year: 1997,
              format: "FLAC",
              bitrate: 0,
              lossless: true,
            },
          ],
        });
      }
      if (
        path === "/api/v1/library/music/albums/2/import" &&
        options?.method === "POST"
      ) {
        return Response.json(
          {
            id: 1,
            album_id: 2,
            root: "Music",
            source_path: "Album",
            state: "running",
            file_count: 1,
            imported_count: 0,
            error: "",
            created_at: 1,
            updated_at: 1,
          },
          { status: 202 },
        );
      }
      if (path === "/api/v1/library/music/imports/1" && !options?.method) {
        return Response.json({
          id: 1,
          album_id: 2,
          root: "Music",
          source_path: "Album",
          state: "completed",
          file_count: 1,
          imported_count: 1,
          error: "",
          created_at: 1,
          updated_at: 1,
          files: [
            {
              id: 1,
              source_path: "Album/01.flac",
              track_id: 1,
              destination_path: "Music/Radiohead/OK Computer/01 Airbag.flac",
              state: "imported",
              error: "",
            },
          ],
        });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music/albums/2"]}>
            <Routes>
              <Route path="/music/albums/:id" element={<MusicAlbumPage />} />
            </Routes>
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    expect(
      await screen.findByRole("table", { name: "Music tracks" }),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "Find releases" }),
    );
    await userEvent.click(screen.getByRole("button", { name: /Search/ }));
    expect(
      await screen.findByRole("table", { name: "Music release results" }),
    ).toBeVisible();
    expect(
      screen.getByText("Radiohead - OK Computer (1997) [FLAC]"),
    ).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await userEvent.click(
      screen.getByRole("button", { name: "Import folder" }),
    );
    await userEvent.type(screen.getByLabelText("Completed folder"), "Album");
    await userEvent.click(screen.getByRole("button", { name: "Import" }));
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(
          ([url, options]) =>
            new URL(url, "http://local").pathname ===
              "/api/v1/library/music/albums/2/import" &&
            options?.method === "POST",
        ),
      ).toBe(true),
    );
    expect(
      await screen.findByText("Music/Radiohead/OK Computer/01 Airbag.flac"),
    ).toBeVisible();
  });

  it("shows album download progress in the popup and on the page", async () => {
    const fetch = mockFetch((path, options) => {
      if (path === "/api/v1/library/music/albums/2" && !options?.method) {
        return Response.json({
          album: {
            id: 2,
            artist_id: 1,
            artist_name: "Radiohead",
            title: "OK Computer",
            year: 1997,
            primary_type: "Album",
            track_count: 2,
            status: "missing",
          },
          tracks: [
            { disc: 1, number: 1, title: "Airbag", duration_ms: 284000 },
            {
              disc: 1,
              number: 2,
              title: "Paranoid Android",
              duration_ms: 383000,
            },
          ],
        });
      }
      if (
        path === "/api/v1/library/music/albums/2/acquire" &&
        options?.method === "POST"
      ) {
        return Response.json(
          {
            id: 77,
            source_url: "",
            source_kind: "album",
            title: "OK Computer",
            root: "Music",
            format: "source",
            state: "queued",
            track_count: 2,
            completed_count: 0,
            error: "",
            created_at: 1,
            updated_at: 1,
          },
          { status: 202 },
        );
      }
      if (
        path === "/api/v1/library/music/acquisitions/77" &&
        !options?.method
      ) {
        return Response.json({
          id: 77,
          source_url: "",
          source_kind: "album",
          title: "OK Computer",
          root: "Music",
          format: "source",
          state: "running",
          track_count: 2,
          completed_count: 1,
          error: "",
          created_at: 1,
          updated_at: 2,
          tracks: [
            {
              id: 1,
              job_id: 77,
              position: 0,
              title: "Airbag",
              artist: "Radiohead",
              album: "OK Computer",
              album_artist: "Radiohead",
              year: 1997,
              track_number: 1,
              disc_number: 1,
              duration_ms: 284000,
              cover_url: "",
              source_url: "",
              search_query: "Radiohead Airbag",
              state: "completed",
              error: "",
              music_file_id: 5,
              import_job_id: null,
            },
            {
              id: 2,
              job_id: 77,
              position: 1,
              title: "Paranoid Android",
              artist: "Radiohead",
              album: "OK Computer",
              album_artist: "Radiohead",
              year: 1997,
              track_number: 2,
              disc_number: 1,
              duration_ms: 383000,
              cover_url: "",
              source_url: "",
              search_query: "Radiohead Paranoid Android",
              state: "downloading",
              error: "",
              music_file_id: null,
              import_job_id: null,
            },
          ],
        });
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music/albums/2"]}>
            <Routes>
              <Route path="/music/albums/:id" element={<MusicAlbumPage />} />
            </Routes>
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    expect(
      await screen.findByRole("table", { name: "Music tracks" }),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "Download album" }),
    );

    const dialog = await screen.findByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Download album" }),
    );
    expect(
      fetch.mock.calls.some(
        ([url, options]) =>
          new URL(url, "http://local").pathname ===
            "/api/v1/library/music/albums/2/acquire" &&
          options?.method === "POST",
      ),
    ).toBe(true);

    // The popup confirms the match and shows live progress.
    expect(await within(dialog).findByText("Matching queued")).toBeVisible();
    expect(within(dialog).getByText("1/2 tracks completed")).toBeVisible();
    expect(
      within(dialog).getByText(/Downloading 2 of 2 . Paranoid Android/),
    ).toBeVisible();
    expect(
      within(dialog).getByRole("progressbar", {
        name: "Album download progress",
      }),
    ).toHaveAttribute("aria-valuenow", "50");

    // Closing the popup keeps the progress on the page.
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      screen.getByRole("heading", { name: /Album download/ }),
    ).toBeVisible();
    expect(screen.getByText("1/2 tracks completed")).toBeVisible();
    expect(
      screen.getByText(/Downloading 2 of 2 . Paranoid Android/),
    ).toBeVisible();
  });

  it("saves the album download profile override and rebases on conflict", async () => {
    let prefReads = 0;
    const fetch = mockFetch((path, options) => {
      if (path === "/api/v1/library/music/albums/2" && !options?.method) {
        return Response.json({
          album: {
            id: 2,
            artist_id: 1,
            artist_name: "Radiohead",
            title: "OK Computer",
            year: 1997,
            primary_type: "Album",
            track_count: 1,
            status: "available",
          },
          tracks: [
            {
              disc: 1,
              number: 1,
              title: "Airbag",
              duration_ms: 284000,
              file_id: 9,
            },
          ],
        });
      }
      if (path === "/api/v1/library/music/profiles") {
        return Response.json([
          {
            id: 1,
            name: "Original",
            key: "original",
            codec: "original",
            bitrate_kbps: 0,
            vbr: false,
            require_lossless: false,
            keep_original: false,
          },
          {
            id: 2,
            name: "MP3 compatible",
            key: "mp3-compatible",
            codec: "mp3",
            bitrate_kbps: 192,
            vbr: false,
            require_lossless: false,
            keep_original: false,
          },
        ]);
      }
      if (
        path === "/api/v1/library/music/albums/2/preferences" &&
        !options?.method
      ) {
        prefReads += 1;
        return Response.json({
          preferences: {
            allow_lossless: true,
            min_bitrate: 0,
            preferred_formats: ["FLAC"],
            download_profile: "",
            streaming_quality: "high",
            original_retention: "delete",
            fallback_policy: "skip",
            transcoding_enabled: true,
            cache_limit_mb: 512,
            max_conversions: 2,
            revision: 5,
          },
          inherited: prefReads === 1,
          revision: 2,
        });
      }
      if (
        path === "/api/v1/library/music/albums/2/preferences" &&
        options?.method === "PUT"
      ) {
        return Response.json(
          {
            error: {
              message: "These music settings changed after they were loaded.",
              code: "music_revision_conflict",
            },
          },
          { status: 409 },
        );
      }
      return undefined;
    });

    render(
      <Theme>
        <MusicPlayerProvider>
          <MemoryRouter initialEntries={["/music/albums/2"]}>
            <Routes>
              <Route path="/music/albums/:id" element={<MusicAlbumPage />} />
            </Routes>
          </MemoryRouter>
        </MusicPlayerProvider>
      </Theme>,
    );

    expect(
      await screen.findByText("Inheriting the global music preferences."),
    ).toBeVisible();
    const profile = screen.getByLabelText(
      "Album download profile",
    ) as HTMLSelectElement;
    await userEvent.selectOptions(profile, "mp3-compatible");
    await userEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      const bodies = fetch.mock.calls
        .filter(
          ([url, options]) =>
            String(new URL(url, "http://local").pathname) ===
              "/api/v1/library/music/albums/2/preferences" &&
            options?.method === "PUT",
        )
        .map(([, options]) => JSON.parse(String(options?.body)));
      expect(bodies.length).toBe(1);
      // The chosen override is sent while every field managed on the Music
      // settings page is forwarded unchanged, and the fence uses the
      // album-level revision.
      expect(bodies[0]).toMatchObject({
        download_profile: "mp3-compatible",
        streaming_quality: "high",
        original_retention: "delete",
        fallback_policy: "skip",
        transcoding_enabled: true,
        revision: 2,
      });
    });
    expect(
      await screen.findByText(/The saved preferences have been reloaded/),
    ).toBeVisible();
    // The form rebased from the server instead of keeping the edit.
    await waitFor(() => expect(profile.value).toBe(""));
  });
});
