import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { Pager } from "../ui/Pager";

describe("shared pager", () => {
  it("stays hidden at a single page", () => {
    render(<Pager page={1} pages={1} onPage={vi.fn()} />);
    expect(screen.queryByRole("navigation")).toBeNull();
  });

  it("renders even at a single page when a summary is given", () => {
    render(
      <Pager
        page={1}
        pages={1}
        onPage={vi.fn()}
        summary="2 registered files"
      />,
    );
    expect(screen.getByText("Page 1 of 1 · 2 registered files")).toBeVisible();
  });

  it("clamps a page beyond the last one and never emits out-of-range pages", async () => {
    const onPage = vi.fn();
    const user = userEvent.setup();
    render(<Pager page={9} pages={3} onPage={onPage} />);
    expect(screen.getByText("Page 3 of 3")).toBeVisible();
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Previous" }));
    expect(onPage).toHaveBeenLastCalledWith(2);
  });

  it("derives the page count from total and pageSize", () => {
    render(<Pager page={1} total={101} pageSize={50} onPage={vi.fn()} />);
    expect(screen.getByText("Page 1 of 3")).toBeVisible();
  });

  it("applies the label and page noun to accessible names", () => {
    render(
      <Pager
        page={1}
        pages={2}
        onPage={vi.fn()}
        label="Conversion queue"
        pageName="conversions page"
        summary="2 queued jobs"
      />,
    );
    expect(
      screen.getByRole("navigation", { name: "Conversion queue" }),
    ).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Previous conversions page" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Next conversions page" }),
    ).toBeEnabled();
    expect(screen.getByText("Page 1 of 2 · 2 queued jobs")).toBeVisible();
  });

  it("works from the keyboard and disables both buttons while pending", async () => {
    const onPage = vi.fn();
    const user = userEvent.setup();
    const { rerender } = render(<Pager page={2} pages={3} onPage={onPage} />);
    await user.tab();
    expect(screen.getByRole("button", { name: "Previous" })).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(onPage).toHaveBeenLastCalledWith(1);
    rerender(<Pager page={2} pages={3} onPage={onPage} disabled />);
    expect(screen.getByRole("button", { name: "Previous" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
  });
});
