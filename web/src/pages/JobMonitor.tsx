import { useState } from "react";
import { Badge, Button } from "@radix-ui/themes";
import { Link, useParams } from "react-router-dom";
import { ArrowLeft, Square } from "lucide-react";
import { api, messageFor } from "../api";
import { PageBody } from "../ui";
import { PageHeading, RequestState } from "../components";
import { BatchProgress } from "../components/BatchProgress";
import {
  activePlanDetail,
  activePlanLabel,
  activePlanStoppable,
  type ActivePlan,
} from "../components/MediaWorkBanner";
import { useLiveResource } from "../useLiveResource";

type PlanLive = ActivePlan & {
  queue_position?: number;
  blocked_by?: string[];
  resources?: string[];
};

const states: Record<string, string> = {
  queued: "Queued",
  running: "Running",
  review: "Back in review",
  failed: "Stopped",
  completed: "Completed",
};

/**
 * Live monitor for one saved organization job. The jobs popup and the
 * Jobs & history rows link here, so the owner can watch a specific job instead
 * of guessing which of several concurrent jobs the global indicator means.
 * The payload is the bounded summary, polled once a second.
 */
export function JobMonitor() {
  const { id = "" } = useParams();
  const live = useLiveResource<PlanLive>(
    id ? `/organization/plans/${encodeURIComponent(id)}/live` : null,
    1000,
  );
  const [stopping, setStopping] = useState(false);
  const [error, setError] = useState("");
  const plan = live.data;
  const stoppable = !!plan && activePlanStoppable(plan);

  async function stop() {
    if (!plan) return;
    setStopping(true);
    setError("");
    try {
      await api(`/organization/plans/${plan.id}/cancel`, {
        method: "POST",
        body: "{}",
      });
      live.reload();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setStopping(false);
    }
  }

  return (
    <PageBody>
      <PageHeading
        title={plan ? activePlanLabel(plan.kind) : "Job monitor"}
        description={
          plan
            ? activePlanDetail(plan)
            : "Live progress for one saved organization job."
        }
      >
        <Button asChild variant="soft" size="1">
          <Link to="/organization?view=jobs">
            <ArrowLeft size={13} aria-hidden="true" />
            Jobs &amp; history
          </Link>
        </Button>
      </PageHeading>
      <RequestState
        loading={live.loading}
        error={live.error}
        code={live.code}
        retry={live.reload}
      />
      {plan && (
        <section className="organization-job" aria-label="Job progress">
          <div className="organization-job-head">
            <Badge color={plan.state === "failed" ? "red" : "gray"}>
              {states[plan.state] ?? plan.state}
            </Badge>
            {plan.state === "queued" && plan.queue_position ? (
              <span>
                Position {plan.queue_position} in the queue · waiting for the
                files it needs
              </span>
            ) : null}
            {plan.state === "running" ? (
              <span>
                Running now · updated{" "}
                {live.updatedAt
                  ? new Date(live.updatedAt).toLocaleTimeString()
                  : "just now"}
              </span>
            ) : null}
          </div>
          <BatchProgress
            progress={plan.progress}
            processed={plan.processed}
            total={plan.total}
            state={plan.state}
          />
          {plan.message && (
            <p className="organization-job-message">{plan.message}</p>
          )}
          {!!plan.blocked_by?.length && (
            <p>
              Waiting on{" "}
              {plan.blocked_by.map((other, index) => (
                <span key={other}>
                  {index > 0 ? ", " : ""}
                  <Link to={`/jobs/${encodeURIComponent(other)}`}>
                    another job
                  </Link>
                </span>
              ))}{" "}
              that holds the same files.
            </p>
          )}
          {!!plan.resources?.length && (
            <details>
              <summary>
                {plan.resources.length} reserved resource
                {plan.resources.length === 1 ? "" : "s"}
              </summary>
              <ul>
                {plan.resources.map((resource) => (
                  <li key={resource}>
                    <code>{resource}</code>
                  </li>
                ))}
              </ul>
            </details>
          )}
          {stoppable && (
            <Button
              size="1"
              variant="soft"
              color="gray"
              disabled={stopping}
              onClick={() => void stop()}
            >
              <Square size={11} aria-hidden="true" />
              {stopping ? "Stopping..." : "Stop job"}
            </Button>
          )}
          {error && (
            <p role="alert" className="organization-job-message">
              {error}
            </p>
          )}
        </section>
      )}
    </PageBody>
  );
}
