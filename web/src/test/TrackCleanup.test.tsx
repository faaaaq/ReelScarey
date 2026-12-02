import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { describe, expect, it, vi } from "vitest";
import { TrackCleanup } from "../pages/TrackCleanup";

function mount(mediaID = 7) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: string) => {
      const url = new URL(input, "http://local");
      if (url.pathname.endsWith("/organization/active"))
        return Response.json({ active: false });
      return Response.json({});
    }),
  );
  render(
    <Theme>
      <TrackCleanup mediaID={mediaID} />
    </Theme>,
  );
}

describe("track cleanup", () => {
  // A title's detail page opens the cleanup dialog for that title, not for the
  // whole library, and it must offer subtitle, audio and combined scopes.
  it("offers subtitle, audio and combined cleanup for one title", async () => {
    mount();
    await userEvent.click(
      await screen.findByRole("button", { name: "Open track cleanup" }),
    );
    const dialog = screen.getByRole("dialog");
    expect(
      within(dialog).getByRole("combobox", { name: "Tracks" }),
    ).toHaveValue("other_tracks");
    for (const name of [
      "Subtitles and audio outside the configured languages",
      "All subtitles",
      "Subtitles outside configured languages",
      "Non-forced subtitles outside configured languages",
      "Audio outside the original and configured languages",
    ])
      expect(within(dialog).getByRole("option", { name })).toBeInTheDocument();
    expect(
      within(dialog).queryByRole("combobox", { name: "Library" }),
    ).not.toBeInTheDocument();
  });
});
