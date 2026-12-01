import {
  forwardRef,
  type ButtonHTMLAttributes,
  type ComponentType,
  type ReactNode,
} from "react";
import { Link, useInRouterContext, useLocation } from "react-router-dom";
import { ChevronRight } from "lucide-react";
import { breadcrumbs, type Crumb } from "../navigation";

type IconType = ComponentType<{
  size?: number;
  className?: string;
  "aria-hidden"?: boolean | "true";
}>;

/** Sticky page toolbar beneath the header, as in Sonarr/Radarr. */
export function PageToolbar({
  children,
  label = "Page actions",
  crumbs,
}: {
  children: ReactNode;
  label?: string;
  /** Section trail. Derived from the route unless a page overrides it. */
  crumbs?: Crumb[];
}) {
  const inRouter = useInRouterContext();
  return (
    <div className="rs-toolbar" role="toolbar" aria-label={label}>
      {crumbs ? <Crumbs trail={crumbs} /> : inRouter && <RouteCrumbs />}
      {children}
    </div>
  );
}

/** Trail derived from the current route. Only mounted inside a Router. */
function RouteCrumbs() {
  const location = useLocation();
  return (
    <Crumbs
      trail={breadcrumbs({
        pathname: location.pathname,
        search: location.search,
      })}
    />
  );
}

function Crumbs({ trail }: { trail: Crumb[] }) {
  if (trail.length < 2) return null;
  return (
    <nav className="rs-crumbs" aria-label="Breadcrumb">
      <ol>
        {trail.map((crumb, index) => {
          const last = index === trail.length - 1;
          return (
            <li key={`${crumb.label}-${index}`}>
              {crumb.to && !last ? (
                // The trail repeats a destination the toolbar's own back
                // button already offers, so the link name is qualified to
                // keep the two distinguishable to assistive tech.
                <Link to={crumb.to} aria-label={`${crumb.label} section`}>
                  {crumb.label}
                </Link>
              ) : (
                <span aria-current={last ? "page" : undefined}>
                  {crumb.label}
                </span>
              )}
              {!last && <ChevronRight size={13} aria-hidden="true" />}
            </li>
          );
        })}
      </ol>
    </nav>
  );
}

export function ToolbarSection({
  children,
  align = "left",
}: {
  children: ReactNode;
  align?: "left" | "right";
}) {
  return (
    <div
      className={`rs-toolbar-section ${align === "right" ? "is-right" : ""}`}
    >
      {children}
    </div>
  );
}

export function ToolbarSeparator() {
  return <span className="rs-toolbar-separator" aria-hidden="true" />;
}

type ToolbarButtonProps = {
  icon: IconType;
  label: string;
  /** Spins the icon while an operation is running. */
  spinning?: boolean;
  active?: boolean;
  danger?: boolean;
  /** Renders a router link instead of a button. */
  to?: string;
} & Omit<ButtonHTMLAttributes<HTMLButtonElement>, "children">;

/** Icon-over-label action. Forwards refs so it can be a Radix trigger. */
export const ToolbarButton = forwardRef<HTMLButtonElement, ToolbarButtonProps>(
  function ToolbarButton(
    { icon: Icon, label, spinning, active, danger, to, className, ...rest },
    ref,
  ) {
    const classes = [
      "rs-toolbar-button",
      active ? "is-active" : "",
      danger ? "is-danger" : "",
      className ?? "",
    ]
      .filter(Boolean)
      .join(" ");
    const content = (
      <>
        <Icon
          size={21}
          aria-hidden="true"
          className={spinning ? "rs-spin" : undefined}
        />
        <span>{label}</span>
      </>
    );
    if (to && !rest.disabled)
      return (
        <Link className={classes} to={to} title={rest.title}>
          {content}
        </Link>
      );
    return (
      <button
        ref={ref}
        type="button"
        className={classes}
        aria-pressed={active === undefined ? undefined : active}
        {...rest}
      >
        {content}
      </button>
    );
  },
);
