import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { FolderInput, Plus } from "lucide-react";
import { describe, expect, it } from "vitest";
import { PageToolbar, ToolbarButton, ToolbarSection } from "../ui";

describe("page toolbar labels", () => {
  it("keeps the full accessible name when a short label is supplied", () => {
    render(
      <MemoryRouter>
        <PageToolbar label="Test actions">
          <ToolbarSection>
            <ToolbarButton
              icon={Plus}
              label="Search All Monitored"
              shortLabel="Search"
            />
            <ToolbarButton
              icon={FolderInput}
              label="Library Import"
              shortLabel="Import"
              to="/import"
            />
          </ToolbarSection>
        </PageToolbar>
      </MemoryRouter>,
    );
    expect(
      screen.getByRole("button", { name: "Search All Monitored" }),
    ).toBeVisible();
    // The anchor gets a real accessible name, not only a tooltip title.
    const link = screen.getByRole("link", { name: "Library Import" });
    expect(link).toHaveAttribute("aria-label", "Library Import");
    expect(link).not.toHaveAttribute("title");
  });

  it("keeps the full label when no short label is supplied", () => {
    render(
      <MemoryRouter>
        <PageToolbar label="Test actions">
          <ToolbarSection>
            <ToolbarButton icon={Plus} label="Add New" />
          </ToolbarSection>
        </PageToolbar>
      </MemoryRouter>,
    );
    expect(screen.getByRole("button", { name: "Add New" })).toBeVisible();
  });
});
