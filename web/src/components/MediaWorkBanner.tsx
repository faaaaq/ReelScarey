import { BatchProgress, type WorkProgress } from "./BatchProgress";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Button } from "@radix-ui/themes";
import {
  ChevronDown,
  ChevronUp,
  Loader2,
  Pause,
  Play,
  Square,
} from "lucide-react";
import { api } from "../api";
import { ConfirmDialog } from "../ui";
import { useLiveResource } from "../useLiveResource";

export type ActivePlan = {
  progress?: WorkProgress;
  disabled?: number;
  action?: string;
  mode?: string;
  id: string;
  state: string;
  kind: string;
  message?: string;
  processed: number;
  total: number;
  changed: number;
  skipped: number;
  skip_attempts?: number;
  recovered?: number;
  dropped: number;
  // The server decides whether the owner can stop this plan while it runs.
  stoppable?: boolean;
};

export type TitleQueueFile = {
  file_id: number;
  media_id: number;
  title: string;
  year?: number;
  kind?: string;
  relative_path: string;
  next_attempt: number;
  retry: boolean;
};

export type TitleQueue = {
  paused: boolean;
  pending: number;
  active_plan_id?: string;
  active_title?: string;
  active_path?: string;
  files?: TitleQueueFile[];
  message?: string;
};

type ActiveResponse = {
  active: boolean;
  plan?: ActivePlan;
  plans?: ActivePlan[];
  title_queue?: TitleQueue;
};

/** The job the popup links to. With several concurrent jobs the queue's own
 * active plan wins, then the first running job, then the first queued one. */
export function pickPlan(plans: ActivePlan[], queue?: TitleQueue) {
  const active = queue?.active_plan_id;
  const running = plans.filter((plan) => plan.state === "running");
  return (
    running.find((plan) => plan.id === active) ??
    running[0] ??
    plans.find((plan) => plan.id === active) ??
    plans[0]
  );
}

const labels: Record<string, string> = {
  track_cleanup: "Removing media tracks",
  deletion: "Deleting library files",
  replacement: "Replacing a library file",
  folder_move: "Moving a library folder",
  organization: "A library organization job",
};

export function activePlanLabel(kind: string) {
  return labels[kind] ?? "Working on the library";
}

export function activePlanDetail(plan: ActivePlan) {
  if (plan.kind === "track_cleanup") {
    const count =
      plan.action === "disable" ? (plan.disabled ?? 0) : plan.dropped;
    return `${plan.processed} of ${plan.total} videos · ${count} track${
      count === 1 ? "" : "s"
    } ${plan.action === "disable" ? "hidden" : "removed"} · ${plan.skipped} unresolved skip${plan.skipped === 1 ? "" : "s"}${plan.recovered ? ` · ${plan.recovered} recovered` : ""}`;
  }
  return plan.state === "queued" ? "Waiting to start" : "In progress";
}

/** A queued plan can always return to review; a running job the server marks
 * stoppable (track cleanup, permanent deletion) stops safely between files. */
export function activePlanStoppable(plan: ActivePlan) {
  return (
    plan.stoppable ?? (plan.state === "queued" || plan.kind === "track_cleanup")
  );
}

export function titleQueueSummary(queue: TitleQueue) {
  const items = `${queue.pending} title update${queue.pending === 1 ? "" : "s"}`;
  return queue.paused ? `${items} waiting · queue paused` : `${items} waiting`;
}

/** The collapsed pill names the work itself when it can: the rewrite in
 * progress, or the single file still waiting. Several pending files keep the
 * count so the pill stays short. */
export function titleQueueLabel(queue: TitleQueue) {
  if (queue.active_title) return `Rewriting ${queue.active_title}`;
  if (queue.pending === 1 && queue.files?.length === 1)
    return `Title update for ${queue.files[0].title} waiting`;
  return titleQueueSummary(queue);
}

/** The destination and label for the banner link when no saved plan is shown.
 * A claimed title update has its own live monitor; otherwise the organization
 * jobs view carries the live queue status. */
export function queueLink(queue: TitleQueue) {
  return queue.active_plan_id
    ? {
        to: `/jobs/${encodeURIComponent(queue.active_plan_id)}`,
        label: "View job",
      }
    : { to: "/organization?view=jobs", label: "Open organization" };
}

const expandedKey = "rs-work-banner-expanded";

function readExpanded() {
  try {
    return sessionStorage.getItem(expandedKey) === "1";
  } catch {
    return false;
  }
}

function storeExpanded(expanded: boolean) {
  try {
    sessionStorage.setItem(expandedKey, expanded ? "1" : "0");
  } catch {
    // Ignore unavailable session storage; the banner still toggles in memory.
  }
}

/**
 * Persistent media-work indicator. The organization worker runs every
 * non-conflicting reviewed plan at once and holds the media read gate while it
 * works, so every page shows what is running and how far along it is. The link
 * opens the live monitor for the job this indicator describes. The automatic
 * title queue is shown here too: it can be paused (stops claiming new files) or
 * stopped outright (drops the pending work without changing any media). The
 * state lives in the saved plan and the durable queue, so navigation and
 * reloads never lose it. Transient polling failures stay silent, like the other
 * cross-page badges.
 *
 * The indicator collapses to a single-line pill by default so it does not cover
 * page controls; the owner's choice is remembered for the browser session and
 * an error always expands it so the message is visible.
 */
