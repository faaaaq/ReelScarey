import type { ReactNode } from "react";
import { Button } from "@radix-ui/themes";
import { ChevronLeft, ChevronRight } from "lucide-react";

/**
 * Shared page-number pager. `pages` wins when both forms are supplied; the
 * `total`/`pageSize` pair is a convenience for callers that only know a count.
 * A page outside the valid range is clamped instead of rendering dead ends,
 * and callers never receive an out-of-range target from the buttons.
 */
export function Pager({
  page,
  pages,
  total,
  pageSize,
  onPage,
  label = "Pagination",
  pageName,
  previousText = "Previous",
  nextText = "Next",
  disabled,
  summary,
}: {
  page: number;
  /** Total page count. Takes precedence over total/pageSize. */
  pages?: number;
  total?: number;
  pageSize?: number;
  onPage: (page: number) => void;
  /** Accessible name of the navigation landmark. */
  label?: string;
  /** Optional noun for the button names, e.g. "page" or "conversions page". */
  pageName?: string;
  /** Visible and accessible text for the previous button. */
  previousText?: string;
  /** Visible and accessible text for the next button, e.g. "More". */
  nextText?: string;
  /** Disables both buttons while a page change is already pending. */
  disabled?: boolean;
  /** Extra context rendered beside "Page X of Y", e.g. a selected count. */
  summary?: ReactNode;
}) {
  const count = Math.max(
    1,
    Math.trunc(
      pages ??
        (total !== undefined && pageSize ? Math.ceil(total / pageSize) : 1),
    ),
  );
  const current = Math.min(Math.max(1, Math.trunc(page) || 1), count);
  if (count <= 1 && summary === undefined) return null;
  const previousLabel = pageName ? `Previous ${pageName}` : undefined;
  const nextLabel = pageName ? `Next ${pageName}` : undefined;
  return (
    <nav className="rs-pagination" aria-label={label}>
      <Button
        size="1"
        variant="soft"
        color="gray"
        aria-label={previousLabel}
        disabled={disabled || current <= 1}
        onClick={() => onPage(Math.max(1, current - 1))}
      >
        <ChevronLeft size={14} aria-hidden="true" /> {previousText}
      </Button>
      <span aria-live="polite">
        Page {current} of {count}
        {summary !== undefined && <> · {summary}</>}
      </span>
      <Button
        size="1"
        variant="soft"
        color="gray"
        aria-label={nextLabel}
        disabled={disabled || current >= count}
        onClick={() => onPage(Math.min(count, current + 1))}
      >
        {nextText} <ChevronRight size={14} aria-hidden="true" />
      </Button>
    </nav>
  );
}
