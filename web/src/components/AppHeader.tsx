import type { ReactNode } from "react";
import { Link } from "react-router-dom";

/**
 * The application header. Both shells render this so the logo, skip target and
 * action cluster cannot drift apart; only the middle slot differs (global
 * search for a full account, a short nav for a limited one).
 */
export function AppHeader({
  home,
  homeLabel,
  leading,
  center,
  actions,
}: {
  home: string;
  homeLabel: string;
  /** Controls rendered before the logo, such as the drawer toggle. */
  leading?: ReactNode;
  center?: ReactNode;
  actions?: ReactNode;
}) {
  return (
    <header className="rs-header">
      <div className="rs-header-logo">
        {leading}
        <Link to={home} className="rs-logo" aria-label={homeLabel}>
          <span className="rs-logo-mark">
            <img src="/favicon.svg" alt="" width={32} height={32} />
          </span>
          <span className="rs-logo-text">ReelScarey</span>
        </Link>
      </div>
      {center}
      <div className="rs-header-actions">{actions}</div>
    </header>
  );
}

/** Skip link and the polite route announcement shared by both shells. */
export function ShellA11y({ announcement }: { announcement: string }) {
  return (
    <>
      <a href="#main-content" className="skip-link">
        Skip to content
      </a>
      <p className="sr-only" aria-live="polite">
        {announcement}
      </p>
    </>
  );
}
