import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Theme } from "@radix-ui/themes";
import { describe, expect, it, vi } from "vitest";
import { TargetPicker } from "../pages/youtube/TargetPicker";
import type { LibraryPage, TVSeasonDetails, TVSeries } from "../api";
import type { Collection, Resource } from "../pages/youtube/types";

const emptyResource = <T,>(): Resource<T> => ({
  error: "",
  loading: false,
  reload: vi.fn(),
});

function Harness({ total, limit }: { total: number; limit: number }) {
  const [page, setPage] = useState(1);
  const [media, setMedia] = useState("");
  const library: Resource<LibraryPage> = {
    ...emptyResource<LibraryPage>(),
    data: {
      items: [],
      page,
      total,
      limit,
      collection_total: total,
    },
  };
  return (
    <Theme>
      <TargetPicker
        kind="movie"
        setKind={vi.fn()}
        busy={false}
        collections={emptyResource<{ items: Collection[] }>()}
        collection=""
        setCollection={vi.fn()}
        createCollection={vi.fn()}
        collectionTitle=""
        setCollectionTitle={vi.fn()}
        query="alien"
        setQuery={vi.fn()}
        searched="alien"
        setSearched={vi.fn()}
        page={page}
        setPage={setPage}
        library={library}
        media={media}
        setMedia={setMedia}
        show={emptyResource<TVSeries>()}
        season=""
        setSeason={vi.fn()}
        episodes={emptyResource<TVSeasonDetails>()}
        episode=""
        setEpisode={vi.fn()}
      />
    </Theme>
  );
}

describe("YouTube target picker paging", () => {
  it("pages through the library and keeps the previous More label", async () => {
    const user = userEvent.setup();
    render(<Harness total={75} limit={50} />);
    expect(screen.getByText("Page 1 of 2")).toBeVisible();
    const more = screen.getByRole("button", { name: "More" });
    await user.click(more);
    expect(await screen.findByText("Page 2 of 2")).toBeVisible();
    expect(screen.getByRole("button", { name: "More" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Previous" }));
    expect(await screen.findByText("Page 1 of 2")).toBeVisible();
  });

  it("hides the page controls when the library fits on one page", () => {
    render(<Harness total={10} limit={50} />);
    expect(
      screen.queryByRole("navigation", { name: "Library title pages" }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "More" })).toBeNull();
  });
});
