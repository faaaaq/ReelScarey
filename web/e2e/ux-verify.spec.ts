import { expect, test } from "@playwright/test";
import { mkdirSync } from "node:fs";
import path from "node:path";
import { ServerFixture, login } from "./helpers/server";

/**
 * Visual verification for the UI/UX modernization phases 1-2: skeletons on a
 * slow response, the retained-content navigation, and the toast host.
 *
 * Screenshots go to a dated folder of their own so the 2026-11-19 audit
 * evidence is never overwritten.
 */
const OUT = path.resolve("..", "audit", "ux-verify-2026-12-01");
mkdirSync(path.join(OUT, "screenshots"), { recursive: true });
const shot = (name: string) => path.join(OUT, "screenshots", `${name}.png`);

let server: ServerFixture;

test.beforeAll(async () => {
  server = await ServerFixture.create("ux-verify");
  await server.start();
  await server.setupAdmin();
  await server.seedMovies([
    { kind: "movie", tmdb_id: 603, title: "The Matrix", year: 1999 },
    { kind: "movie", tmdb_id: 604, title: "The Matrix Reloaded", year: 2003 },
    {
      kind: "movie",
      tmdb_id: 605,
      title: "The Matrix Revolutions",
      year: 2003,
    },
    { kind: "movie", tmdb_id: 155, title: "The Dark Knight", year: 2008 },
    { kind: "movie", tmdb_id: 27205, title: "Inception", year: 2010 },
    { kind: "movie", tmdb_id: 157336, title: "Interstellar", year: 2014 },
    { kind: "movie", tmdb_id: 680, title: "Pulp Fiction", year: 1994 },
    { kind: "movie", tmdb_id: 13, title: "Forrest Gump", year: 1994 },
    { kind: "movie", tmdb_id: 550, title: "Fight Club", year: 1999 },
    { kind: "movie", tmdb_id: 238, title: "The Godfather", year: 1972 },
    { kind: "movie", tmdb_id: 424, title: "Schindler's List", year: 1993 },
    { kind: "movie", tmdb_id: 129, title: "Spirited Away", year: 2001 },
    { kind: "series", tmdb_id: 1399, title: "Test TV series", year: 2011 },
  ]);
});

test.afterAll(async () => {
  await server?.dispose();
});

test("captures skeletons, retained navigation and a toast", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await login(page, server);

  // 1. Poster-grid skeleton: hold the library response open long enough to
  //    photograph the placeholder instead of the loaded grid.
  let release: (() => void) | undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/v1/library**", async (route) => {
    await gate;
    await route.continue();
  });
  await page.goto(server.url("/movies"));
  await page.waitForTimeout(600);
  await page.screenshot({ path: shot("01-library-skeleton-1440") });
  release?.();
  // Wait for the real data before unrouting: removing the route while its
  // handler is still awaiting the gate makes route.continue() throw.
  await expect(page.getByText("The Matrix", { exact: true })).toBeVisible({
    timeout: 20000,
  });
  await page.unroute("**/api/v1/library**");
  await page.screenshot({ path: shot("02-library-loaded-1440") });

  // 2. Retained navigation: leaving and returning to the library paints the
  //    cached grid immediately rather than blanking to a spinner.
  await page.getByRole("link", { name: "Activity" }).first().click();
  await page.waitForTimeout(400);
  await page.goBack();
  await page.waitForTimeout(150);
  await page.screenshot({ path: shot("03-library-retained-back-1440") });

  // 3. Detail skeleton.
  let releaseDetail: (() => void) | undefined;
  const detailGate = new Promise<void>((resolve) => {
    releaseDetail = resolve;
  });
  await page.route("**/api/v1/library/items/**", async (route) => {
    await detailGate;
    await route.continue();
  });
  await page.getByRole("link", { name: "The Matrix", exact: true }).click();
  await page.waitForTimeout(600);
  await page.screenshot({ path: shot("04-detail-skeleton-1440") });
  releaseDetail?.();
  await page.waitForTimeout(1200);
  await page.unroute("**/api/v1/library/items/**");
  await page.screenshot({ path: shot("05-detail-loaded-1440") });

  // 4. Toast: the series maintenance action closes its dialog on success, so
  //    the result has to reach the toast host.
  await page.goto(server.url("/series"));
  await expect(page.getByText("Test TV series")).toBeVisible({
    timeout: 20000,
  });
  await page
    .getByRole("button", { name: "Monitor all future episodes" })
    .click();
  await page
    .getByRole("button", { name: "Monitor future episodes", exact: true })
    .click();
  await expect(page.getByRole("region", { name: "Notifications" })).toBeVisible(
    { timeout: 20000 },
  );
  // Let the 160ms entrance animation finish so the capture shows the settled
  // toast rather than a half-faded frame.
  await page.waitForTimeout(400);
  await page.screenshot({ path: shot("06-toast-success-1440") });

  // 5. Mobile toast placement.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.waitForTimeout(300);
  await page.screenshot({ path: shot("07-toast-success-390") });
});

