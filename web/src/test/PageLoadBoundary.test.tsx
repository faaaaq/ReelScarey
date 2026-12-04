import { lazy, Suspense, type ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Link,
  MemoryRouter,
  Route,
  Routes,
  useLocation,
} from "react-router-dom";
import { expect, it, vi } from "vitest";
import {
  PageErrorBoundary,
  PageLoadBoundary,
} from "../components/PageLoadBoundary";

it("offers recovery when a page chunk from an older deployment cannot load", async () => {
  const log = vi.spyOn(console, "error").mockImplementation(() => {});
  const Page = lazy(() =>
    Promise.reject(new Error("Old chunk no longer exists")),
  );
  render(
    <PageLoadBoundary>
      <Suspense fallback={<p>Loading page</p>}>
        <Page />
      </Suspense>
    </PageLoadBoundary>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "This page could not be loaded",
  );
  expect(
    screen.getByRole("button", { name: "Reload application" }),
  ).toBeVisible();
  log.mockRestore();
});

it("keeps navigation visible and retries only the throwing page", async () => {
  const log = vi.spyOn(console, "error").mockImplementation(() => {});
  const user = userEvent.setup();
  let shouldThrow = true;
  function FlakyPage() {
    if (shouldThrow) throw new Error("page render failed");
    return <p>Recovered page</p>;
  }
  render(
    <div>
      <nav>Navigation stays here</nav>
      <PageErrorBoundary>
        <FlakyPage />
      </PageErrorBoundary>
    </div>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "This page could not be displayed",
  );
  expect(screen.getByText("Navigation stays here")).toBeVisible();

  shouldThrow = false;
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText("Recovered page")).toBeVisible();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  log.mockRestore();
});

it("offers a full reload for a rejected lazy chunk that cannot be retried", async () => {
  const log = vi.spyOn(console, "error").mockImplementation(() => {});
  const Page = lazy(() =>
    Promise.reject(new Error("Failed to fetch dynamically imported module")),
  );
  render(
    <PageErrorBoundary>
      <Suspense fallback={<p>Loading page</p>}>
        <Page />
      </Suspense>
    </PageErrorBoundary>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "This page could not be loaded",
  );
  expect(
    screen.getByRole("button", { name: "Reload application" }),
  ).toBeVisible();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  log.mockRestore();
});

it("clears a failed page when the route changes", async () => {
  const log = vi.spyOn(console, "error").mockImplementation(() => {});
  const user = userEvent.setup();
  function BrokenPage(): ReactNode {
    throw new Error("page render failed");
  }
  function Harness() {
    const location = useLocation();
    return (
      <div>
        <nav>
          <Link to="/ok">Go to OK</Link>
        </nav>
        <PageErrorBoundary key={location.pathname}>
          <Routes>
            <Route path="/boom" element={<BrokenPage />} />
            <Route path="/ok" element={<p>Fine page</p>} />
          </Routes>
        </PageErrorBoundary>
      </div>
    );
  }
  render(
    <MemoryRouter initialEntries={["/boom"]}>
      <Harness />
    </MemoryRouter>,
  );
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "This page could not be displayed",
  );
  await user.click(screen.getByRole("link", { name: "Go to OK" }));
  expect(await screen.findByText("Fine page")).toBeVisible();
  expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  log.mockRestore();
});