export function MediaWorkBanner() {
  const active = useLiveResource<ActiveResponse>("/organization/active", 2000);
  const [stopping, setStopping] = useState("");
  const [queueBusy, setQueueBusy] = useState(false);
  const [error, setError] = useState("");
  const [expanded, setExpanded] = useState(readExpanded);
  const data = active.data;
  const plans = data?.plans ?? (data?.plan ? [data.plan] : []);
  const queue = data?.title_queue;
  const plan = pickPlan(plans, queue);
  useEffect(() => {
    if (error) setExpanded(true);
  }, [error]);
  if (!data || (!plan && !queue?.pending && !queue?.paused)) return null;

  // A queue with work is only worth a control when it is not just the file the
  // worker is already rewriting right now.
  const showQueue = !!queue && (queue.pending > 0 || queue.paused);
  const label = plan
    ? plan.kind === "track_cleanup" && plan.action === "disable"
      ? "Hiding media tracks"
      : activePlanLabel(plan.kind)
    : "";
  const detail = plan ? activePlanDetail(plan) : "";
  const stoppable = !!plan && activePlanStoppable(plan);
  const link = plan
    ? {
        to: `/jobs/${encodeURIComponent(plan.id)}`,
        label:
          plans.length > 1 ? `View job (${plans.length} running)` : "View job",
      }
    : queue
      ? queueLink(queue)
      : { to: "/organization?view=jobs", label: "Open organization" };

  function toggleExpanded() {
    const next = !expanded;
    setExpanded(next);
    storeExpanded(next);
  }

  async function run(action: () => Promise<unknown>) {
    setQueueBusy(true);
    setError("");
    try {
      await action();
      active.reload();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "The action could not be completed.",
      );
    } finally {
      setQueueBusy(false);
    }
  }

  async function stop(plan: ActivePlan) {
    setStopping(plan.id);
    setError("");
    try {
      await api(`/organization/plans/${plan.id}/cancel`, {
        method: "POST",
        body: "{}",
      });
      active.reload();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "The job could not be stopped.",
      );
    } finally {
      setStopping("");
    }
  }

  return (
    <aside
      className={expanded ? "rs-work-banner" : "rs-work-banner rs-collapsed"}
      role="status"
      aria-label={plan ? `${label}: ${detail}` : titleQueueLabel(queue!)}
    >
      <Loader2 size={14} className="rs-work-spinner" aria-hidden="true" />
      {expanded && plan && (
        <span className="rs-work-label">
          {label} · {detail}
        </span>
      )}
      {expanded && plan && (
        <details className="rs-work-details">
          <summary>{plan.progress?.stage ?? "Progress details"}</summary>
          <BatchProgress
            progress={plan.progress}
            processed={plan.processed}
            total={plan.total}
            state={plan.state}
          />
        </details>
      )}
      {expanded && stoppable && plan && (
        <Button
          size="1"
          variant="soft"
          color="gray"
          disabled={!!stopping}
          aria-label={`Stop ${label}`}
          onClick={() => void stop(plan)}
        >
          <Square size={11} aria-hidden="true" />
          {stopping ? "Stopping…" : "Stop"}
        </Button>
      )}
      {expanded && showQueue && queue && (
        <>
          <span className="rs-work-label">{titleQueueSummary(queue)}</span>
          <Button
            size="1"
            variant="soft"
            color="gray"
            disabled={queueBusy}
            aria-label={
              queue.paused ? "Resume title updates" : "Pause title updates"
            }
            onClick={() =>
              void run(() =>
                api("/organization/title-queue", {
                  method: "PUT",
                  body: JSON.stringify({ paused: !queue.paused }),
                }),
              )
            }
          >
            {queue.paused ? (
              <Play size={11} aria-hidden="true" />
            ) : (
              <Pause size={11} aria-hidden="true" />
            )}
            {queue.paused ? "Resume" : "Pause"}
          </Button>
          {queue.pending > 0 && (
            <ConfirmDialog
              title="Stop the title-update batch?"
              description={`${titleQueueSummary(queue)} will be dropped from the queue. No media files are changed; a title update already running finishes safely.`}
              confirmLabel="Stop batch"
              cancelLabel="Keep waiting"
              color="orange"
              onConfirm={() =>
                run(() =>
                  api("/organization/title-queue/discard", {
                    method: "POST",
                    body: "{}",
                  }),
                )
              }
              trigger={
                <Button
                  size="1"
                  variant="soft"
                  color="gray"
                  disabled={queueBusy}
                >
                  Stop batch
                </Button>
              }
            />
          )}
        </>
      )}
      {!expanded &&
        (plan ? (
          <span className="rs-work-label">{label}</span>
        ) : (
          queue && (
            <span className="rs-work-label">{titleQueueLabel(queue)}</span>
          )
        ))}
      {error && (
        <span className="rs-work-label" role="alert">
          {error}
        </span>
      )}
      <Link to={link.to} className="rs-work-link">
        {link.label}
      </Link>
      <button
        type="button"
        className="rs-work-toggle"
        aria-label={expanded ? "Hide details" : "Show details"}
        aria-expanded={expanded}
        onClick={toggleExpanded}
      >
        {expanded ? (
          <ChevronDown size={14} aria-hidden="true" />
        ) : (
          <ChevronUp size={14} aria-hidden="true" />
        )}
      </button>
    </aside>
  );
}