test("no toolbar action is clipped at any width", async ({ page }) => {
  await login(page, server);
  const widths = [1440, 1024, 768, 390];
  const routes = ["/movies", "/series", "/music"];

  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    for (const route of routes) {
      await page.goto(server.url(route));
      await page.waitForTimeout(500);
      const clipped = await page.evaluate(() => {
        const toolbar = document.querySelector(".rs-toolbar");
        if (!toolbar) return [];
        const box = toolbar.getBoundingClientRect();
        return Array.from(
          toolbar.querySelectorAll<HTMLElement>(
            ".rs-toolbar-button, .rs-toolbar-separator",
          ),
        )
          .filter((node) => {
            const rect = node.getBoundingClientRect();
            if (rect.width === 0) return false;
            // A control is clipped when it extends past the toolbar's own
            // right edge or past the viewport.
            return (
              rect.right > box.right + 1 ||
              rect.right > window.innerWidth + 1 ||
              rect.left < box.left - 1
            );
          })
          .map((node) => ({
            label:
              node.getAttribute("aria-label") ??
              node.textContent?.trim().slice(0, 40) ??
              "?",
            right: Math.round(node.getBoundingClientRect().right),
            limit: Math.round(box.right),
          }));
      });
      expect(
        clipped,
        `${route} at ${width}px clips ${JSON.stringify(clipped)}`,
      ).toEqual([]);
      await page.screenshot({
        path: shot(`toolbar-${route.replace(/\//g, "") || "root"}-${width}`),
      });
    }
  }
});

