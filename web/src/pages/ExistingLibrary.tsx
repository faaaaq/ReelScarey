import { PageBody } from "../ui";
import { useEffect, useState, type FormEvent } from "react";
import { AlertDialog, Button, Dialog, TextField } from "@radix-ui/themes";
import {
  AlertTriangle,
  Check,
  Circle,
  Clock3,
  FolderSearch,
  Loader2,
  RefreshCw,
  Search,
  Settings2,
} from "lucide-react";
import { Link, useSearchParams } from "react-router-dom";
import {
  api,
  APIError,
  messageFor,
  type MediaItem,
  type SearchResults,
  type TVSeries,
  type TVSeasonDetails,
} from "../api";
import { PageHeading, RequestState } from "../components";
import {
  ImportReviewFacts,
  ImportReviewSummary,
} from "../components/ImportReview";
import { Pagination } from "../movieComponents";
import { useLiveResource } from "../useLiveResource";
import { useResource } from "../useResource";
import { releaseBytes as bytes } from "../ui";
import { BulkMatching } from "./BulkMatching";
import "./Admin.css";

export type LibraryScan = {
  automatic_matching?: {
    state: string;
    phase: string;
    message: string;
    resolved: number;
    queued: number;
    review: number;
  };

  id: string;
  kind: "movie" | "series";
  media_root: string;
  folder: string;
  roots?: string[];
  state: string;
  message: string;
  created_at: number;
  updated_at: number;
  discovered: number;
  registered: number;
  queued: number;
  matched?: number;
  needs_match: number;
  needs_attention: number;
  examined: number;
  skipped: number;
};
export type DiscoveredFile = {
  id: string;
  scan_id: string;
  path: string;
  full_path: string;
  hint: string;
  size_bytes: number;
  mtime: number;
  state: string;
  media_id: number | null;
  media_file_id: number | null;
  message: string;
  proposed_identity?: string;
  destination?: string;
  planned_operation?: string;
  match_evidence?: string[];
  duplicate?: boolean;
  deletion_pending?: boolean;
};
export type DiscoveredPage = {
  items: DiscoveredFile[];
  scan: LibraryScan;
  page: number;
  total: number;
  limit: number;
  review?: {
    ready: number;
    needs_decision: number;
    skipped: number;
  };
};
export type DuplicateEpisode = {
  episode_id: number;
  tmdb_id: number;
  season: number;
  number: number;
  title: string;
};
export type DuplicateFile = {
  id: string;
  path: string;
  full_path: string;
  hint: string;
  size_bytes: number;
  message: string;
  episodes: DuplicateEpisode[];
};
export type DuplicateGroup = {
  key: string;
  media_id: number;
  series_title: string;
  series_year?: number | null;
  episode: DuplicateEpisode;
  files: DuplicateFile[];
};
export type DuplicateGroupPage = {
  items: DuplicateGroup[];
  truncated: boolean;
};
type ScanList = {
  items: LibraryScan[];
  media_root: string;
  movie_root: string;
  series_root: string;
  collections?: {
    key: string;
    name: string;
    content: "movie" | "series" | "mixed";
    movie_root: string;
    series_root: string;
    roots?: {
      path: string;
      available: boolean;
      default: boolean;
      message?: string;
    }[];
  }[];
};
const stateLabels: Record<string, string> = {
  queued: "Queued",
  scanning: "Discovering files",
  completed: "Discovery complete",
  cancelled: "Discovery stopped",
  failed: "Discovery needs attention",
  review: "Needs a match",
  verifying: "Inspecting video",
  matched: "Matched",
  registered: "In library",
  skipped: "Skipped",
  blocked: "Needs attention",
};

function scanLabel(scan: Pick<LibraryScan, "kind" | "folder">) {
  const folder = (scan.folder ?? "").toLowerCase();
  if (folder.includes("anime")) return "Anime";
  if (folder.includes("movie")) return "Movies";
  if (folder.includes("tv")) return "TV";
  return scan.kind === "movie" ? "Movies" : "TV";
}

type PhaseTone = "done" | "active" | "waiting" | "attention" | "skipped";

function phaseIcon(tone: PhaseTone) {
  if (tone === "done") return <Check size={14} />;
  if (tone === "active") return <Loader2 size={14} className="rs-spin" />;
  if (tone === "attention") return <AlertTriangle size={14} />;
  if (tone === "waiting") return <Clock3 size={14} />;
  return <Circle size={12} />;
}

function ScanPhases({ scan }: { scan: LibraryScan }) {
  const matching = scan.automatic_matching;
  const matchingActive =
    !!matching && ["pending", "running"].includes(matching.state);
  const matchingWaiting =
    !!matching && ["waiting", "failed"].includes(matching.state);
  const reviewCount = (scan.needs_match ?? 0) + (scan.needs_attention ?? 0);
  const discoveredActive = ["queued", "scanning"].includes(scan.state);
  const phases: {
    label: string;
    detail: string;
    tone: PhaseTone;
  }[] = [
    {
      label: "Discover",
      detail: discoveredActive
        ? `${scan.discovered} videos found so far`
        : `${scan.discovered} videos found`,
      tone: discoveredActive
        ? "active"
        : scan.state === "failed"
          ? "attention"
          : scan.state === "cancelled"
            ? "waiting"
            : "done",
    },
    {
      label: "Match",
      detail: matchingActive
        ? `${scan.matched ?? 0} clear matches found so far`
        : matchingWaiting
          ? "Waiting for TMDb"
          : `${scan.matched ?? 0} clear matches`,
      tone: matchingActive
        ? "active"
        : matchingWaiting
          ? "attention"
          : matching && scan.state === "completed"
            ? "done"
            : "skipped",
    },
    {
      label: "Register",
      detail: `${scan.registered} added to the library`,
      tone:
        scan.registered > 0
          ? "done"
          : (scan.matched ?? 0) > 0 && !matchingWaiting
            ? "active"
            : matchingWaiting
              ? "waiting"
              : "skipped",
    },
    {
      label: "Review",
      detail: reviewCount > 0 ? `${reviewCount} to review` : "Nothing waiting",
      tone: reviewCount > 0 ? "attention" : "done",
    },
  ];
  return (
    <ol className="scan-phases" aria-label="Scan progress">
      {phases.map((phase) => (
        <li key={phase.label} data-tone={phase.tone}>
          <span className="scan-phase-icon">{phaseIcon(phase.tone)}</span>
          <span className="scan-phase-copy">
            <strong>{phase.label}</strong>
            <span>{phase.detail}</span>
          </span>
        </li>
      ))}
    </ol>
  );
}

