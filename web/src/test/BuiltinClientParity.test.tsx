import { render, screen } from "@testing-library/react";
import { Theme } from "@radix-ui/themes";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { DownloadClients, type Builtin } from "../pages/DownloadClients";
import { SystemChecks } from "../pages/System";

const base: Builtin = {
  present: true,
  enabled: true,
  state: "running",
  revision: 1,
  peer_port: 6881,
  active_jobs: 0,
  name: "Built-in qBittorrent",
};

function stubFetch(builtin: Builtin) {
  const fetch = vi.fn(async (url: string) => {
    if (url.endsWith("/download-clients/builtin")) {
      return Response.json(builtin);
    }
    if (url.endsWith("/download-clients")) {
      return Response.json({
        items: [],
        defaults: { torrent: "", usenet: "", revision: 1 },
      });
    }
    if (url.endsWith("/system/checks")) {
      return Response.json({ report: null, recovery_pending: false });
    }
    if (url.endsWith("/system")) {
      return Response.json({
        version: "test",
        database: "sqlite",
        schema_version: 1,
        uptime_seconds: 1,
        paths: {
          config: "/config",
          media: "/media",
          downloads: "/downloads",
        },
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

const cases: { name: string; overrides: Partial<Builtin>; label: string }[] = [
  {
    name: "the client is absent",
    overrides: { present: false, enabled: false, state: "stopped" },
    label: "Not available in this installation",
  },
  {
    name: "the daemon failed with a message",
    overrides: {
      present: true,
      enabled: true,
      state: "failed",
      message: "The daemon crashed.",
    },
    label: "Needs attention",
  },
  { name: "the daemon is running", overrides: {}, label: "Running" },
];

describe("built-in client status parity", () => {
  it.each(cases)(
    "agrees on both pages when $name",
    async ({ overrides, label }) => {
      stubFetch({ ...base, ...overrides });

      const clients = render(
        <Theme>
          <MemoryRouter>
            <DownloadClients />
          </MemoryRouter>
        </Theme>,
      );
      expect(await screen.findByText(label)).toBeVisible();
      clients.unmount();

      render(
        <Theme>
          <MemoryRouter initialEntries={["/system"]}>
            <SystemChecks />
          </MemoryRouter>
        </Theme>,
      );
      expect(await screen.findByText(label)).toBeVisible();
    },
  );
});
