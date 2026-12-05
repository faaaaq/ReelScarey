import { act, render, screen, fireEvent } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { bulkSearchMessage, useBulkSearch } from "../pages/details/bulkSearch";

function Harness({ scope }: { scope?: string }) {
  const bulk = useBulkSearch();
  return (
    <div>
      <button
        type="button"
        onClick={() => void bulk.run(() => Promise.resolve(), scope)}
      >
        start
      </button>
      <p role="status">{bulkSearchMessage(bulk.state)}</p>
      <p data-testid="phase">{bulk.state.status}</p>
    </div>
  );
}

function stubIntervals() {
  const intervals: { ms: number; run: () => void }[] = [];
  vi.spyOn(window, "setInterval").mockImplementation(((
    handler: TimerHandler,
    timeout?: number,
  ) => {
    intervals.push({
      ms: Number(timeout),
      run: () => {
        if (typeof handler === "function") handler();
      },
    });
    return intervals.length;
  }) as typeof window.setInterval);
  return intervals;
}

type RunPhase = "none" | "running" | "completed" | "retrying";

function stubScheduler(state: { run: RunPhase; schedule: boolean }) {
  const fetch = vi.fn(async (url: string) => {
    if (url.endsWith("/automation/runs"))
      return Response.json({
        items:
          state.run === "none"
            ? []
            : [
                {
                  id: "run-1",
                  started_at: Math.floor(Date.now() / 1000),
                  finished_at:
                    state.run === "completed"
                      ? Math.floor(Date.now() / 1000) + 1
                      : 0,
                  state: state.run === "completed" ? "completed" : state.run,
                  message:
                    state.run === "completed"
                      ? "Search complete."
                      : state.run === "retrying"
                        ? "A provider or storage request failed. The search will retry with backoff."
                        : "Searching.",
                  mode: "download",
                  checked: state.run === "retrying" ? 0 : 40,
                  queued: state.run === "retrying" ? 0 : 5,
                  matched: state.run === "retrying" ? 0 : 5,
                },
              ],
      });
    if (url.endsWith("/automation"))
      return Response.json({
        mode: "download",
        state: state.schedule ? "running" : "scheduled",
        requested: state.schedule,
        focus_kind: state.schedule ? "movie" : "",
      });
    return Response.json(
      { error: { message: "Unexpected test request" } },
      { status: 404 },
    );
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

async function start(scope?: string) {
  const intervals = stubIntervals();
  render(<Harness scope={scope} />);
  // The run() call reads the newest run first, so the pre-start list is empty.
  fireEvent.click(screen.getByRole("button", { name: "start" }));
  await act(async () => {});
  return intervals.find((interval) => interval.ms === 2500)!;
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("bulk search polling", () => {
  it("keeps watching past the old cap while the schedule still serves the request", async () => {
    const state = { run: "none" as RunPhase, schedule: false };
    stubScheduler(state);
    const poll = await start("movie");
    state.run = "running";
    state.schedule = true;
    for (let attempt = 0; attempt < 45; attempt += 1) {
      await act(async () => poll.run());
    }
    // The old poller gave up after forty attempts; the server still reports
    // the focused pass as requested, so the page must keep watching.
    expect(screen.getByTestId("phase")).toHaveTextContent("running");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Searching… 40 checked, 5 queued.",
    );
    state.run = "completed";
    state.schedule = false;
    await act(async () => poll.run());
    expect(screen.getByTestId("phase")).toHaveTextContent("done");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Searched 40 items; found 5 matching releases and queued 5 downloads.",
    );
    expect(screen.getByRole("status")).not.toHaveTextContent("interrupted");
  });

  it("keeps watching while the request is queued but no run has started", async () => {
    const state = { run: "none" as RunPhase, schedule: false };
    stubScheduler(state);
    const poll = await start("movie");
    state.schedule = true;
    for (let attempt = 0; attempt < 45; attempt += 1) {
      await act(async () => poll.run());
    }
    expect(screen.getByTestId("phase")).toHaveTextContent("running");
    expect(screen.getByRole("status")).toHaveTextContent("Starting search…");
  });

  it("keeps watching while a run retries its provider requests", async () => {
    const state = { run: "none" as RunPhase, schedule: false };
    stubScheduler(state);
    const poll = await start("movie");
    state.run = "retrying";
    state.schedule = true;
    await act(async () => poll.run());
    expect(screen.getByTestId("phase")).toHaveTextContent("running");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Searching… 0 checked, 0 queued.",
    );
    state.run = "completed";
    state.schedule = false;
    await act(async () => poll.run());
    expect(screen.getByTestId("phase")).toHaveTextContent("done");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Searched 40 items; found 5 matching releases and queued 5 downloads.",
    );
  });

  it("reports the counts so far and says the search continues at the watch bound", async () => {
    const state = { run: "none" as RunPhase, schedule: false };
    stubScheduler(state);
    const poll = await start("movie");
    state.run = "running";
    state.schedule = true;
    for (let attempt = 0; attempt < 1205; attempt += 1) {
      await act(async () => poll.run());
    }
    expect(screen.getByTestId("phase")).toHaveTextContent("done");
    expect(screen.getByRole("status")).toHaveTextContent(
      "Still searching in the background; 40 items checked, 5 downloads queued so far.",
    );
    expect(screen.getByRole("status")).not.toHaveTextContent("interrupted");
  });
});