test("music sub-navigation stays one row on narrow screens", async ({
  page,
}) => {
  await login(page, server);
  for (const width of [1440, 768, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(server.url("/music"));
    await page.waitForTimeout(500);
    const rows = await page.evaluate(() => {
      const nav = document.querySelector(".mus-subnav");
      if (!nav) return -1;
      const tops = new Set(
        Array.from(nav.querySelectorAll<HTMLElement>(".mus-subnav-link")).map(
          (node) => Math.round(node.getBoundingClientRect().top),
        ),
      );
      return tops.size;
    });
    expect(rows, `/music sub-nav at ${width}px spans ${rows} rows`).toBe(1);
    await page.screenshot({ path: shot(`subnav-music-${width}`) });
  }
});

test("phone toolbar stays one row and keeps accessible names", async ({
  page,
}) => {
  await login(page, server);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(server.url("/music"));
  await page.waitForTimeout(500);

  const rows = await page.evaluate(() => {
    const toolbar = document.querySelector(".rs-toolbar");
    if (!toolbar) return -1;
    const tops = new Set(
      Array.from(
        toolbar.querySelectorAll<HTMLElement>(".rs-toolbar-button"),
      ).map((node) => Math.round(node.getBoundingClientRect().top)),
    );
    return tops.size;
  });
  expect(rows, `toolbar spans ${rows} rows at 390px`).toBe(1);

  // Clipping the label must not strip the accessible name.
  const names = await page.evaluate(() =>
    Array.from(
      document.querySelectorAll<HTMLElement>(".rs-toolbar .rs-toolbar-button"),
    ).map((node) => (node.textContent ?? "").trim()),
  );
  expect(names.filter((name) => name.length === 0)).toEqual([]);

  await page.screenshot({ path: shot("toolbar-music-390-icononly") });
});

test("sidebar collapses, persists, and lists recents", async ({ page }) => {
  await login(page, server);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(server.url("/movies"));
  await page.waitForTimeout(600);

  const sidebar = page.locator("#main-navigation");
  const width = () =>
    sidebar.evaluate((node) => node.getBoundingClientRect().width);
  // 210px content box; the global border-box reset keeps padding inside it.
  const expanded = Math.round(await width());
  expect(expanded).toBe(210);

  await page.getByRole("button", { name: "Collapse navigation" }).click();
  await page.waitForTimeout(250);
  const collapsedWidth = Math.round(await width());
  expect(collapsedWidth).toBe(64);
  expect(collapsedWidth).toBeLessThan(expanded);
  await page.screenshot({ path: shot("sidebar-collapsed-1440") });

  // The label must stay in the accessibility tree when the rail collapses.
  const label = await page.evaluate(() => {
    const link = document.querySelector<HTMLElement>(
      "#main-navigation .rs-nav-link",
    );
    return (link?.textContent ?? "").trim();
  });
  expect(label.length).toBeGreaterThan(0);

  // Persisted across a reload.
  await page.reload();
  await page.waitForTimeout(600);
  expect(Math.round(await width())).toBe(64);

  await page.getByRole("button", { name: "Expand navigation" }).click();
  await page.waitForTimeout(250);
  expect(Math.round(await width())).toBe(210);

  // Recents: visit two destinations, then confirm they are listed.
  await page.goto(server.url("/series"));
  await page.waitForTimeout(500);
  await page.goto(server.url("/activity"));
  await page.waitForTimeout(500);
  const recents = await page.evaluate(() =>
    Array.from(
      document.querySelectorAll("#main-navigation .rs-nav-recents a"),
    ).map((node) => (node.textContent ?? "").trim()),
  );
  expect(recents).toContain("TV Shows");
  expect(recents.length).toBeGreaterThan(0);
  await page.screenshot({ path: shot("sidebar-recents-1440") });
});

test("breadcrumbs show the section trail in the toolbar", async ({ page }) => {
  await login(page, server);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(server.url("/music/settings"));
  await page.waitForTimeout(600);

  const trail = await page.evaluate(() =>
    Array.from(document.querySelectorAll(".rs-crumbs li")).map((node) =>
      (node.textContent ?? "").trim(),
    ),
  );
  expect(trail).toEqual(["Music", "Music settings"]);
  await page.screenshot({ path: shot("breadcrumbs-music-settings-1440") });

  // A top-level page has no trail, so the toolbar keeps its single row.
  await page.goto(server.url("/movies"));
  await page.waitForTimeout(500);
  const none = await page.locator(".rs-crumbs").count();
  expect(none).toBe(0);
});

test("limited shell renders the shared header", async ({ page }) => {
  // A requester-only account gets the limited shell, which used to hand-roll
  // its own header with inline styles.
  const created = await server.api("/accounts", "POST", {
    username: "e2erequester",
    password: "e2e-only-password-456",
    requests: true,
  });
  expect(created.status).toBe(201);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(server.url("/"));
  await page.getByLabel("Username").fill("e2erequester");
  await page.getByLabel("Password").fill("e2e-only-password-456");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.waitForTimeout(1500);

  // One header, built by the shared component, with the short nav slot.
  expect(await page.locator("header.rs-header").count()).toBe(1);
  expect(await page.locator(".rs-header-nav").count()).toBe(1);
  expect(
    await page.locator(".rs-header-nav .rs-nav-link").count(),
  ).toBeGreaterThan(0);
  // No inline layout styles survive on the header or main.
  const inline = await page.evaluate(() => {
    const nodes = Array.from(
      document.querySelectorAll<HTMLElement>("header.rs-header, main.rs-main"),
    );
    return nodes.filter((node) => node.getAttribute("style")).length;
  });
  expect(inline).toBe(0);
  await page.screenshot({ path: shot("limited-shell-header-1440") });
});

test("no page scrolls horizontally on a phone", async ({ page }) => {
  await login(page, server);
  const routes = ["/", "/movies", "/series", "/music", "/activity", "/wanted"];
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 844 });
    for (const route of routes) {
      await page.goto(server.url(route));
      await page.waitForTimeout(600);
      const geometry = await page.evaluate(() => ({
        viewport: window.innerWidth,
        document: document.documentElement.scrollWidth,
      }));
      expect(
        geometry.document,
        `${route} at ${width}px overflows: document ${geometry.document} > viewport ${geometry.viewport}`,
      ).toBeLessThanOrEqual(geometry.viewport);
    }
  }
});

