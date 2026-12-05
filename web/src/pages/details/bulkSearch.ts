import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../../api";

export type RunSummary = {
  id: string;
  started_at: number;
  finished_at: number;
  state: string;
  message: string;
  mode: string;
  checked: number;
  queued: number;
  /** Targets where an eligible release was found, queued or saved for review. */
  matched: number;
};

/** The search schedule, as the server reports whether a request is pending. */
type ScheduleSummary = {
  mode?: string;
  requested?: boolean;
  focus_kind?: string;
  state?: string;
  message?: string;
};

export type BulkSearchState =
  | { status: "idle" }
  | {
      status: "running";
      started: number;
      /** A scheduler run has been observed for this request. */
      active?: boolean;
      /** An earlier run still holds the scheduler; this request is queued. */
      waiting?: boolean;
      checked?: number;
      queued?: number;
      message?: string;
    }
  | {
      status: "done";
      mode: string;
      checked: number;
      queued: number;
      matched: number;
      /** The server keeps searching after the page stopped watching. */
      continues: boolean;
      message: string;
    }
  | { status: "error"; message: string };

/** How often the page asks the scheduler what it is doing. */
const POLL_MS = 2500;
/**
 * A focused pass crosses fenced batches and can run for a long time, so the
 * page keeps watching generously. The bound only exists so a wedged schedule
 * cannot poll forever; reaching it never means the search stopped.
 */
const MAX_POLLS = 1200;
/** Repeated unreadable responses are reported instead of retried forever. */
const READ_FAILURES = 40;

/**
 * Requests a scoped search (one title or a whole media kind) and follows the
 * scheduled runs it produces, so the page can say plainly what happened.
 * Download mode counts queued downloads; search-only mode counts reviewed
 * candidates.
 */
