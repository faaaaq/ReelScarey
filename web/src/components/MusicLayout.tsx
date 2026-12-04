import { NavLink, Outlet } from "react-router-dom";
import "./MusicNav.css";

const links = [
  { to: "/music", label: "Library", end: true },
  { to: "/music/player", label: "Player" },
  { to: "/music/import", label: "Import" },
  { to: "/music/wanted", label: "Wanted" },
  { to: "/music/discover", label: "Discover" },
  { to: "/music/organize", label: "Organize" },
  { to: "/music/server", label: "Server" },
  { to: "/music/settings", label: "Settings" },
];

/** Shared sub-navigation for every music page. */
export function MusicLayout() {
  return (
    <>
      <nav className="mus-subnav" aria-label="Music sections">
        {links.map((link) => (
          <NavLink
            key={link.to}
            to={link.to}
            end={link.end}
            className={({ isActive }) =>
              isActive ? "mus-subnav-link is-active" : "mus-subnav-link"
            }
          >
            {link.label}
          </NavLink>
        ))}
      </nav>
      <Outlet />
    </>
  );
}