test("movie actions menu does not overflow a narrow phone", async ({
  page,
}) => {
  await login(page, server);
  for (const width of [320, 390, 768]) {
    await page.setViewportSize({ width, height: 844 });
    await page.goto(server.url("/movies/1"));
    await page.getByRole("button", { name: "Actions", exact: true }).click();
    await page.waitForTimeout(400);
    const geometry = await page.evaluate(() => {
      const button = Array.from(document.querySelectorAll("button")).find(
        (node) => node.textContent?.includes("Delete movie"),
      );
      const box = button?.getBoundingClientRect();
      // Name the widest offenders so a failure is actionable. Anything inside
      // a scrolling table wrap is already clipped and cannot widen the page.
      const wide = Array.from(document.querySelectorAll<HTMLElement>("*"))
        .filter((node) => !node.closest(".rs-table-wrap"))
        .map((node) => ({
          tag: node.tagName.toLowerCase(),
          cls: (node.className || "").toString().slice(0, 60),
          right: Math.round(node.getBoundingClientRect().right),
        }))
        .filter((entry) => entry.right > window.innerWidth + 1)
        .sort((a, b) => b.right - a.right)
        .slice(0, 8);
      const buttons = Array.from(
        document.querySelectorAll<HTMLElement>(".rs-toolbar-button"),
      ).map((node) => {
        const style = getComputedStyle(node);
        const parent = node.parentElement!;
        const pstyle = getComputedStyle(parent);
        return {
          label: (node.textContent ?? "").trim().slice(0, 18),
          w: Math.round(node.getBoundingClientRect().width),
          right: Math.round(node.getBoundingClientRect().right),
          flex: style.flex,
          minW: style.minWidth,
          parentCls: (parent.className || "").toString().slice(0, 30),
          parentW: Math.round(parent.getBoundingClientRect().width),
          parentFlex: pstyle.flex,
          parentMinW: pstyle.minWidth,
        };
      });
      // Walk up from the table so the first non-clipping ancestor is named.
      const table = document.querySelector<HTMLElement>(".rs-table");
      const chain: string[] = [];
      for (
        let node = table;
        node && chain.length < 8;
        node = node.parentElement
      ) {
        const style = getComputedStyle(node);
        chain.push(
          `${node.tagName.toLowerCase()}.${(node.className || "").toString().slice(0, 30)} w=${Math.round(node.getBoundingClientRect().width)} ox=${style.overflowX} mw=${style.maxWidth} disp=${style.display}`,
        );
      }
      return {
        viewport: window.innerWidth,
        document: document.documentElement.scrollWidth,
        deleteRight: box ? Math.round(box.right) : null,
        fullyVisible: !!box && box.x >= 0 && box.right <= window.innerWidth,
        wide,
        chain,
        buttons,
      };
    });
    expect(
      geometry.document,
      `actions at ${width}px: document ${geometry.document} > viewport ${geometry.viewport}; widest ${JSON.stringify(geometry.wide)}; buttons ${JSON.stringify(geometry.buttons)}`,
    ).toBeLessThanOrEqual(geometry.viewport);
    expect(
      geometry.fullyVisible,
      `Delete movie at ${width}px ends at ${geometry.deleteRight}`,
    ).toBe(true);
  }
});
