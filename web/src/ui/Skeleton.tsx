import type { CSSProperties } from "react";

/**
 * Placeholder shapes for content that is still loading. They reserve the
 * geometry the real content will occupy so a page never collapses to a
 * spinner and then jumps when data arrives.
 */

export function Skeleton({
  width,
  height,
  radius,
  className,
}: {
  width?: number | string;
  height?: number | string;
  radius?: number | string;
  className?: string;
}) {
  const style: CSSProperties = {};
  if (width !== undefined) style.width = width;
  if (height !== undefined) style.height = height;
  if (radius !== undefined) style.borderRadius = radius;
  return (
    <span
      className={`rs-skeleton ${className ?? ""}`.trim()}
      style={style}
      aria-hidden="true"
    />
  );
}

export function SkeletonText({
  lines = 3,
  width = "100%",
}: {
  lines?: number;
  width?: number | string;
}) {
  return (
    <span className="rs-skeleton-text" aria-hidden="true">
      {Array.from({ length: lines }, (_, index) => (
        <Skeleton
          key={index}
          height={12}
          width={index === lines - 1 ? "62%" : width}
        />
      ))}
    </span>
  );
}

/** Poster grid matching the library card layout. */
export function SkeletonPosterGrid({ count = 18 }: { count?: number }) {
  return (
    <div className="rs-skeleton-grid" aria-hidden="true">
      {Array.from({ length: count }, (_, index) => (
        <div className="rs-skeleton-card" key={index}>
          <Skeleton className="rs-skeleton-poster" />
          <Skeleton height={12} width="82%" />
          <Skeleton height={10} width="54%" />
        </div>
      ))}
    </div>
  );
}

/** Dense table placeholder with a header row and body rows. */
export function SkeletonTable({
  rows = 8,
  columns = 5,
}: {
  rows?: number;
  columns?: number;
}) {
  return (
    <div className="rs-skeleton-table" aria-hidden="true">
      <div className="rs-skeleton-table-row is-head">
        {Array.from({ length: columns }, (_, index) => (
          <Skeleton key={index} height={10} width="70%" />
        ))}
      </div>
      {Array.from({ length: rows }, (_, row) => (
        <div className="rs-skeleton-table-row" key={row}>
          {Array.from({ length: columns }, (_, column) => (
            <Skeleton
              key={column}
              height={12}
              width={column === 0 ? "88%" : "58%"}
            />
          ))}
        </div>
      ))}
    </div>
  );
}

/** Poster, title and metadata block for a details page. */
export function SkeletonDetail() {
  return (
    <div className="rs-skeleton-detail" aria-hidden="true">
      <Skeleton className="rs-skeleton-detail-art" />
      <div className="rs-skeleton-detail-copy">
        <Skeleton height={26} width="58%" />
        <Skeleton height={12} width="34%" />
        <SkeletonText lines={4} />
        <div className="rs-skeleton-detail-actions">
          <Skeleton height={32} width={110} radius="var(--rs-radius)" />
          <Skeleton height={32} width={110} radius="var(--rs-radius)" />
          <Skeleton height={32} width={110} radius="var(--rs-radius)" />
        </div>
      </div>
    </div>
  );
}
