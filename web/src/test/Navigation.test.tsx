import type { ReactNode } from "react";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { Theme } from "@radix-ui/themes";
import { expect, it, vi } from "vitest";
import App from "../App";
import { activeChild, navigation, pageTitle, type Place } from "../navigation";
vi.mock("../auth", () => ({
  AuthGate: ({ children }: { children: ReactNode }) => children,
  useAuth: () => ({
    session: { role: "admin", username: "owner" },
    signOut: vi.fn(),
  }),
}));
vi.mock("../components/HistoryTray", () => ({ HistoryTray: () => null }));
vi.mock("../pages/Storage", () => ({ Storage: () => <h1>Storage</h1> }));
vi.mock("../pages/MetadataRefresh", () => ({
  MetadataRefresh: () => <h1>Metadata refresh</h1>,
}));
vi.mock("../pages/DownloadClients", () => ({
  DownloadClients: () => <h1>Download clients</h1>,
}));
vi.mock("../pages/Settings", () => ({
  Settings: () => <h1>Settings</h1>,
}));
it.each([
  ["/storage", "Storage"],
  ["/metadata-refresh", "Metadata refresh"],
  ["/download-clients", "Download clients"],
])(
  "names the existing %s page for browser and assistive technology",
  async (path, title) => {
    render(
      <Theme>
        <MemoryRouter initialEntries={[path]}>
          <App />
        </MemoryRouter>
      </Theme>,
    );
    await screen.findByRole("heading", { name: title });
    await waitFor(() => expect(document.title).toBe(`${title} · ReelScarey`));
  },
);
it.each([
  ["/settings/clients", "Primary connections"],
  ["/settings/backup-import", "Sonarr / Radarr import"],
  ["/music/player", "Music player"],
  ["/music/discover", "Music discover"],
  ["/music/server", "Music server"],
  ["/accounts", "Accounts"],
])("names the %s route for the browser tab", (path, title) => {
  expect(pageTitle(path)).toBe(title);
});
it("returns keyboard focus when navigation closes and focuses content after a route change", async () => {
  const user = userEvent.setup();
  render(
    <Theme>
      <MemoryRouter initialEntries={["/storage"]}>
        <App />
      </MemoryRouter>
    </Theme>,
  );
  await screen.findByRole("heading", { name: "Storage" });
  const toggle = screen.getByRole("button", { name: "Open navigation" });
  await user.click(toggle);
  const link = screen.getByRole("link", { name: "Settings" });
  link.focus();
  await user.keyboard("{Escape}");
  expect(toggle).toHaveFocus();
  expect(toggle).toHaveAttribute("aria-expanded", "false");
  await user.click(toggle);
  await user.click(link);
  await screen.findByRole("heading", { name: "Settings" });
  await waitFor(() => expect(screen.getByRole("main")).toHaveFocus());
  expect(toggle).toHaveAttribute("aria-expanded", "false");
});

it("names a saved job route", () => {
  expect(pageTitle("/jobs/42")).toBe("Job monitor");
});

const navigationPaths = Array.from(
  new Set(
    navigation
      .flatMap((item) => [
        item.to,
        ...(item.children ?? []).map((child) => child.to),
      ])
      .map((to) => to.split(/[?#]/, 1)[0]),
  ),
);

it.each(navigationPaths)("gives %s a real page title", (path) => {
  expect(pageTitle(path)).not.toBe("Page not found");
});

const settingsChildren =
  navigation.find((item) => item.to === "/settings")?.children ?? [];

it.each(
  settingsChildren.map((child) => [child.to.split(/[?#]/, 1)[0], child.label]),
)("activates exactly the %s settings child (%s)", (path, label) => {
  const place: Place = { pathname: path, search: "" };
  expect(activeChild(settingsChildren, place)?.label).toBe(label);
});

it("prefers the longest matching child for nested routes", () => {
  const systemChildren =
    navigation.find((item) => item.to === "/system")?.children ?? [];
  const insights: Place = { pathname: "/storage/insights", search: "" };
  expect(activeChild(systemChildren, insights)?.label).toBe("Storage insights");

  const activityChildren =
    navigation.find((item) => item.to === "/activity")?.children ?? [];
  const blacklist: Place = { pathname: "/releases/blacklist", search: "" };
  expect(activeChild(activityChildren, blacklist)?.label).toBe(
    "Release blacklist",
  );
});

it("ignores query strings and hashes when matching children", () => {
  const place: Place = { pathname: "/settings/general", search: "?from=nav" };
  expect(activeChild(settingsChildren, place)?.label).toBe("General");
  const childWithQuery = [
    { label: "General", to: "/settings/general?tab=1#top" },
  ];
  expect(activeChild(childWithQuery, place)?.label).toBe("General");
});

it("marks only the active child as current, not its parent section", async () => {
  render(
    <Theme>
      <MemoryRouter initialEntries={["/settings/general"]}>
        <App />
      </MemoryRouter>
    </Theme>,
  );
  await screen.findByRole("heading", { name: "Settings" });
  const nav = screen.getByRole("navigation", { name: "Main navigation" });
  const current = within(nav)
    .getAllByRole("link")
    .filter((link) => link.getAttribute("aria-current") === "page");
  expect(current).toHaveLength(1);
  expect(current[0]).toHaveTextContent("General");
  expect(screen.getByRole("link", { name: "Settings" })).not.toHaveAttribute(
    "aria-current",
  );
});