export function useBulkSearch() {
  const [state, setState] = useState<BulkSearchState>({ status: "idle" });
  const started = useRef(0);
  const baseline = useRef<string | null>(null);
  const attempts = useRef(0);
  const failures = useRef(0);
  const scope = useRef<string | undefined>(undefined);

  const run = useCallback(
    async (request: () => Promise<unknown>, requestScope?: string) => {
      if (state.status === "running") return;
      scope.current = requestScope;
      setState({ status: "running", started: Date.now() });
      started.current = Math.floor(Date.now() / 1000);
      attempts.current = 0;
      failures.current = 0;
      try {
        // Remember which run was newest so only the new one is summarised.
        const runs = await api<{ items: RunSummary[] }>(
          "/automation/runs",
        ).catch(() => ({ items: [] as RunSummary[] }));
        baseline.current = runs.items[0]?.id ?? null;
        await request();
      } catch (error) {
        setState({
          status: "error",
          message:
            error instanceof Error
              ? error.message
              : "The search could not be started.",
        });
      }
    },
    [state.status],
  );

  useEffect(() => {
    if (state.status !== "running") return;
    let cancelled = false;
    const poll = async () => {
      try {
        // The runs list reports what each batch did; the schedule is the
        // server's own answer to whether the request is still being served.
        const [response, schedule] = await Promise.all([
          api<{ items: RunSummary[] }>("/automation/runs"),
          api<ScheduleSummary>("/automation").catch(() => null),
        ]);
        if (cancelled) return;
        failures.current = 0;
        const runs = response.items ?? [];
        const fresh = runs.filter(
          (run) =>
            run.id !== baseline.current &&
            run.started_at >= started.current - 2,
        );
        const activeRun = fresh.find(
          (run) =>
            run.state === "running" ||
            run.state === "scheduled" ||
            run.state === "retrying",
        );
        const checked = fresh.reduce((total, run) => total + run.checked, 0);
        const queued = fresh.reduce((total, run) => total + run.queued, 0);
        const matched = fresh.reduce(
          (total, run) => total + (run.matched ?? 0),
          0,
        );
        // A bulk request stays requested across every fenced batch, so it is
        // the definitive sign that the server has not finished yet.
        const pending =
          !!schedule?.requested &&
          (!scope.current || schedule.focus_kind === scope.current);
        const busy = runs.find(
          (run) =>
            run.id === baseline.current &&
            (run.state === "running" ||
              run.state === "scheduled" ||
              run.state === "retrying"),
        );
        const watching = !!activeRun || pending || (!fresh.length && !!busy);
        if (!watching) {
          if (fresh.length) {
            const newest = fresh[0];
            setState({
              status: "done",
              mode: newest.mode,
              checked,
              queued,
              matched,
              continues: false,
              message: newest.message,
            });
            return;
          }
          if (attempts.current >= 40) {
            setState({
              status: "error",
              message:
                "The search has not started yet. It runs when the scheduler is free; check Automation for progress.",
            });
            return;
          }
          attempts.current += 1;
          return;
        }
        if (attempts.current >= MAX_POLLS) {
          // The page stops watching, not the search. Report what it saw.
          setState({
            status: "done",
            mode:
              activeRun?.mode ?? fresh[0]?.mode ?? schedule?.mode ?? "search",
            checked,
            queued,
            matched,
            continues: true,
            message: activeRun?.message ?? fresh[0]?.message ?? "",
          });
          return;
        }
        attempts.current += 1;
        if (activeRun) {
          // The scheduler does not expose a total; report its live counters
          // instead of inventing a percentage.
          setState({
            status: "running",
            started: started.current,
            active: true,
            checked,
            queued,
            message: activeRun.message ?? "",
          });
        } else if (pending) {
          // The request is queued or continues between batches. Its totals so
          // far stay visible instead of resetting to "starting".
          setState({
            status: "running",
            started: started.current,
            ...(fresh.length ? { active: true, checked, queued } : {}),
          });
        } else {
          // A search already owns the scheduler. Say so instead of looking
          // stuck until the worker can pick up this request.
          setState({
            status: "running",
            started: started.current,
            waiting: true,
          });
        }
      } catch (error) {
        failures.current += 1;
        if (failures.current >= READ_FAILURES) {
          setState({
            status: "error",
            message:
              error instanceof Error
                ? error.message
                : "The search status could not be read. Check Automation for progress.",
          });
        }
      }
    };
    const timer = window.setInterval(() => void poll(), POLL_MS);
    void poll();
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [state.status]);

  return { state, run, reset: () => setState({ status: "idle" }) };
}

export function bulkSearchMessage(state: BulkSearchState): string {
  if (state.status === "running")
    return state.waiting
      ? "Waiting for the current search to finish…"
      : state.active
        ? `Searching… ${state.checked ?? 0} checked, ${state.queued ?? 0} queued.`
        : "Starting search…";
  if (state.status === "error") return state.message;
  if (state.status !== "done") return "";
  const items = `${state.checked} item${state.checked === 1 ? "" : "s"}`;
  const found = `${state.matched} matching release${state.matched === 1 ? "" : "s"}`;
  const downloads = `${state.queued} download${state.queued === 1 ? "" : "s"}`;
  if (state.continues)
    // Only the page stopped watching: the scheduler keeps its request.
    return `Still searching in the background; ${items} checked, ${downloads} queued so far.`;
  if (state.checked === 0) {
    const message = state.message.trim();
    return `No items needed a search. ${message ? `${message} ` : ""}This usually means the run is waiting for an indexer or download client; open Automation for details.`;
  }
  if (state.mode === "download") {
    if (state.matched === 0)
      return `Searched ${items}; no matching releases were found.`;
    if (state.queued === 0)
      return `Searched ${items}; found ${found}, but queued no downloads. Open Automation for details.`;
    return `Searched ${items}; found ${found} and queued ${downloads}.`;
  }
  if (state.matched === 0)
    return `Searched ${items}; no matching releases were found.`;
  return `Searched ${items}; found ${found}, saved for review in Automation.`;
}
