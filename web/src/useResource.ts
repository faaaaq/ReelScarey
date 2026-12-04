import { useCallback, useEffect, useRef, useState } from "react";
import {
  APIError,
  api,
  apiMutationVersion,
  messageFor,
  onApiMutation,
} from "./api";

/**
 * Last successful response per path. Revisiting a page paints the previous
 * content immediately and revalidates in the background, so navigation does
 * not blank the content area on every click. Entries expire so a stale view
 * never outlives a reasonable window, and the map is bounded so a long
 * session cannot grow without limit.
 */
const CACHE_TTL_MS = 5 * 60 * 1000;
const CACHE_MAX_ENTRIES = 120;
const cache = new Map<string, { value: unknown; at: number }>();

function readCache<T>(path: string): T | undefined {
  const hit = cache.get(path);
  if (!hit) return undefined;
  if (Date.now() - hit.at > CACHE_TTL_MS) {
    cache.delete(path);
    return undefined;
  }
  return hit.value as T;
}

function writeCache(path: string, value: unknown) {
  cache.delete(path);
  cache.set(path, { value, at: Date.now() });
  while (cache.size > CACHE_MAX_ENTRIES) {
    const oldest = cache.keys().next().value;
    if (oldest === undefined) break;
    cache.delete(oldest);
  }
}

/** Drops one path, or every path, from the response cache. */
export function clearResourceCache(path?: string) {
  if (path === undefined) cache.clear();
  else cache.delete(path);
}

// Any successful write can change a resource shown on another page. Drop the
// read cache so navigation after a mutation never paints stale content.
onApiMutation(() => clearResourceCache());

export function useResource<T>(
  path: string | null,
  options?: { retain?: boolean; timeoutMs?: number },
) {
  // `retain` keeps the previous data on the screen while a reload is in
  // flight (background-refresh semantics, like useLiveResource) so callers
  // whose subtree would otherwise remount — and lose local UI state such as
  // action notices — stay stable.
  const retainRef = useRef(options?.retain ?? false);
  retainRef.current = options?.retain ?? false;
  const timeoutRef = useRef(options?.timeoutMs ?? 30000);
  timeoutRef.current = options?.timeoutMs ?? 30000;
  const [data, setData] = useState<T>();
  const [error, setError] = useState("");
  const [code, setCode] = useState("");
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const reload = useCallback(() => setAttempt((value) => value + 1), []);
  const previousPath = useRef<string | null>(null);

  useEffect(() => {
    if (path === null) {
      previousPath.current = null;
      setData(undefined);
      setError("");
      setCode("");
      setLoading(false);
      return;
    }
    const controller = new AbortController();
    // A mutation that starts while this read is in flight must not let the
    // read's (older) response repopulate the cache after it was cleared.
    const readVersion = apiMutationVersion();
    // The cache exists to make navigation instant. An explicit reload of the
    // same path is a user asking for fresh data, so it keeps the original
    // loading cycle and components that clear their state on it still work.
    const navigated = previousPath.current !== path;
    previousPath.current = path;
    const cached = navigated ? readCache<T>(path) : undefined;
    // A cached response is shown at once and refreshed behind it; only a
    // path with nothing cached falls back to the loading state.
    setLoading(cached === undefined);
    setError("");
    setCode("");
    setData((current) => {
      if (cached !== undefined) return cached;
      return retainRef.current ? current : undefined;
    });
    api<T>(path, {
      // Matches api()'s default read timeout.
      signal: AbortSignal.any([
        controller.signal,
        AbortSignal.timeout(timeoutRef.current),
      ]),
    })
      .then((value) => {
        if (controller.signal.aborted) return;
        if (apiMutationVersion() === readVersion) {
          writeCache(path, value);
          setData(value);
          return;
        }
        // A write landed while this read was in flight, so the value predates
        // it. Discard it and refetch; the new read captures the current
        // version, so this cannot loop unless another write lands during it.
        setAttempt((current) => current + 1);
      })
      .catch((error) => {
        if (!controller.signal.aborted) {
          setError(messageFor(error));
          setCode(error instanceof APIError ? error.code : "");
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [path, attempt]);

  return { data, error, code, loading, reload, setData };
}