export function ExistingLibrary() {
  const roots = useLiveResource<ScanList>("/library/imports", 5000);
  const [params, setParams] = useSearchParams();
  const scanID = params.get("scan") ?? roots.data?.items[0]?.id;
  const [target, setTarget] = useState<"movie" | "series" | "anime">(
    params.get("collection") === "anime"
      ? "anime"
      : params.get("collection") === "series"
        ? "series"
        : "movie",
  );
  const [automatic, setAutomatic] = useState(true);
  const [root, setRoot] = useState("");
  const animeRoot = roots.data?.collections?.find(
    (item) => item.key === "anime",
  )?.series_root;
  const collection = roots.data?.collections?.find(
    (item) =>
      item.key ===
      (target === "movie" ? "movies" : target === "series" ? "tv" : "anime"),
  );
  const moviesCollection = roots.data?.collections?.find(
    (item) => item.key === "movies",
  );
  const tvCollection = roots.data?.collections?.find(
    (item) => item.key === "tv",
  );
  const animeCollection = roots.data?.collections?.find(
    (item) => item.key === "anime",
  );
  const rootSummary = (
    entry: { roots?: { path: string }[] } | undefined,
    fallback: string,
  ) => {
    const paths = entry?.roots?.map((item) => item.path) ?? [];
    return paths.length ? paths.join(" · ") : fallback;
  };
  const rootUnavailable = (
    entry: { roots?: { available: boolean }[] } | undefined,
  ) => !!entry?.roots?.length && !entry.roots.some((item) => item.available);
  const targetRoots = collection?.roots ?? [];
  // Collections without configured multi-root entries fall back to the
  // server-advertised legacy root; only when both are missing is there
  // nothing to scan.
  const fallbackRoot =
    target === "movie"
      ? roots.data?.movie_root
      : target === "series"
        ? roots.data?.series_root
        : animeRoot;
  const noRoot = targetRoots.length === 0 && !fallbackRoot;
  const selectedRoot = targetRoots.find((item) => item.path === root);
  const selectedUnavailable = !!selectedRoot && !selectedRoot.available;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setRoot("");
  }, [target]);
  async function start() {
    if (busy || (target === "anime" && !animeRoot) || selectedUnavailable)
      return;
    setBusy(true);
    setError("");
    try {
      const scan = await api<LibraryScan>("/library/imports", {
        method: "POST",
        body: JSON.stringify({
          kind: target === "movie" ? "movie" : "series",
          automatic_matching: automatic,
          ...(root ? { root } : {}),
          ...(target === "anime" ? { library_key: "anime" } : {}),
        }),
      });
      setParams({
        scan: scan.id,
        ...(target === "anime" ? { collection: "anime" } : {}),
      });
      roots.reload();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <PageBody>
      <PageHeading title="Library Import" />
      <RequestState
        loading={roots.loading}
        error={roots.error}
        code={roots.code}
        retry={roots.reload}
      />
      {roots.data && (
        <section className="rs-panel scan-start">
          <div className="rs-panel-header">
            <div>
              <p className="rs-form-help">1 · Discover</p>
              <h2>
                <FolderSearch size={18} /> Discover files
              </h2>
              <p>
                Find videos already in your configured folders. Discovery only
                reads names and sizes; your files, folders and subtitles stay
                untouched.
              </p>
            </div>
            <span className="rs-label">Read-only discovery</span>
          </div>

          <div className="scan-folder-grid">
            <div
              className="scan-folder"
              data-unavailable={rootUnavailable(moviesCollection)}
            >
              <span>Movies</span>
              <code>
                {rootSummary(moviesCollection, roots.data.movie_root)}
              </code>
            </div>
            <div
              className="scan-folder"
              data-unavailable={rootUnavailable(tvCollection)}
            >
              <span>TV Shows</span>
              <code>{rootSummary(tvCollection, roots.data.series_root)}</code>
            </div>
            <div
              className="scan-folder"
              data-unavailable={rootUnavailable(animeCollection) || !animeRoot}
            >
              <span>Anime</span>
              <code>
                {rootSummary(
                  animeCollection,
                  animeRoot ?? "Folder unavailable",
                )}
              </code>
            </div>
            <Link className="scan-folder scan-folder-link" to="/music/import">
              <span>Music</span>
              <code>MusicBrainz tag scan</code>
              <strong>Open Music Import →</strong>
            </Link>
          </div>
          {selectedUnavailable && (
            <p className="rs-form-error" role="status">
              {selectedRoot?.message ||
                "This scan root is unavailable on the server."}
            </p>
          )}
          {targetRoots.length > 1 && (
            <p className="rs-form-help">
              This collection scans {targetRoots.length} configured roots:{" "}
              {targetRoots.map((item) => item.path).join(" · ")}. Choose one
              folder above or scan all of them.{" "}
              <Link to="/settings">Manage library roots</Link>
            </p>
          )}
          <p className="rs-form-help">
            Music uses a tag-based scanner because albums and tracks are matched
            through MusicBrainz.{" "}
            <Link to="/music/import">Open Music Library Import</Link> to scan a
            music folder and register matched files in place.
          </p>

          <div className="scan-start-row">
            {targetRoots.length > 0 && (
              <div className="adm-field">
                <label htmlFor="scan-root">Folder</label>
                <select
                  id="scan-root"
                  aria-label="Scan folder"
                  value={root}
                  onChange={(e) => setRoot(e.target.value)}
                  disabled={busy}
                >
                  <option value="">
                    All configured roots ({targetRoots.length})
                  </option>
                  {targetRoots.map((item) => (
                    <option
                      key={item.path}
                      value={item.path}
                      disabled={!item.available}
                    >
                      {item.path}
                      {item.available ? "" : " · unavailable"}
                    </option>
                  ))}
                </select>
              </div>
            )}
            <div className="adm-field">
              <label htmlFor="scan-media-type">Look for</label>
              <select
                id="scan-media-type"
                aria-label="Scan media type"
                value={target}
                onChange={(e) => {
                  setTarget(e.target.value as typeof target);
                  setRoot("");
                }}
                disabled={busy}
              >
                <option value="movie">Movies</option>
                <option value="series">TV Shows</option>
                <option value="anime" disabled={!animeRoot}>
                  Anime
                </option>
              </select>
            </div>
            <label className="rs-check">
              <input
                type="checkbox"
                aria-label="Automatically match and register clear results"
                checked={automatic}
                disabled={busy}
                onChange={(event) => setAutomatic(event.target.checked)}
              />
              <span>
                <strong>Automatically match and register clear results</strong>
                <small>
                  New titles use TMDb and start with monitoring paused. Turn
                  this off to discover files for manual review only.
                </small>
              </span>
            </label>
            <Button
              size="3"
              disabled={
                busy ||
                noRoot ||
                (target === "anime" && !animeRoot) ||
                selectedUnavailable ||
                roots.data.items.some((s) =>
                  ["queued", "scanning"].includes(s.state),
                )
              }
              onClick={() => void start()}
            >
              {busy
                ? "Starting…"
                : automatic
                  ? "Scan and match library"
                  : "Scan configured folder"}
            </Button>
            {noRoot && (
              <p className="rs-form-help" role="status">
                This collection has no configured folder yet. Add a storage root
                for this collection in Library settings, then scan here.
              </p>
            )}
          </div>

          {roots.data.items.some((s) =>
            ["queued", "scanning"].includes(s.state),
          ) && (
            <p className="scan-notice">
              <Loader2 size={14} className="rs-spin" /> A scan is already
              running. Follow its progress below, or stop it before starting
              another.
            </p>
          )}

          <p className="rs-form-help">
            Paths are on the ReelScarey server. Registration does not move
            files.
          </p>
        </section>
      )}
      {error && (
        <p role="alert" className="rs-alert is-danger">
          {error}
        </p>
      )}
      {roots.data?.items.length ? (
        <>
          <div className="scan-history">
            <div className="adm-field">
              <label htmlFor="scan-history-select">Scan history</label>
              <select
                id="scan-history-select"
                aria-label="Scan history"
                value={scanID}
                onChange={(e) => setParams({ scan: e.target.value })}
              >
                {roots.data.items.map((s) => (
                  <option key={s.id} value={s.id}>
                    {scanLabel(s)} ·{" "}
                    {new Date(s.created_at * 1000).toLocaleString()} ·{" "}
                    {s.registered}/{s.discovered} in library · {s.matched ?? 0}{" "}
                    matched · {s.needs_match ?? 0} unmatched ·{" "}
                    {s.needs_attention ?? 0} need attention
                  </option>
                ))}
              </select>
            </div>
          </div>
          {scanID && (
            <ScanReview
              key={scanID}
              id={scanID}
              changed={roots.reload}
              forgotten={() => {
                setParams({});
                roots.reload();
              }}
            />
          )}
        </>
      ) : (
        !roots.loading && <p>No discovery scans yet.</p>
      )}
    </PageBody>
  );
}
function ScanReview({
  id,
  changed,
  forgotten,
}: {
  id: string;
  changed: () => void;
  forgotten: () => void;
}) {
  const [page, setPage] = useState(1);
  const [filter, setFilter] = useState("");
  const [file, setFile] = useState<DiscoveredFile>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const result = useLiveResource<DiscoveredPage>(
    `/library/imports/${id}?page=${page}&state=${filter}`,
    3000,
  );
  const duplicates = useLiveResource<DuplicateGroupPage>(
    `/library/imports/${id}/duplicates`,
    5000,
  );
  async function action(op: "cancel" | "forget" | "skip", fileID?: string) {
    setBusy(true);
    setError("");
    try {
      await api(
        op === "skip"
          ? `/library/import-files/${fileID}/skip`
          : `/library/imports/${id}${op === "cancel" ? "/cancel" : ""}`,
        { method: op === "forget" ? "DELETE" : "POST", body: "{}" },
      );
      if (op === "forget") forgotten();
      else {
        result.reload();
        duplicates.reload();
        changed();
      }
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }
  async function matching(action: "start" | "stop") {
    setBusy(true);
    setError("");
    try {
      await api(`/library/imports/${id}/matches/automatic`, {
        method: "POST",
        body: JSON.stringify({ action }),
      });
      result.reload();
      duplicates.reload();
      changed();
    } catch (error) {
      setError(messageFor(error));
    } finally {
      setBusy(false);
    }
  }
  function showFilter(value: string) {
    setFilter(value);
    setPage(1);
    window.requestAnimationFrame(() =>
      document
        .getElementById("discovery-files")
        ?.scrollIntoView({ behavior: "smooth", block: "start" }),
    );
  }
  const scan = result.data?.scan;
  const active = !!scan && ["queued", "scanning"].includes(scan.state);
  const auto = scan?.automatic_matching;
  const matchingActive = !!auto && ["pending", "running"].includes(auto.state);
  const matchingWaiting = !!auto && ["waiting", "failed"].includes(auto.state);
  const reviewCount = (scan?.needs_match ?? 0) + (scan?.needs_attention ?? 0);
  const readyCount = (scan?.matched ?? 0) + (scan?.queued ?? 0);
  return (
    <>
      <RequestState
        loading={result.loading}
        error={result.error}
        code={result.code}
        retry={result.reload}
      />
      {scan && (
        <section className="rs-panel scan-overview" aria-live="polite">
          <div className="scan-header">
            <div>
              <p className="rs-form-help">2 · Review scan</p>
              <h2>{scanLabel(scan)} discovery</h2>
              <p className="scan-sub">
                Started {new Date(scan.created_at * 1000).toLocaleString()} ·{" "}
                {scan.roots?.length
                  ? scan.roots.join(" · ")
                  : scan.folder || "Configured folder"}
              </p>
            </div>
            <div className="scan-header-meta">
              <span
                className={`rs-label ${
                  scan.state === "failed"
                    ? "is-danger"
                    : scan.state === "completed"
                      ? "is-success"
                      : "is-info"
                }`}
              >
                {stateLabels[scan.state] ?? scan.state}
              </span>
              <span className="scan-live">
                <span aria-hidden="true" /> Live · updates every 3s
              </span>
            </div>
          </div>

          <ScanPhases scan={scan} />

          <div
            className={`scan-banner ${
              active || matchingActive
                ? "active"
                : matchingWaiting || scan.state === "failed"
                  ? "attention"
                  : reviewCount > 0
                    ? "review"
                    : "done"
            }`}
            role="status"
          >
            <span className="scan-banner-icon">
              {active || matchingActive ? (
                <Loader2 size={19} className="rs-spin" />
              ) : matchingWaiting || scan.state === "failed" ? (
                <AlertTriangle size={19} />
              ) : reviewCount > 0 ? (
                <Search size={19} />
              ) : (
                <Check size={19} />
              )}
            </span>
            <div className="scan-banner-copy">
              <strong>
                {active
                  ? "Discovery is running"
                  : matchingActive
                    ? "Matching is running"
                    : matchingWaiting
                      ? "Matching is paused"
                      : scan.state === "failed"
                        ? "Discovery needs attention"
                        : reviewCount > 0
                          ? `${reviewCount} files need your review`
                          : readyCount > 0
                            ? `${readyCount} matches are ready to register`
                            : "Discovery complete"}
              </strong>
              <p>
                {active
                  ? `${scan.discovered} videos found so far. Counts update as folders finish.`
                  : matchingActive
                    ? auto?.message ||
                      "Clear matches are being verified and registered."
                    : matchingWaiting
                      ? auto?.message ||
                        scan.message ||
                        "Matching will retry automatically."
                      : scan.state === "failed"
                        ? scan.message ||
                          "Review the scan and retry when the provider is available."
                        : reviewCount > 0
                          ? "These files could not be matched confidently. Clear matches continue automatically."
                          : readyCount > 0
                            ? "Clear matches are waiting to be verified and attached."
                            : `${scan.registered} files are in your library.`}
              </p>
              {auto && (
                <span className="scan-auto-state">
                  Automatic matching: {auto.state}
                </span>
              )}
              {auto && (
                <p className="scan-match-summary">
                  {scan.matched ?? 0} matched, waiting to attach · {scan.queued}{" "}
                  queued or inspecting · {auto.review} need review
                </p>
              )}
            </div>
            <div className="scan-banner-actions">
              {matchingWaiting && (
                <>
                  <Button
                    size="2"
                    disabled={busy}
                    onClick={() => void matching("start")}
                  >
                    Retry matching now
                  </Button>
                  <Button asChild size="2" variant="soft">
                    <Link to="/settings#tmdb">
                      <Settings2 size={14} /> TMDb settings
                    </Link>
                  </Button>
                </>
              )}
              {matchingActive && (
                <Button
                  size="2"
                  variant="soft"
                  disabled={busy}
                  onClick={() => void matching("stop")}
                >
                  Stop automatic matching
                </Button>
              )}
              {!matchingActive && !matchingWaiting && reviewCount > 0 && (
                <Button size="2" onClick={() => showFilter("review")}>
                  Review files
                </Button>
              )}
              {!matchingActive && !matchingWaiting && readyCount > 0 && (
                <Button
                  size="2"
                  variant="soft"
                  onClick={() => showFilter("matched")}
                >
                  View ready files
                </Button>
              )}
            </div>
          </div>

          <div className="scan-metrics">
            <button
              type="button"
              className="scan-metric"
              onClick={() => showFilter("")}
            >
              <span>Discovered videos</span>
              <strong>{scan.discovered}</strong>
              <small>{scan.examined} entries examined</small>
            </button>
            <button
              type="button"
              className="scan-metric"
              onClick={() => showFilter("registered")}
            >
              <span>In library</span>
              <strong>{scan.registered}</strong>
              <small>Verified and registered</small>
            </button>
            <button
              type="button"
              className="scan-metric"
              onClick={() => showFilter("matched")}
            >
              <span>Ready to register</span>
              <strong>{readyCount}</strong>
              <small>Matched, waiting to attach</small>
            </button>
            <button
              type="button"
              className="scan-metric"
              data-attention={reviewCount > 0}
              onClick={() => showFilter("review")}
            >
              <span>Unmatched</span>
              <strong>{scan.needs_match ?? 0}</strong>
              <small>Needs a decision</small>
            </button>
            <button
              type="button"
              className="scan-metric"
              data-attention={(scan.needs_attention ?? 0) > 0}
              onClick={() => showFilter("blocked")}
            >
              <span>Need attention</span>
              <strong>{scan.needs_attention ?? 0}</strong>
              <small>Blocked or unsafe</small>
            </button>
          </div>

          <p className="scan-footnote">
            {scan.examined} entries examined · {scan.skipped} skipped
          </p>

          <div className="rs-form-actions">
            {!matchingActive &&
              !matchingWaiting &&
              scan.state === "completed" &&
              ((scan.needs_match ?? 0) > 0 || (scan.matched ?? 0) > 0) && (
                <Button disabled={busy} onClick={() => void matching("start")}>
                  Match clear files automatically
                </Button>
              )}
            <Button variant="soft" onClick={result.reload}>
              <RefreshCw size={15} />
              Refresh status
            </Button>
            {active && (
              <Button
                variant="soft"
                disabled={busy}
                onClick={() => void action("cancel")}
              >
                Stop discovery
              </Button>
            )}
            {!active && (
              <AlertDialog.Root>
                <AlertDialog.Trigger>
                  <Button
                    variant="ghost"
                    color="gray"
                    disabled={busy || !!scan.queued || matchingActive}
                  >
                    Forget this scan
                  </Button>
                </AlertDialog.Trigger>
                <AlertDialog.Content>
                  <AlertDialog.Title>Forget this scan?</AlertDialog.Title>
                  <AlertDialog.Description>
                    This removes its discovery and review records. Registered
                    media files and their catalog entries remain in your
                    library.
                  </AlertDialog.Description>
                  <div className="rs-form-actions">
                    <AlertDialog.Cancel>
                      <Button variant="soft">Keep scan</Button>
                    </AlertDialog.Cancel>
                    <AlertDialog.Action>
                      <Button onClick={() => void action("forget")}>
                        Forget review records
                      </Button>
                    </AlertDialog.Action>
                  </div>
                </AlertDialog.Content>
              </AlertDialog.Root>
            )}
          </div>
        </section>
      )}
      {!matchingActive &&
        duplicates.data &&
        duplicates.data.items.length > 0 && (
          <DuplicateGroups
            scanID={id}
            page={duplicates.data}
            reload={() => {
              result.reload();
              duplicates.reload();
              changed();
            }}
          />
        )}
      {error && (
        <p role="alert" className="rs-alert is-danger">
          {error}
        </p>
      )}
      {result.data?.review && (
        <ImportReviewSummary
          ready={result.data.review.ready}
          needsDecision={result.data.review.needs_decision}
          skipped={result.data.review.skipped}
        />
      )}
      <div className="scan-file-toolbar">
        <div>
          <h2>Files in this scan</h2>
          <p>
            {result.data
              ? `${result.data.total} ${
                  result.data.total === 1 ? "file" : "files"
                } in this view`
              : "Loading files…"}
          </p>
        </div>
        <label className="adm-field">
          <span className="rs-form-help">Show</span>
          <select
            aria-label="Discovery status filter"
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">All files</option>
            <option value="review">Needs a match</option>
            <option value="matched">Matched, waiting to attach</option>
            <option value="blocked">Needs attention</option>
            <option value="registered">In library</option>
            <option value="skipped">Skipped</option>
          </select>
        </label>
      </div>
      {result.data && (
        <BulkMatching
          key={`${id}-${page}-${filter}`}
          scanID={id}
          kind={result.data.scan.kind}
          files={result.data.items}
          reload={() => {
            result.reload();
            changed();
          }}
          match={setFile}
        />
      )}
      {result.data?.items.length ? (
        <section className="rs-panel scan-files" id="discovery-files">
          <div className="scan-file-list">
            {result.data.items.map((item) => (
              <article key={item.id} className="scan-file-row">
                <div className="scan-file-head">
                  <div>
                    <h3>{item.path.split("/").at(-1)}</h3>
                    <code>{item.full_path}</code>
                  </div>
                  <span
                    className={`rs-label ${
                      item.state === "registered"
                        ? "is-success"
                        : item.state === "blocked"
                          ? "is-warning"
                          : "is-info"
                    }`}
                  >
                    {stateLabels[item.state] ?? item.state}
                  </span>
                </div>
                <p className="scan-file-meta">
                  {bytes(item.size_bytes)} · {item.path}
                </p>
                {item.message && (
                  <p className="scan-file-message">{item.message}</p>
                )}
                <ImportReviewFacts
                  identity={item.proposed_identity ?? item.hint}
                  destination={item.destination ?? item.full_path}
                  operation={
                    item.planned_operation ??
                    "Review the mapping before registering this file in place."
                  }
                  evidence={
                    item.match_evidence ?? (item.message ? [item.message] : [])
                  }
                />
                <div className="scan-file-actions">
                  {item.deletion_pending ? (
                    <>
                      <span role="status">
                        Permanent deletion is pending. The selected version is
                        preserved.
                      </span>
                      <Button
                        variant="soft"
                        disabled={busy}
                        onClick={() => void action("skip", item.id)}
                      >
                        Cancel deletion
                      </Button>
                    </>
                  ) : item.duplicate &&
                    ["review", "blocked"].includes(item.state) ? (
                    <Button
                      variant="soft"
                      onClick={() =>
                        document
                          .getElementById("duplicate-groups")
                          ?.scrollIntoView({
                            behavior: "smooth",
                            block: "start",
                          })
                      }
                    >
                      Resolve duplicate above
                    </Button>
                  ) : (
                    ["review", "blocked"].includes(item.state) && (
                      <>
                        <Button disabled={busy} onClick={() => setFile(item)}>
                          Review match
                        </Button>
                        <Button
                          variant="soft"
                          disabled={busy}
                          onClick={() => void action("skip", item.id)}
                        >
                          Skip file
                        </Button>
                      </>
                    )
                  )}
                  {item.state === "registered" && item.media_id && (
                    <Link
                      className="rs-link-button"
                      to={`/${scan?.kind === "series" ? "series" : "movies"}/${item.media_id}`}
                    >
                      Open library details
                    </Link>
                  )}
                </div>
              </article>
            ))}
          </div>
        </section>
      ) : (
        !result.loading && (
          <section className="rs-empty" id="discovery-files">
            <h2>No files in this view</h2>
            <p>
              Registered videos, samples, trailers, hidden entries and
              unsupported files are excluded from new discoveries.
            </p>
          </section>
        )
      )}
      {result.data && (
        <Pagination
          page={page}
          pages={Math.ceil(result.data.total / 50)}
          onPage={setPage}
        />
      )}
      <Dialog.Root
        open={!!file}
        onOpenChange={(open) => {
          if (!open && !busy) setFile(undefined);
        }}
      >
        <Dialog.Content maxWidth="760px">
          <Dialog.Title>Review existing file</Dialog.Title>
          <Dialog.Description>
            Confirm the catalog identity before verifying and registering this
            file in its current location.
          </Dialog.Description>
          {file && scan && (
            <MatchReview
              key={file.id}
              file={file}
              kind={scan.kind}
              busy={busy}
              setBusy={setBusy}
              done={() => {
                setFile(undefined);
                result.reload();
                duplicates.reload();
                changed();
              }}
            />
          )}
        </Dialog.Content>
      </Dialog.Root>
    </>
  );
}
function DuplicateGroups({
  scanID,
  page,
  reload,
}: {
  scanID: string;
  page: DuplicateGroupPage;
  reload: () => void;
}) {
  return (
    <section
      className="rs-panel scan-overview"
      aria-label="Duplicate episode files"
      id="duplicate-groups"
    >
      <div className="scan-header">
        <div>
          <p className="rs-form-help">3 · Resolve duplicates</p>
          <h2>Duplicate episode files</h2>
          <p className="scan-sub">
            Keep one and permanently delete the others, keep every file as an
            episode version, or correct a file’s season and episode. Nothing
            changes until you choose.
          </p>
        </div>
        <span className="rs-label is-warning">Needs a choice</span>
      </div>
      {page.truncated && (
        <p className="scan-notice">
          Showing the first {page.items.length} duplicate groups. Resolve these
          groups, then refresh the scan for more.
        </p>
      )}
      <div className="rs-stack">
        {page.items.map((group) => (
          <DuplicateGroupCard
            key={`${group.key}:${group.files.map((file) => file.id).join(",")}`}
            scanID={scanID}
            group={group}
            reload={reload}
          />
        ))}
      </div>
    </section>
  );
}
function DuplicateGroupCard({
  scanID,
  group,
  reload,
}: {
  scanID: string;
  group: DuplicateGroup;
  reload: () => void;
}) {
  const [keep, setKeep] = useState(
    group.files.length === 1 ? group.files[0].id : "",
  );
  const [correcting, setCorrecting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const selected = group.files.find((candidate) => candidate.id === keep);
  const deleted = group.files.filter((candidate) => candidate.id !== keep);
  async function resolve(action: "delete_others" | "keep_versions") {
    if (busy || (action === "delete_others" && (!keep || !deleted.length)))
      return;
    setBusy(true);
    setError("");
    try {
      await api(`/library/imports/${scanID}/duplicates/resolve`, {
        method: "POST",
        body: JSON.stringify({
          key: group.key,
          keep_file_id: keep || group.files[0].id,
          action,
          reviewed: true,
        }),
      });
      reload();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }
  const label = `S${String(group.episode.season).padStart(2, "0")}E${String(
    group.episode.number,
  ).padStart(2, "0")}`;
  const correctionFile: DiscoveredFile | undefined = selected
    ? {
        id: selected.id,
        scan_id: scanID,
        path: selected.path,
        full_path: selected.full_path,
        hint: selected.hint,
        size_bytes: selected.size_bytes,
        mtime: 0,
        state: "review",
        media_id: group.media_id,
        media_file_id: null,
        message: selected.message,
      }
    : undefined;
  return (
    <article className="scan-file-row" aria-label={label}>
      <div className="scan-file-head">
        <div>
          <h3>
            {group.series_title} · {label} · {group.episode.title}
          </h3>
          <p className="scan-file-meta">
            {group.files.length === 1
              ? "One file remains from this duplicate review"
              : `${group.files.length} files claim this episode`}
          </p>
        </div>
      </div>
      <fieldset className="backup-fields" disabled={busy}>
        <legend>
          {group.files.length === 1
            ? "Remaining file"
            : "Choose the file to keep or correct"}
        </legend>
        {group.files.map((candidate) => (
          <label className="rs-check" key={candidate.id}>
            <input
              type="radio"
              name={`duplicate-${group.key}`}
              value={candidate.id}
              checked={keep === candidate.id}
              onChange={() => {
                setKeep(candidate.id);
                setError("");
              }}
            />
            <span>
              <strong>{candidate.path.split("/").at(-1)}</strong>
              <small>
                {bytes(candidate.size_bytes)} · {candidate.full_path}
              </small>
            </span>
          </label>
        ))}
      </fieldset>
      <p className="rs-form-help">
        {group.files.length === 1
          ? "Register this file at the episode above, or correct its mapping first."
          : "Delete only the unselected files, or keep every file as a separate version of this episode."}
      </p>
      {error && (
        <p role="alert" className="rs-alert is-danger">
          {error}
        </p>
      )}
      <div className="rs-form-actions">
        {group.files.length > 1 && (
          <AlertDialog.Root>
            <AlertDialog.Trigger>
              <Button color="red" disabled={busy || !keep}>
                {busy ? "Working…" : "Keep selected & delete others"}
              </Button>
            </AlertDialog.Trigger>
            <AlertDialog.Content>
              <AlertDialog.Title>
                Permanently delete{" "}
                {deleted.length === 1
                  ? "this file"
                  : `these ${deleted.length} files`}
                ?
              </AlertDialog.Title>
              <AlertDialog.Description>
                {selected?.path.split("/").at(-1)} will be kept. The following
                files will be permanently deleted after their identities are
                rechecked. This cannot be undone.
              </AlertDialog.Description>
              <ul>
                {deleted.map((candidate) => (
                  <li key={candidate.id}>
                    <code>{candidate.full_path}</code>
                  </li>
                ))}
              </ul>
              <div className="rs-form-actions">
                <AlertDialog.Cancel>
                  <Button variant="soft">Cancel</Button>
                </AlertDialog.Cancel>
                <AlertDialog.Action>
                  <Button
                    color="red"
                    onClick={() => void resolve("delete_others")}
                  >
                    Delete unselected files
                  </Button>
                </AlertDialog.Action>
              </div>
            </AlertDialog.Content>
          </AlertDialog.Root>
        )}
        <Button
          variant="soft"
          disabled={busy}
          onClick={() => void resolve("keep_versions")}
        >
          {group.files.length === 1
            ? "Register remaining file"
            : "Keep all as versions"}
        </Button>
        <Button
          variant="soft"
          disabled={busy || !selected}
          onClick={() => setCorrecting(true)}
        >
          Correct season / episode
        </Button>
      </div>
      <Dialog.Root open={correcting} onOpenChange={setCorrecting}>
        <Dialog.Content maxWidth="680px">
          <Dialog.Title>Correct season / episode</Dialog.Title>
          <Dialog.Description>
            Change only the selected file’s episode mapping. The other files
            stay in this duplicate review.
          </Dialog.Description>
          {correcting && correctionFile && selected && (
            <MatchReview
              key={correctionFile.id}
              file={correctionFile}
              kind="series"
              busy={busy}
              setBusy={setBusy}
              correctionOnly
              initialChoice={{
                id: group.media_id,
                title: group.series_title,
                year: group.series_year ?? null,
              }}
              initialEpisodes={(selected.episodes ?? []).map(
                (episode) => episode.episode_id,
              )}
              initialSeason={selected.episodes[0]?.season}
              done={() => {
                setCorrecting(false);
                reload();
              }}
            />
          )}
        </Dialog.Content>
      </Dialog.Root>
    </article>
  );
}
function reviewQuery(hint: string) {
  return hint.replace(/[\s._\-–—]+$/u, "").trim();
}
type MatchChoice = Pick<MediaItem, "id" | "title" | "year">;

export function MatchReview({
  file,
  kind,
  busy,
  setBusy,
  done,
  correctionOnly = false,
  initialChoice,
  initialEpisodes = [],
  initialSeason,
}: {
  file: DiscoveredFile;
  kind: "movie" | "series";
  busy: boolean;
  setBusy: (busy: boolean) => void;
  done: () => void;
  correctionOnly?: boolean;
  initialChoice?: MatchChoice;
  initialEpisodes?: number[];
  initialSeason?: number;
}) {
  const [query, setQuery] = useState(reviewQuery(file.hint));
  const [savedQuery, setSavedQuery] = useState(reviewQuery(file.hint));
  const catalog = useResource<{ items: MediaItem[] }>(
    correctionOnly
      ? null
      : `/library/imports/catalog?kind=${kind}&query=${encodeURIComponent(savedQuery)}`,
  );
  const provider = useResource<{
    configured: boolean;
    tvdb_configured?: boolean;
  }>(correctionOnly ? null : "/providers/tmdb");
  const [remote, setRemote] = useState<SearchResults>();
  const [chosen, setChosen] = useState<MatchChoice | undefined>(initialChoice);
  const [episodes, setEpisodes] = useState<number[]>(initialEpisodes);
  const [reviewed, setReviewed] = useState(false);
  const [error, setError] = useState("");
  // A parent may keep this component mounted while it points at another file.
  // Reset every draft so one title's query or episode choice cannot leak into
  // the next review.
  useEffect(() => {
    const hint = reviewQuery(file.hint);
    setQuery(hint);
    setSavedQuery(hint);
    setRemote(undefined);
    setChosen(initialChoice);
    setEpisodes(initialEpisodes);
    setReviewed(false);
    setError("");
  }, [file.id, file.hint]);
  function choose(item: MatchChoice) {
    setChosen(item);
    setEpisodes([]);
    setReviewed(false);
    setError("");
  }
  async function searchRemote() {
    setBusy(true);
    setError("");
    try {
      setRemote(
        await api<SearchResults>(
          `/metadata/${kind === "movie" ? "movies" : "series"}?query=${encodeURIComponent(query)}&page=1`,
        ),
      );
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }
  async function add(tmdbID: number) {
    setBusy(true);
    setError("");
    try {
      const out = await api<{ item: MediaItem }>(
        `/library/${kind === "movie" ? "movies" : "series"}`,
        {
          method: "POST",
          body: JSON.stringify({
            ...(tmdbID < 0 ? { tvdb_id: -tmdbID } : { tmdb_id: tmdbID }),
            monitored: false,
          }),
        },
      );
      choose(out.item);
      catalog.reload();
      setRemote(undefined);
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }
  async function register(e: FormEvent) {
    e.preventDefault();
    if (!chosen || !reviewed || busy) return;
    setBusy(true);
    setError("");
    try {
      await api(`/library/import-files/${file.id}/register`, {
        method: "POST",
        body: JSON.stringify({
          media_id: chosen.id,
          episode_ids: episodes,
          reviewed: true,
        }),
      });
      done();
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <form className="import-match" onSubmit={register}>
      <div className="import-file-summary">
        <code>{file.full_path}</code>
        <p>{bytes(file.size_bytes)} · The file stays here.</p>
      </div>
      {!correctionOnly && (
        <>
          <label>
            Title to look for{" "}
            <TextField.Root
              aria-label="Match title search"
              value={query}
              maxLength={200}
              onChange={(e) => setQuery(e.target.value)}
              disabled={busy}
            />
          </label>
          <div className="rs-form-actions">
            <Button
              type="button"
              variant="soft"
              disabled={busy}
              onClick={() => {
                setSavedQuery(query);
                setRemote(undefined);
              }}
            >
              Find in catalog
            </Button>
            <Button
              type="button"
              variant="soft"
              disabled={busy}
              onClick={() => {
                setQuery("");
                setSavedQuery("");
                setRemote(undefined);
              }}
            >
              Browse catalog
            </Button>
            <Button
              type="button"
              variant="soft"
              disabled={
                busy ||
                !query.trim() ||
                !(
                  provider.data?.configured ||
                  (kind === "series" && provider.data?.tvdb_configured)
                )
              }
              onClick={() => void searchRemote()}
            >
              {kind === "series" ? "Search TV providers" : "Search TMDb"}
            </Button>
          </div>
          <RequestState
            loading={catalog.loading}
            error={catalog.error}
            code={catalog.code}
            retry={catalog.reload}
          />
          {!(
            provider.data?.configured ||
            (kind === "series" && provider.data?.tvdb_configured)
          ) && (
            <p className="rs-form-help">
              Saved catalog titles work offline. Connect TMDb in Settings to add
              new titles.
            </p>
          )}
          <div className="import-catalog-results">
            <h3>Already in your catalog</h3>
            {catalog.data?.items.length ? (
              catalog.data.items.map((item) => (
                <div className="import-match-row" key={item.id}>
                  <div>
                    <strong>{item.title}</strong>
                    <span>
                      {item.year ?? "Year unknown"} ·{" "}
                      {item.status === "available"
                        ? "Has registered media"
                        : "In catalog"}
                    </span>
                  </div>
                  <Button
                    type="button"
                    variant={chosen?.id === item.id ? "solid" : "soft"}
                    disabled={busy}
                    onClick={() => choose(item)}
                  >
                    {chosen?.id === item.id ? "Selected" : "Choose title"}
                  </Button>
                </div>
              ))
            ) : (
              <p>
                No catalog matches. Try a shorter title, browse the catalog or
                search TMDb.
              </p>
            )}
          </div>
          {remote && (
            <div className="import-catalog-results">
              <h3>
                {kind === "series" ? "TV provider matches" : "TMDb matches"}
              </h3>
              <p className="rs-form-help">
                Adding a new title starts with monitoring paused. Registration
                follows your existing subtitle preferences.
              </p>
              {remote.items.length ? (
                remote.items.map((item) => (
                  <div className="import-match-row" key={item.tmdb_id}>
                    <div>
                      <strong>{item.title}</strong>
                      <span>{item.year ?? "Year unknown"}</span>
                      <p>{item.overview}</p>
                    </div>
                    <Button
                      type="button"
                      disabled={busy}
                      onClick={() => void add(item.tmdb_id)}
                    >
                      Add & choose
                    </Button>
                  </div>
                ))
              ) : (
                <p>No TMDb results. Try another title.</p>
              )}
            </div>
          )}
        </>
      )}
      {chosen && (
        <section className="import-confirmation">
          <h3>
            Selected: {chosen.title} ({chosen.year ?? "year unknown"})
          </h3>
          {kind === "series" && (
            <EpisodePicker
              key={chosen.id}
              id={chosen.id}
              selected={episodes}
              initialSeason={initialSeason}
              change={(ids) => {
                setEpisodes(ids);
                setReviewed(false);
              }}
              busy={busy}
            />
          )}
          <label className="rs-check">
            <input
              type="checkbox"
              checked={reviewed}
              disabled={busy}
              onChange={(e) => setReviewed(e.target.checked)}
            />
            {correctionOnly
              ? "I checked this file’s season and episode mapping."
              : `I checked that this file belongs to this ${kind === "movie" ? "movie" : "show and selected episodes"}.`}
          </label>
          <p className="rs-form-help">
            {correctionOnly
              ? "The corrected mapping is verified before registration. This file stays in place and nothing is deleted."
              : "ReelScarey will read the video, verify its checksum and inspect it with FFprobe. Changed files, existing registrations and conflicting downloads are refused. Files are never moved, renamed or replaced."}
          </p>
        </section>
      )}
      {error && (
        <p role="alert" className="rs-alert is-danger">
          {error}
        </p>
      )}
      <div className="rs-form-actions">
        <Button
          type="submit"
          disabled={
            busy ||
            !chosen ||
            !reviewed ||
            (kind === "series" && !episodes.length)
          }
        >
          {busy
            ? "Working…"
            : correctionOnly
              ? "Save episode mapping"
              : "Verify & add in place"}
        </Button>
        <Dialog.Close>
          <Button type="button" variant="soft" disabled={busy}>
            Cancel
          </Button>
        </Dialog.Close>
      </div>
    </form>
  );
}
function EpisodePicker({
  id,
  selected,
  change,
  busy,
  initialSeason,
}: {
  id: number;
  selected: number[];
  change: (ids: number[]) => void;
  busy: boolean;
  initialSeason?: number;
}) {
  const resource = useResource<TVSeries>(`/library/series/${id}`);
  const [fresh, setFresh] = useState<TVSeries>();
  const show = fresh ?? resource.data;
  const [number, setNumber] = useState<number | undefined>(initialSeason);
  const season =
    number ??
    show?.seasons.find((s) => s.number === 1)?.number ??
    show?.seasons[0]?.number;
  const episodes = useResource<TVSeasonDetails>(
    season === undefined ? null : `/library/series/${id}/seasons/${season}`,
  );
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  async function refreshSeason(revision: number) {
    const fresh = await api<TVSeries>(
      `/library/series/${id}/seasons/${season}/refresh`,
      {
        method: "POST",
        body: JSON.stringify({ revision }),
      },
    );
    setFresh(fresh);
    change([]);
    episodes.reload();
  }
  async function load() {
    if (season === undefined) return;
    setLoading(true);
    setError("");
    try {
      // A background metadata refresh or an automatic match of another file in
      // the same scan can bump the show's revision while this dialog is open.
      // Always read the current revision right before refreshing, and retry
      // once if it moves again mid-operation.
      let revision = (await api<TVSeries>(`/library/series/${id}`)).revision;
      try {
        await refreshSeason(revision);
      } catch (e) {
        const code = e instanceof APIError ? e.code : "";
        if (code !== "revision_conflict") throw e;
        revision = (await api<TVSeries>(`/library/series/${id}`)).revision;
        await refreshSeason(revision);
      }
    } catch (e) {
      setError(messageFor(e));
    } finally {
      setLoading(false);
    }
  }
  return (
    <>
      <RequestState
        loading={resource.loading}
        error={resource.error}
        code={resource.code}
        retry={resource.reload}
      />
      {show && (
        <>
          <label>
            Season{" "}
            <select
              aria-label="Import season"
              value={season ?? ""}
              disabled={busy || loading}
              onChange={(e) => {
                setNumber(Number(e.target.value));
                change([]);
              }}
            >
              {show.seasons.map((s) => (
                <option value={s.number} key={s.id}>
                  {s.title}
                </option>
              ))}
            </select>
          </label>
          <RequestState
            loading={episodes.loading}
            error={episodes.error}
            code={episodes.code}
            retry={episodes.reload}
          />
          {episodes.data && !episodes.data.season.loaded_at && (
            <Button
              type="button"
              variant="soft"
              disabled={busy || loading}
              onClick={() => void load()}
            >
              {loading ? "Loading episodes…" : "Load season episodes from TMDb"}
            </Button>
          )}
          <div className="import-episodes">
            {episodes.data?.episodes.map((ep) => (
              <label className="rs-check" key={ep.id}>
                <input
                  type="checkbox"
                  disabled={
                    busy ||
                    loading ||
                    ep.available ||
                    (!selected.includes(ep.id) && selected.length >= 20)
                  }
                  checked={selected.includes(ep.id)}
                  onChange={(e) =>
                    change(
                      e.target.checked
                        ? [...selected, ep.id]
                        : selected.filter((id) => id !== ep.id),
                    )
                  }
                />
                E{String(ep.number).padStart(2, "0")} · {ep.title}
                {ep.available ? " · Already in library" : ""}
              </label>
            ))}
          </div>
          <p className="rs-form-help">
            Select every episode in this file: up to 20 consecutive episodes
            from one season. Filename hints never select episodes for you.
          </p>
        </>
      )}
      {error && (
        <p role="alert" className="rs-alert is-danger">
          {error}
        </p>
      )}
    </>
  );
}
