import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { RouterProvider, createMemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { Settings } from "../pages/Settings";

const saved = {
  library_name: "My library",
  movie_folder: "Movies",
  series_folder: "TV",
  episode_naming: "standard",
  register_unverified_video: false,
  import_mode: "hardlink",
  nfo_export: false,
  artwork_export: false,
  revision: 1,
  updated_at: "2026-01-01T00:00:00Z",
};

function mockFetch() {
  const fetch = vi.fn(async (url: string, options?: RequestInit) => {
    if (url.endsWith("/settings") && !options?.method) {
      return Response.json(saved);
    }
    if (url.endsWith("/settings") && options?.method === "PUT") {
      return Response.json({
        ...saved,
        library_name: "Renamed library",
        revision: 2,
      });
    }
    if (url.endsWith("/system")) {
      return Response.json({
        name: "ReelScarey",
        version: "test",
        milestone: "test",
        database: "sqlite",
        schema_version: 1,
        uptime_seconds: 60,
        paths: {
          config: "/config",
          media: "/media",
          downloads: "/downloads",
        },
        capabilities: {},
      });
    }
    return Response.json(
      { error: { message: "Unexpected test request" } },
      { status: 404 },
    );
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

function mount() {
  render(
    <Theme>
      <RouterProvider
        router={createMemoryRouter(
          [{ path: "/settings/:section", element: <Settings /> }],
          { initialEntries: ["/settings/general"] },
        )}
      />
    </Theme>,
  );
}

describe("general settings page", () => {
  it("loads the saved values, tracks unsaved edits and saves them", async () => {
    const fetch = mockFetch();
    mount();

    expect(
      await screen.findByRole("heading", { name: "General" }),
    ).toBeVisible();
    const name = await screen.findByLabelText("Library name");
    expect(name).toHaveValue("My library");

    const save = screen.getByRole("button", { name: "Save Changes" });
    expect(save).toBeDisabled();

    await userEvent.clear(name);
    await userEvent.type(name, "Renamed library");
    expect(save).toBeEnabled();

    await userEvent.click(save);
    expect(await screen.findByText("Preferences saved.")).toBeVisible();
    await waitFor(() => expect(save).toBeDisabled());

    const put = fetch.mock.calls.find(
      ([, options]) => options?.method === "PUT",
    );
    expect(put).toBeTruthy();
    expect(JSON.parse(String(put?.[1]?.body))).toMatchObject({
      library_name: "Renamed library",
      movie_folder: "Movies",
      series_folder: "TV",
      revision: 1,
    });
  });
});
