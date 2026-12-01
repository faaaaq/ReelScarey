import { Button } from "@radix-ui/themes";
import { AlertCircle } from "lucide-react";
import type { ReactNode } from "react";
import { LoadingIndicator } from "./ui";

/**
 * Page title row. `eyebrow` is accepted for compatibility but intentionally
 * not rendered: decorative page labels are not part of the design.
 */
export function PageHeading({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  eyebrow?: string;
  children?: ReactNode;
}) {
  return (
    <header className="page-heading">
      <div className="page-heading-copy">
        <h1>{title}</h1>
        {description && <p className="page-description">{description}</p>}
      </div>
      {children && <div className="page-actions">{children}</div>}
    </header>
  );
}

export function RequestState({
  loading,
  error,
  code,
  retry,
  skeleton,
}: {
  loading: boolean;
  error: string;
  /** Backend error code, when available: it distinguishes permission and
   * capability problems from outages instead of blaming the network. */
  code?: string;
  retry: () => void;
  /** Placeholder shown while loading. Pages pass a shape that matches their
   * content so the layout does not jump when data arrives. */
  skeleton?: ReactNode;
}) {
  if (loading)
    return skeleton ? <>{skeleton}</> : <LoadingIndicator label="Loading…" />;
  if (error) {
    // A requester opening an administrator page is not an outage: retrying
    // cannot help, so the frame and the affordance change (RS-0036).
    if (code === "administrator_required")
      return (
        <div className="rs-alert is-danger" role="alert">
          <AlertCircle size={18} aria-hidden="true" />
          <div className="rs-alert-content">
            <span className="rs-alert-title">
              Administrator access required
            </span>
            <p>{error}</p>
          </div>
        </div>
      );
    return (
      <div className="rs-alert is-danger" role="alert">
        <AlertCircle size={18} aria-hidden="true" />
        <div className="rs-alert-content">
          <span className="rs-alert-title">Could not load this page</span>
          <p>{error}</p>
          <div>
            <Button size="1" variant="soft" color="gray" onClick={retry}>
              Try again
            </Button>
          </div>
        </div>
      </div>
    );
  }
  return null;
}
