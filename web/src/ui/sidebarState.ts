import { useCallback, useEffect, useState } from "react";
import { navigation } from "../navigation";

const COLLAPSED_KEY = "rs.sidebar.collapsed";
const RECENTS_KEY = "rs.sidebar.recents";
const RECENTS_LIMIT = 5;

function readCollapsed() {
  try {
    return window.localStorage.getItem(COLLAPSED_KEY) === "1";
  } catch {
    return false;
  }
}

/** Rail width preference, persisted so it survives a reload. */
export function useSidebarCollapsed() {
  const [collapsed, setCollapsed] = useState(readCollapsed);
  useEffect(() => {
    try {
      window.localStorage.setItem(COLLAPSED_KEY, collapsed ? "1" : "0");
    } catch {
      // A blocked storage API must not break navigation.
    }
  }, [collapsed]);
  const toggle = useCallback(() => setCollapsed((value) => !value), []);
  return { collapsed, toggle };
}

export type Recent = { label: string; to: string };

function readRecents(): Recent[] {
  try {
    const raw = window.localStorage.getItem(RECENTS_KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (entry): entry is Recent =>
        typeof entry === "object" &&
        entry !== null &&
        typeof (entry as Recent).to === "string" &&
        typeof (entry as Recent).label === "string",
    );
  } catch {
    return [];
  }
}

/**
 * Recently visited destinations, most recent first. Only paths that exist in
 * the navigation are recorded, so the list never offers a dead end.
 */
export function useRecents(pathname: string) {
  const [recents, setRecents] = useState<Recent[]>(readRecents);

  useEffect(() => {
    const known = navigation.flatMap((item) => [
      { label: item.label, to: item.to },
      ...(item.children ?? []).map((child) => ({
        label: child.label,
        to: child.to.split("?")[0],
      })),
    ]);
    const hit = known.find((entry) => entry.to === pathname);
    if (!hit) return;
    setRecents((current) => {
      const next = [
        hit,
        ...current.filter((entry) => entry.to !== hit.to),
      ].slice(0, RECENTS_LIMIT);
      try {
        window.localStorage.setItem(RECENTS_KEY, JSON.stringify(next));
      } catch {
        // Non-fatal: the list simply will not persist.
      }
      return next;
    });
  }, [pathname]);

  return recents;
}
